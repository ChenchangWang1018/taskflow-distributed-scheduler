package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	APIPort                  string
	DatabaseURL              string
	RedisAddr                string
	RedisPassword            string
	RedisDB                  int
	QueueName                string
	Concurrency              int
	RetryBaseDelay           time.Duration
	RetryMaxDelay            time.Duration
	RetryPollInterval        time.Duration
	HeartbeatInterval        time.Duration
	OfflineThreshold         time.Duration
	MonitorPollInterval      time.Duration
	RecoveryPollInterval     time.Duration
	TaskDefaultTimeout       time.Duration
	CORSAllowedOrigins       []string
	CancellationPollInterval time.Duration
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
	baseDelay, err := positiveSeconds("RETRY_BASE_DELAY_SECONDS", 2)
	if err != nil {
		return Config{}, err
	}
	maxDelay, err := positiveSeconds("RETRY_MAX_DELAY_SECONDS", 60)
	if err != nil {
		return Config{}, err
	}
	pollInterval, err := positiveSeconds("RETRY_POLL_INTERVAL_SECONDS", 1)
	if err != nil {
		return Config{}, err
	}
	if maxDelay < baseDelay {
		return Config{}, errors.New("RETRY_MAX_DELAY_SECONDS must be greater than or equal to RETRY_BASE_DELAY_SECONDS")
	}
	cfg.RetryBaseDelay = baseDelay
	cfg.RetryMaxDelay = maxDelay
	cfg.RetryPollInterval = pollInterval
	heartbeatInterval, err := positiveSeconds("WORKER_HEARTBEAT_INTERVAL_SECONDS", 5)
	if err != nil {
		return Config{}, err
	}
	offlineThreshold, err := positiveSeconds("WORKER_OFFLINE_THRESHOLD_SECONDS", 15)
	if err != nil {
		return Config{}, err
	}
	monitorPollInterval, err := positiveSeconds("WORKER_MONITOR_POLL_INTERVAL_SECONDS", 5)
	if err != nil {
		return Config{}, err
	}
	if offlineThreshold < 2*heartbeatInterval {
		return Config{}, errors.New("WORKER_OFFLINE_THRESHOLD_SECONDS must be at least twice WORKER_HEARTBEAT_INTERVAL_SECONDS")
	}
	cfg.HeartbeatInterval = heartbeatInterval
	cfg.OfflineThreshold = offlineThreshold
	cfg.MonitorPollInterval = monitorPollInterval
	recoveryPollInterval, err := positiveSeconds("TASK_RECOVERY_POLL_INTERVAL_SECONDS", 5)
	if err != nil {
		return Config{}, err
	}
	cfg.RecoveryPollInterval = recoveryPollInterval
	taskDefaultTimeout, err := boundedSeconds("TASK_DEFAULT_TIMEOUT_SECONDS", 60, 1, 3600)
	if err != nil {
		return Config{}, err
	}
	cfg.TaskDefaultTimeout = taskDefaultTimeout
	origins, err := parseOrigins(envOrDefault(
		"CORS_ALLOWED_ORIGINS",
		"http://localhost:3000,http://localhost:5173",
	))
	if err != nil {
		return Config{}, err
	}
	cfg.CORSAllowedOrigins = origins
	cancellationPollMS, err := boundedInteger("TASK_CANCELLATION_POLL_INTERVAL_MS", 500, 100, 10000)
	if err != nil {
		return Config{}, err
	}
	cfg.CancellationPollInterval = time.Duration(cancellationPollMS) * time.Millisecond
	return cfg, nil
}

func boundedInteger(key string, fallback, minimum, maximum int) (int, error) {
	value, err := strconv.Atoi(envOrDefault(key, strconv.Itoa(fallback)))
	if err != nil || value < minimum || value > maximum {
		return 0, fmt.Errorf("%s must be an integer between %d and %d", key, minimum, maximum)
	}
	return value, nil
}

func parseOrigins(value string) ([]string, error) {
	parts := strings.Split(value, ",")
	origins := make([]string, 0, len(parts))
	seen := make(map[string]struct{})
	for _, part := range parts {
		origin := strings.TrimSpace(part)
		parsed, err := url.Parse(origin)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" ||
			(parsed.Scheme != "http" && parsed.Scheme != "https") ||
			parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
			return nil, fmt.Errorf("CORS_ALLOWED_ORIGINS contains invalid origin %q", origin)
		}
		if _, ok := seen[origin]; !ok {
			seen[origin] = struct{}{}
			origins = append(origins, origin)
		}
	}
	return origins, nil
}

func boundedSeconds(key string, fallback, minimum, maximum int) (time.Duration, error) {
	value, err := strconv.Atoi(envOrDefault(key, strconv.Itoa(fallback)))
	if err != nil || value < minimum || value > maximum {
		return 0, fmt.Errorf("%s must be an integer between %d and %d", key, minimum, maximum)
	}
	return time.Duration(value) * time.Second, nil
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func positiveSeconds(key string, fallback int) (time.Duration, error) {
	value, err := strconv.Atoi(envOrDefault(key, strconv.Itoa(fallback)))
	if err != nil || value < 1 {
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	return time.Duration(value) * time.Second, nil
}
