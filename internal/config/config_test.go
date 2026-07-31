package config

import (
	"strings"
	"testing"
	"time"
)

func TestHeartbeatDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("WORKER_HEARTBEAT_INTERVAL_SECONDS", "")
	t.Setenv("WORKER_OFFLINE_THRESHOLD_SECONDS", "")
	t.Setenv("WORKER_MONITOR_POLL_INTERVAL_SECONDS", "")
	t.Setenv("TASK_RECOVERY_POLL_INTERVAL_SECONDS", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HeartbeatInterval != 5*time.Second {
		t.Fatalf("heartbeat interval = %s, want 5s", cfg.HeartbeatInterval)
	}
	if cfg.OfflineThreshold != 15*time.Second {
		t.Fatalf("offline threshold = %s, want 15s", cfg.OfflineThreshold)
	}
	if cfg.MonitorPollInterval != 5*time.Second {
		t.Fatalf("monitor poll interval = %s, want 5s", cfg.MonitorPollInterval)
	}
	if cfg.RecoveryPollInterval != 5*time.Second {
		t.Fatalf("recovery poll interval = %s, want 5s", cfg.RecoveryPollInterval)
	}
	if cfg.TaskDefaultTimeout != 60*time.Second {
		t.Fatalf("task default timeout = %s, want 60s", cfg.TaskDefaultTimeout)
	}
	if cfg.CancellationPollInterval != 500*time.Millisecond {
		t.Fatalf("cancellation poll interval = %s, want 500ms", cfg.CancellationPollInterval)
	}
}

func TestCancellationPollIntervalValidation(t *testing.T) {
	for _, value := range []string{"99", "10001", "invalid"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://example")
			t.Setenv("TASK_CANCELLATION_POLL_INTERVAL_MS", value)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), "TASK_CANCELLATION_POLL_INTERVAL_MS") {
				t.Fatalf("Load() error = %v", err)
			}
		})
	}
}

func TestTaskDefaultTimeoutValidation(t *testing.T) {
	for _, value := range []string{"0", "3601", "not-a-number"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://example")
			t.Setenv("TASK_DEFAULT_TIMEOUT_SECONDS", value)
			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), "TASK_DEFAULT_TIMEOUT_SECONDS") {
				t.Fatalf("Load() error = %v", err)
			}
		})
	}
}

func TestCORSAllowedOrigins(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("CORS_ALLOWED_ORIGINS", " http://localhost:3000,https://dashboard.example ")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.CORSAllowedOrigins) != 2 ||
		cfg.CORSAllowedOrigins[0] != "http://localhost:3000" ||
		cfg.CORSAllowedOrigins[1] != "https://dashboard.example" {
		t.Fatalf("origins = %#v", cfg.CORSAllowedOrigins)
	}
	for _, value := range []string{"*", "localhost:3000", "http://localhost:3000/path"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("CORS_ALLOWED_ORIGINS", value)
			if _, err := Load(); err == nil {
				t.Fatalf("invalid origins %q accepted", value)
			}
		})
	}
}

func TestRecoveryPollIntervalValidation(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example")
	t.Setenv("TASK_RECOVERY_POLL_INTERVAL_SECONDS", "0")
	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "TASK_RECOVERY_POLL_INTERVAL_SECONDS") {
		t.Fatalf("Load() error = %v", err)
	}
}

func TestHeartbeatConfigurationValidation(t *testing.T) {
	tests := []struct {
		name      string
		heartbeat string
		threshold string
		poll      string
		want      string
	}{
		{"zero heartbeat", "0", "15", "5", "WORKER_HEARTBEAT_INTERVAL_SECONDS"},
		{"negative threshold", "5", "-1", "5", "WORKER_OFFLINE_THRESHOLD_SECONDS"},
		{"zero poll", "5", "15", "0", "WORKER_MONITOR_POLL_INTERVAL_SECONDS"},
		{"insufficient threshold", "5", "9", "5", "at least twice"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", "postgres://example")
			t.Setenv("WORKER_HEARTBEAT_INTERVAL_SECONDS", test.heartbeat)
			t.Setenv("WORKER_OFFLINE_THRESHOLD_SECONDS", test.threshold)
			t.Setenv("WORKER_MONITOR_POLL_INTERVAL_SECONDS", test.poll)
			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Load() error = %v, want text %q", err, test.want)
			}
		})
	}
}
