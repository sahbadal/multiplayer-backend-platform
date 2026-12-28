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
	"github.com/sahbadal/multiplayer-backend-platform/internal/matchmaker"
	pb "github.com/sahbadal/multiplayer-backend-platform/pb/matchmaker"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/database"
	applogger "github.com/sahbadal/multiplayer-backend-platform/pkg/logger"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/middleware"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	// 1. Logger
	logger, cleanup := applogger.SetupLogger("matchmaker-server")
	defer cleanup()
	slog.SetDefault(logger)

	// 2. Config
	cfg, err := config.Load()
	if err != nil {
		logger.Error("config load failed", "err", err)
		os.Exit(1)
	}

	if err := cfg.ValidateMatchmaker(); err != nil {
		logger.Error("invalid matchmaker config", "err", err)
		os.Exit(1)
	}

	catalog, err := matchmaker.NewQueueCatalog(cfg.MatchmakerModes, cfg.MatchmakerRegions, cfg.MatchmakerDefaultRegion)
	if err != nil {
		logger.Error("invalid queue configuration", "err", err)
		os.Exit(1)
	}

	if cfg.MatchmakerProvider == config.MatchmakerProviderEdgegap {
		for _, region := range catalog.Regions() {
			if err := matchmaker.ValidateEdgegapRegion(region); err != nil {
				logger.Error("MATCHMAKER_REGIONS contains a region Edgegap can't deploy to", "region", region, "err", err)
				os.Exit(1)
			}
		}
	}

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), cfg.StartupTimeout)
	defer cancelStartup()

	// 3. Valkey only — matchmaker has no need for Postgres, it's pure queue logic
	valkeyClient, err := database.NewValkey(startupCtx, cfg)
	if err != nil {
		logger.Error("valkey init failed", "err", err)
		os.Exit(1)
	}

	baseStore := cache.NewValkeyStore(valkeyClient)
	matchStore, ok := baseStore.(matchmaker.MatchStore)
	if !ok {
		logger.Error("valkey store does not implement MatchStore")
		os.Exit(1)
	}

	// 4. Provisioner — config-driven so local testing and real Edgegap
	// don't require code changes, just a different env value.
	s2sKey, err := paseto.V4SymmetricKeyFromHex(cfg.S2SPasetoKey)
	if err != nil {
		logger.Error("invalid s2s paseto key", "err", err)
		os.Exit(1)
	}

	s2sSvc, err := middleware.NewS2STokenService(cfg.S2SPasetoKey, cfg.S2STokenTTL)
	if err != nil {
		logger.Error("s2s token service init failed", "err", err)
		os.Exit(1)
	}

	svcTokens, err := middleware.NewServiceTokenService(cfg.ServicePasetoKey, cfg.ServiceTokenTTL)
	if err != nil {
		logger.Error("service token init failed", "err", err)
		os.Exit(1)
	}

	var provisioner matchmaker.GameServerProvisioner
	if cfg.MatchmakerProvider == config.MatchmakerProviderLocal {
		local := matchmaker.NewLocalProvisioner(s2sKey, cfg.S2STokenTTL)
		if cfg.LocalGameServerBin != "" {
			logger.Info("LOCAL provisioner will start a game server process per match", "bin", cfg.LocalGameServerBin)
			local.WithGameServerProcess(cfg.LocalGameServerBin,
				"MATCHMAKER_GRPC_ADDR=localhost:"+cfg.PortMatchmaker,
				"PERSISTENCE_GRPC_ADDR="+cfg.PersistenceGRPCAddr,
			)
		} else {
			logger.Warn("using LOCAL provisioner — no game server process will be started")
		}
		provisioner = local
	} else {
		provisioner = matchmaker.NewEdgegapProvisioner(
			cfg.EdgegapAPIKey,
			cfg.EdgegapAppName,
			cfg.EdgegapVersionName,
			s2sKey,
			cfg.S2STokenTTL,
		)
	}

	// 5. Wire service layer
	matchSvc := matchmaker.NewMatchmakingService(matchStore, cfg, provisioner, s2sSvc)
	grpcServerImpl := matchmaker.NewGRPCServer(matchSvc, catalog).WithTicketVerifier(s2sSvc).WithTicketVerifier(s2sSvc)

	// 6. TCP listener
	lis, err := net.Listen("tcp", ":"+cfg.PortMatchmaker)
	if err != nil {
		logger.Error("failed to listen", "err", err)
		os.Exit(1)
	}

	// 7. gRPC server with interceptor chain
	s := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			middleware.GRPCRecovery(),
			middleware.GRPCLogger(),
			// queue RPCs: only the social server may call them
			middleware.GRPCServiceAuthForMethods(svcTokens, map[string][]string{
				"/matchmaker.MatchmakerService/JoinQueue":      {middleware.ServiceSocial},
				"/matchmaker.MatchmakerService/LeaveQueue":     {middleware.ServiceSocial},
				"/matchmaker.MatchmakerService/LeaveAllQueues": {middleware.ServiceSocial},
			}),
			// EndMatch: only the game server of that match
			middleware.GRPCS2SAuthForMethods(s2sSvc,
				"/matchmaker.MatchmakerService/EndMatch",
				"/matchmaker.MatchmakerService/VerifyJoinTicket",
			),
		),
	)
	pb.RegisterMatchmakerServiceServer(s, grpcServerImpl)
	stopHealth := middleware.RegisterHealth(s)
	if cfg.DevMode {
		reflection.Register(s)
	}

	// 8. Match-loop goroutines — one per configured game mode
	jobCtx, cancelJobs := context.WithCancel(context.Background())
	defer cancelJobs()

	go matchSvc.RunMatchReaper(jobCtx)

	for _, mode := range catalog.Modes() {
		for _, region := range catalog.Regions() {
			go matchSvc.RunMatchLoop(jobCtx, mode, region)
		}
	}

	// 9. Start serving
	go func() {
		logger.Info("matchmaker gRPC server starting", "port", cfg.PortMatchmaker)
		if err := s.Serve(lis); err != nil && err != grpc.ErrServerStopped {
			logger.Error("gRPC server failed", "err", err)
			os.Exit(1)
		}
	}()

	// 10. Block until SIGINT / SIGTERM
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(quit)
	<-quit

	logger.Info("shutting down matchmaker-server...")

	cancelJobs()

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
	logger.Info("matchmaker-server stopped")
}
