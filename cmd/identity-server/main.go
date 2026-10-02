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
	// 1. Init Logger
	logger, cleanup := applogger.SetupLogger("identity-server")
	defer cleanup()
	slog.SetDefault(logger)

	// 2. Config
	cfg, err := config.Load()
	if err != nil {
		logger.Error("config load failed", "err", err)
		os.Exit(1)
	}

	if cfg.DevMode {
		logger.Warn("DEV_MODE is ON — mock Meta Quest login is enabled. NEVER run production like this.")
	}

	// 3. Startup Context for all initializations
	startupCtx, cancelStartup := context.WithTimeout(context.Background(), cfg.StartupTimeout)
	defer cancelStartup()

	// 4. Database
	dbPool, err := database.NewPostgres(startupCtx, cfg)
	if err != nil {
		logger.Error("postgres init failed", "err", err)
		os.Exit(1)
	}

	// 5. Cache
	valkeyClient, err := database.NewValkey(startupCtx, cfg)
	if err != nil {
		logger.Error("valkey init failed", "err", err)
		os.Exit(1)
	}

	// 6. Cache Store
	store := cache.NewValkeyStore(valkeyClient)

	// 7. Layers Wiring
	userRepo := identity.NewUserRepository(dbPool)

	mailer := email.NewResendMailer(
		cfg.ResendKey,
		cfg.ResendURL,
		cfg.ResendFrom,
	)

	otpSvc := identity.NewOTPService(cfg, userRepo, store, mailer)
	accountSvc := identity.NewAccountService(userRepo)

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

	authHandler := identity.NewAuthHandler(otpSvc, waSvc, tokenSvc, accountSvc)

	// OAuth
	googleProvider := identity.NewGoogleProvider(
		cfg.GoogleClientID,
		cfg.GoogleClientSecret,
		cfg.GoogleRedirectURL,
	)

	oauthSvc := identity.NewOAuthService(cfg, userRepo, tokenSvc)
	oauthHandler := identity.NewOAuthHandler(googleProvider, oauthSvc)
	metaQuestHandler := identity.NewMetaQuestHandler(oauthSvc)

	router := identity.NewRouter(cfg, authHandler, oauthHandler, metaQuestHandler, tokenSvc, store)

	// 8. Background Jobs for cleaning Tokens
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

	// 9. Background Jobs for Cleanup Account
	go func() {
		runAccountCleanup := func() {
			acquired, _ := valkeyClient.Do(jobCtx,
				valkeyClient.B().Set().
					Key("lock:account_cleanup").
					Value("1").
					Nx().
					ExSeconds(60).
					Build(),
			).AsBool()

			if !acquired {
				logger.Info("account cleanup skipped — another instance running")
				return
			}

			n, err := userRepo.HardDeleteExpiredUsers(jobCtx)
			if err != nil {
				logger.Error("account cleanup failed", "err", err)
				return
			}
			if n > 0 {
				logger.Info("hard deleted expired accounts", "count", n)
			}
		}

		runAccountCleanup()

		ticker := time.NewTicker(cfg.AccountCleanupInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				runAccountCleanup()
			case <-jobCtx.Done():
				logger.Info("account cleanup job stopped")
				return
			}
		}
	}()

	// 10. Server
	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      router,
		ReadTimeout:  cfg.HTTPIdleTimeout,
		WriteTimeout: cfg.HTTPWriteTimeout,
		IdleTimeout:  cfg.HTTPIdleTimeout,
	}

	// 11. Graceful Shutdown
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
