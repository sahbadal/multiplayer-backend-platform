package main

import (
	"context"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"aidanwoods.dev/go-paseto"
	config "github.com/sahbadal/multiplayer-backend-platform/config"
	"github.com/sahbadal/multiplayer-backend-platform/internal/profile"
	pb "github.com/sahbadal/multiplayer-backend-platform/pb/profile"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/database"
	applogger "github.com/sahbadal/multiplayer-backend-platform/pkg/logger"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/middleware"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	// 1. Logger
	logger, cleanup := applogger.SetupLogger("meta-server-grpc")
	defer cleanup()
	slog.SetDefault(logger)

	// 2. Config
	cfg, err := config.Load()
	if err != nil {
		logger.Error("config load failed", "err", err)
		os.Exit(1)
	}

	// 3. Startup context (10s timeout for infra init)
	startupCtx, cancelStartup := context.WithTimeout(context.Background(), cfg.StartupTimeout)
	defer cancelStartup()

	// 4. Postgres
	dbPool, err := database.NewPostgres(startupCtx, cfg)
	if err != nil {
		logger.Error("postgres init failed", "err", err)
		os.Exit(1)
	}

	// 5. Valkey (cache)
	valkeyClient, err := database.NewValkey(startupCtx, cfg)
	if err != nil {
		logger.Error("valkey init failed", "err", err)
		os.Exit(1)
	}
	store := cache.NewValkeyStore(valkeyClient)

	// 6. Paseto access key
	accessKey, err := paseto.V4SymmetricKeyFromHex(cfg.AccessPasetoKey)
	if err != nil {
		logger.Error("invalid access paseto key", "err", err)
		os.Exit(1)
	}

	// 7. Wire service layers
	profileRepo := profile.NewPlayerRepository(dbPool)
	profileSvc := profile.NewProfileService(profileRepo, store, cfg.ProfileCacheTTL, accessKey)
	grpcServerImpl := profile.NewGRPCServer(profileSvc)

	// 8. TCP listener
	lis, err := net.Listen("tcp", ":"+cfg.PortProfile)
	if err != nil {
		logger.Error("failed to listen", "err", err)
		os.Exit(1)
	}

	// 9. gRPC server with interceptor chain
	s := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			middleware.GRPCRecovery(),
			middleware.GRPCLogger(),
			// rewards come only from validated match results, never from players
			middleware.GRPCDenyMethods("/profile.ProfileService/GrantReward"),
			middleware.SkipHealthChecks(middleware.GRPCAuthInterceptor(profileSvc)),
			// after auth → limited per user, not per IP
			middleware.SkipHealthChecks(middleware.GRPCRateLimiter(store, cfg.GRPCRateLimit, cfg.GRPCRateWindow)),
		),
	)
	pb.RegisterProfileServiceServer(s, grpcServerImpl)
	stopHealth := middleware.RegisterHealth(s)
	if cfg.DevMode {
		reflection.Register(s)
	}

	// 10. Start serving
	go func() {
		logger.Info("profile gRPC server starting", "port", cfg.PortProfile)
		if err := s.Serve(lis); err != nil && err != grpc.ErrServerStopped {
			logger.Error("gRPC server failed", "err", err)
			os.Exit(1)
		}
	}()

	// 11. Block until SIGINT / SIGTERM
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	logger.Info("shutting down profile-server...")

	// 12. Graceful shutdown — drain in-flight RPCs
	_, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	stopHealth()
	s.GracefulStop()
	logger.Info("gRPC connections drained")

	// 13. Close infra connections
	valkeyClient.Close()
	dbPool.Close()
	logger.Info("profile-server stopped")
}
