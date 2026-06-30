package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	config "github.com/sahbadal/multiplayer-backend-platform/config"
	"github.com/sahbadal/multiplayer-backend-platform/internal/dbsync"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/cache"
	"github.com/sahbadal/multiplayer-backend-platform/pkg/database"
	applogger "github.com/sahbadal/multiplayer-backend-platform/pkg/logger"
)

func main() {
	logger, cleanup := applogger.SetupLogger("db-sync-worker")
	defer cleanup()
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("config load failed", "err", err)
		os.Exit(1)
	}

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), cfg.StartupTimeout)
	defer cancelStartup()

	dbPool, err := database.NewPostgres(startupCtx, cfg)
	if err != nil {
		logger.Error("postgres init failed", "err", err)
		os.Exit(1)
	}
	defer dbPool.Close()

	valkeyClient, err := database.NewValkey(startupCtx, cfg)
	if err != nil {
		logger.Error("valkey init failed", "err", err)
		os.Exit(1)
	}
	defer valkeyClient.Close()

	store := cache.NewValkeyStore(valkeyClient)
	repo := dbsync.NewRepository(dbPool)

	// Local queue for now. SQSQueue will replace this in production hardening.
	//queue := dbsync.NewLocalQueue(nil)
	awsCfg, err := awsconfig.LoadDefaultConfig(startupCtx,
		awsconfig.WithRegion(cfg.AWSRegion),
	)
	if err != nil {
		logger.Error("aws config load failed", "err", err)
		os.Exit(1)
	}

	sqsClient := sqs.NewFromConfig(awsCfg)
	queue := dbsync.NewSQSQueue(sqsClient, cfg.SQSMatchResultsQueueURL)

	worker := dbsync.NewWorker(queue, repo, store)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(quit)

	go func() {
		<-quit
		logger.Info("shutdown signal received")
		cancel()
	}()

	worker.Run(ctx)

	logger.Info("db-sync-worker stopped")
}
