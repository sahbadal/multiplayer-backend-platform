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

	s2sSvc, err := middleware.NewS2STokenService(cfg.S2SPasetoKey, cfg.S2STokenTTL)
	if err != nil {
		logger.Error("s2s token service init failed", "err", err)
		os.Exit(1)
	}

	awsCfg, err := awsconfig.LoadDefaultConfig(context.Background(),
		awsconfig.WithRegion(cfg.AWSRegion),
	)
	if err != nil {
		logger.Error("aws config load failed", "err", err)
		os.Exit(1)
	}

	sqsClient := sqs.NewFromConfig(awsCfg)

	//publisher := persistence.NewLocalPublisher()
	publisher := persistence.NewSQSPublisher(sqsClient, cfg.SQSMatchResultsQueueURL)
	server := persistence.NewServer(publisher)

	lis, err := net.Listen("tcp", ":"+cfg.PortPersistence)
	if err != nil {
		logger.Error("failed to listen", "err", err)
		os.Exit(1)
	}

	s := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			middleware.GRPCRecovery(),
			middleware.GRPCLogger(),
			middleware.GRPCS2SAuthInterceptor(s2sSvc),
		),
	)

	pb.RegisterPersistenceServiceServer(s, server)
	reflection.Register(s)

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

	logger.Info("persistence-server stopped")
}
