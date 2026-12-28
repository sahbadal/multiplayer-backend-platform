package main

import (
	"context"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	config "github.com/sahbadal/multiplayer-backend-platform/config"
	"github.com/sahbadal/multiplayer-backend-platform/internal/persistence"
	pb "github.com/sahbadal/multiplayer-backend-platform/pb/persistence"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/database"
	applogger "github.com/sahbadal/multiplayer-backend-platform/pkg/logger"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/middleware"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	logger, cleanup := applogger.SetupLogger("persistence-server")
	defer cleanup()
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("config load failed", "err", err)
		os.Exit(1)
	}

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), cfg.StartupTimeout)
	defer cancelStartup()

	s2sSvc, err := middleware.NewS2STokenService(cfg.S2SPasetoKey, cfg.S2STokenTTL)
	if err != nil {
		logger.Error("s2s token service init failed", "err", err)
		os.Exit(1)
	}

	// Valkey — needed to read the active match roster written by the matchmaker
	// and to make sure each match result is accepted only once.
	valkeyClient, err := database.NewValkey(startupCtx, cfg)
	if err != nil {
		logger.Error("valkey init failed", "err", err)
		os.Exit(1)
	}

	guardStore, ok := cache.NewValkeyStore(valkeyClient).(persistence.GuardStore)
	if !ok {
		logger.Error("valkey store does not implement persistence.GuardStore")
		os.Exit(1)
	}
	guard := persistence.NewValkeyMatchGuard(guardStore)

	limits := persistence.RewardLimits{
		MaxXP:           int64(cfg.MatchMaxXP),
		MaxCoins:        int64(cfg.MatchMaxCoins),
		MaxQuests:       int32(cfg.MatchMaxQuests),
		MaxPlaytimeMins: int64(cfg.ActiveGameServerTTL.Minutes()),
		MaxLootQuantity: int32(cfg.MatchMaxLootQuantity),
	}
	logger.Info("reward limits loaded",
		"maxXP", limits.MaxXP,
		"maxCoins", limits.MaxCoins,
		"maxQuests", limits.MaxQuests,
		"maxPlaytimeMins", limits.MaxPlaytimeMins,
		"maxLootQuantity", limits.MaxLootQuantity,
	)

	var publisher persistence.MatchResultPublisher
	if cfg.SQSMatchResultsQueueURL == "" {
		logger.Warn("SQS_MATCH_RESULTS_QUEUE_URL is empty — match results are validated and logged, not saved")
		publisher = persistence.NewLocalPublisher()
	} else {
		awsCfg, err := awsconfig.LoadDefaultConfig(context.Background(), awsconfig.WithRegion(cfg.AWSRegion))
		if err != nil {
			logger.Error("aws config load failed", "err", err)
			os.Exit(1)
		}
		publisher = persistence.NewSQSPublisher(sqs.NewFromConfig(awsCfg), cfg.SQSMatchResultsQueueURL)
	}
	server := persistence.NewServer(publisher, guard, limits)

	lis, err := net.Listen("tcp", ":"+cfg.PortPersistence)
	if err != nil {
		logger.Error("failed to listen", "err", err)
		os.Exit(1)
	}

	s := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			middleware.GRPCRecovery(),
			middleware.GRPCLogger(),
			middleware.SkipHealthChecks(middleware.GRPCS2SAuthInterceptor(s2sSvc)),
		),
	)

	pb.RegisterPersistenceServiceServer(s, server)
	stopHealth := middleware.RegisterHealth(s)
	if cfg.DevMode {
		reflection.Register(s)
	}

	go func() {
		logger.Info("persistence gRPC server starting", "port", cfg.PortPersistence)
		if err := s.Serve(lis); err != nil && err != grpc.ErrServerStopped {
			logger.Error("gRPC server failed", "err", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(quit)

	<-quit

	logger.Info("shutting down persistence-server...")

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancelShutdown()

	done := make(chan struct{})
	go func() {
		stopHealth()
		s.GracefulStop()
		close(done)
	}()

	select {
	case <-done:
		logger.Info("gRPC connections drained")
	case <-shutdownCtx.Done():
		logger.Warn("shutdown timeout reached, forcing server stop")
		s.Stop()
	}

	valkeyClient.Close()
	logger.Info("persistence-server stopped")
}
