package monitor

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/store"
)

type Store interface {
	MarkStaleWorkersOffline(context.Context, time.Duration) ([]store.WorkerRecord, error)
}

type Monitor struct {
	store     Store
	logger    *log.Logger
	threshold time.Duration
	interval  time.Duration
}

func New(workers Store, logger *log.Logger, threshold, interval time.Duration) *Monitor {
	return &Monitor{store: workers, logger: logger, threshold: threshold, interval: interval}
}

func (m *Monitor) Run(ctx context.Context) error {
	m.logger.Printf("worker monitor started with threshold %s and poll interval %s", m.threshold, m.interval)
	ticker := time.NewTicker(m.interval)
	defer ticker.Stop()
	for {
		if err := m.RunOnce(ctx); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			m.logger.Printf("offline detection error: %v", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func (m *Monitor) RunOnce(ctx context.Context) error {
	workers, err := m.store.MarkStaleWorkersOffline(ctx, m.threshold)
	if err != nil {
		return fmt.Errorf("mark stale workers offline: %w", err)
	}
	for _, worker := range workers {
		m.logger.Printf(
			"marked worker %s OFFLINE; last seen at %s",
			worker.ID,
			worker.LastSeen.Format(time.RFC3339),
		)
	}
	return nil
}
