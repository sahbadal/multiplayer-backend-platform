package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	config "github.com/sahbadal/multiplayer-backend-platform/config"
	social "github.com/sahbadal/multiplayer-backend-platform/internal/social"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/database"
	applogger "github.com/sahbadal/multiplayer-backend-platform/pkg/logger"
)

func main() {
	// 1. Logger
	logger, cleanup := applogger.SetupLogger("social-server")
	defer cleanup()
	slog.SetDefault(logger)

	// 2. Config
	cfg, err := config.Load()
	if err != nil {
		logger.Error("config load failed", "err", err)
		os.Exit(1)
	}

	// 3. Infra
	startupCtx, cancelStartup := context.WithTimeout(context.Background(), cfg.StartupTimeout)
	defer cancelStartup()

	dbPool, err := database.NewPostgres(startupCtx, cfg)
	if err != nil {
		logger.Error("postgres init failed", "err", err)
		os.Exit(1)
	}

	valkeyClient, err := database.NewValkey(startupCtx, cfg)
	if err != nil {
		logger.Error("valkey init failed", "err", err)
		os.Exit(1)
	}

	// 4. App
	app, err := social.NewApp(cfg, dbPool, valkeyClient)
	if err != nil {
		logger.Error("app init failed", "err", err)
		os.Exit(1)
	}

	// 5. Background jobs + Start
	jobCtx, cancelJobs := context.WithCancel(context.Background())
	defer cancelJobs()
	app.Start(jobCtx)

	// 6. Serve
	go func() {
		logger.Info("social-server starting", "port", cfg.PortSocial)
		if err := app.HTTP.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("social-server failed", "err", err)
			os.Exit(1)
		}
	}()

	// 7. Wait for signal
	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGTERM)
	<-done

	logger.Info("shutting down social-server...")

	cancelJobs() // Stop background jobs

	// 8. Graceful shutdown
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	app.Shutdown(shutdownCtx)

	logger.Info("social-server stopped")
}
