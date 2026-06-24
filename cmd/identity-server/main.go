package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	config "github.com/sahbadal/multiplayer-backend-platform/config"
	"github.com/sahbadal/multiplayer-backend-platform/internal/identity"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/database"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/email"
	applogger "github.com/sahbadal/multiplayer-backend-platform/pkg/logger"
)

func main() {
	// 0. Init Logger
	logger, cleanup := applogger.SetupLogger("identity-server")
	defer cleanup()
	slog.SetDefault(logger)

	// 1. Config
	cfg, err := config.Load()
	if err != nil {
		logger.Error("config load failed", "err", err)
		os.Exit(1)
	}

	//1.5 Startup Context for all initializations
	startupCtx, cancelStartup := context.WithTimeout(context.Background(), cfg.StartupTimeout)
	defer cancelStartup()

	// 2. Database
	dbPool, err := database.NewPostgres(startupCtx, cfg)
	if err != nil {
		logger.Error("postgres init failed", "err", err)
		os.Exit(1)
	}

	// 3. Cache
	valkeyClient, err := database.NewValkey(startupCtx, cfg)
	if err != nil {
		logger.Error("valkey init failed", "err", err)
		os.Exit(1)
	}

	// 3.5 Cache Store
	store := cache.NewValkeyStore(valkeyClient)

	// 4. Layers Wiring
	userRepo := identity.NewUserRepository(dbPool)

	mailer := email.NewResendMailer(
		cfg.ResendKey,
		cfg.ResendURL,
		cfg.ResendFrom,
	)

	otpSvc := identity.NewOTPService(cfg, userRepo, store, mailer)

	tokenSvc, err := identity.NewTokenService(cfg, userRepo)
	if err != nil {
		logger.Error("token service init failed", "err", err)
		os.Exit(1)
	}

	waSvc, err := identity.NewWebAuthnService(cfg, userRepo, store)
	if err != nil {
		logger.Error("webauthn service init failed", "err", err)
		os.Exit(1)
	}

	authHandler := identity.NewAuthHandler(otpSvc, waSvc, tokenSvc)

	router := identity.NewRouter(cfg, authHandler, tokenSvc, store)

	// 4.5 Background Jobs for cleaning Tokens
	jobCtx, cancelJobs := context.WithCancel(context.Background())
	defer cancelJobs() // Server stop = Job stop

	go func() {
		runCleanup := func() {
			acquired, _ := valkeyClient.Do(jobCtx,
				valkeyClient.B().Set().
					Key("lock:token_cleanup").
					Value("1").
					Nx().
					ExSeconds(60).
					Build(),
			).AsBool()

			if !acquired {
				logger.Info("token cleanup skipped — another instance running")
				return
			}

			if err := userRepo.CleanupExpiredTokens(jobCtx); err != nil {
				logger.Error("token cleanup failed", "err", err)
			} else {
				logger.Info("token cleanup done")
			}
		}

		// Run immediately on startup
		runCleanup()

		ticker := time.NewTicker(cfg.TokenCleanupInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				runCleanup()
			case <-jobCtx.Done():
				logger.Info("token cleanup job stopped")
				return
			}
		}

	}()

	// 5. Server
	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      router,
		ReadTimeout:  cfg.HTTPIdleTimeout,
		WriteTimeout: cfg.HTTPWriteTimeout,
		IdleTimeout:  cfg.HTTPIdleTimeout,
	}

	// 6. Graceful Shutdown
	go func() {
		logger.Info("server starting", "port", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server failed", "err", err)
			os.Exit(1)
		}
	}()

	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGTERM)
	<-done

	ctx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		logger.Error("server shutdown error", "err", err)
	}

	valkeyClient.Close()
	dbPool.Close()
	logger.Info("server stopped")
}
