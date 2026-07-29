package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/config"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/queue"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/scheduler"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/store"
)

func main() {
	logger := log.New(os.Stdout, "scheduler ", log.LstdFlags|log.Lmsgprefix)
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
	tasksQueue := queue.NewRedis(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB, cfg.QueueName)
	defer tasksQueue.Close()
	if err := tasksQueue.Ping(ctx); err != nil {
		logger.Fatalf("connect to Redis: %v", err)
	}
	if err := scheduler.New(tasks, tasksQueue, logger, cfg.RetryPollInterval).Run(ctx); err != nil {
		logger.Fatal(err)
	}
	logger.Print("stopped")
}
