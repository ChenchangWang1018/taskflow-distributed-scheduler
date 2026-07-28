package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	APIPort       string
	DatabaseURL   string
	RedisAddr     string
	RedisPassword string
	RedisDB       int
	QueueName     string
	Concurrency   int
}

func Load() (Config, error) {
	cfg := Config{
		APIPort:       envOrDefault("API_PORT", "8080"),
		DatabaseURL:   os.Getenv("DATABASE_URL"),
		RedisAddr:     envOrDefault("REDIS_ADDR", "localhost:6379"),
		RedisPassword: os.Getenv("REDIS_PASSWORD"),
		QueueName:     envOrDefault("TASK_QUEUE_NAME", "taskflow:tasks"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	db, err := strconv.Atoi(envOrDefault("REDIS_DB", "0"))
	if err != nil || db < 0 {
		return Config{}, fmt.Errorf("REDIS_DB must be a non-negative integer")
	}
	cfg.RedisDB = db
	concurrency, err := strconv.Atoi(envOrDefault("WORKER_CONCURRENCY", "2"))
	if err != nil || concurrency < 1 || concurrency > 100 {
		return Config{}, fmt.Errorf("WORKER_CONCURRENCY must be an integer between 1 and 100")
	}
	cfg.Concurrency = concurrency
	return cfg, nil
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
