package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/config"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/queue"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/store"
	workerapp "github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/worker"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("worker configuration: %v", err)
	}
	workerID, err := newUUID()
	if err != nil {
		log.Fatalf("worker identity: %v", err)
	}
	workerName := "worker-" + workerID[:6]
	hostname, err := os.Hostname()
	if err != nil {
		log.Fatalf("%s hostname: %v", workerName, err)
	}
	logger := log.New(os.Stdout, "", log.LstdFlags)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	tasks, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Fatalf("%s %v", workerName, err)
	}
	defer tasks.Close()
	tasksQueue := queue.NewRedis(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB, cfg.QueueName)
	defer tasksQueue.Close()
	if err := tasksQueue.Ping(ctx); err != nil {
		logger.Fatalf("%s connect to Redis: %v", workerName, err)
	}
	if err := workerapp.New(
		tasks,
		tasksQueue,
		logger,
		workerID,
		workerName,
		hostname,
		cfg.Concurrency,
		cfg.RetryBaseDelay,
		cfg.RetryMaxDelay,
		cfg.HeartbeatInterval,
		cfg.CancellationPollInterval,
	).Run(ctx); err != nil {
		logger.Fatalf("%s %v", workerName, err)
	}
	logger.Printf("%s stopped", workerName)
}

func newUUID() (string, error) {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	bytes[6] = (bytes[6] & 0x0f) | 0x40
	bytes[8] = (bytes[8] & 0x3f) | 0x80
	value := hex.EncodeToString(bytes[:])
	return value[0:8] + "-" + value[8:12] + "-" + value[12:16] + "-" + value[16:20] + "-" + value[20:32], nil
}
