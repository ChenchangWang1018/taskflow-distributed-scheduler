package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/config"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/recovery"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/store"
)

func main() {
	logger := log.New(os.Stdout, "recovery ", log.LstdFlags|log.Lmsgprefix)
	cfg, err := config.Load()
	if err != nil {
		logger.Fatalf("configuration: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	tasks, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Fatal(err)
	}
	defer tasks.Close()
	if err := recovery.New(
		tasks,
		logger,
		cfg.RecoveryPollInterval,
		cfg.RetryBaseDelay,
		cfg.RetryMaxDelay,
	).Run(ctx); err != nil {
		logger.Fatal(err)
	}
	logger.Print("stopped")
}
