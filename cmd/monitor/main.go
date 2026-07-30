package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/config"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/monitor"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/store"
)

func main() {
	logger := log.New(os.Stdout, "monitor ", log.LstdFlags|log.Lmsgprefix)
	cfg, err := config.Load()
	if err != nil {
		logger.Fatalf("configuration: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	workers, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Fatal(err)
	}
	defer workers.Close()
	if err := monitor.New(workers, logger, cfg.OfflineThreshold, cfg.MonitorPollInterval).Run(ctx); err != nil {
		logger.Fatal(err)
	}
	logger.Print("stopped")
}
