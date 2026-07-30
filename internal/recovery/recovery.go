package recovery

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/store"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/task"
)

type Store interface {
	RecoverAbandonedTasks(context.Context, time.Duration, time.Duration, int) ([]store.RecoveredTask, error)
}

type Recovery struct {
	store     Store
	logger    *log.Logger
	interval  time.Duration
	baseDelay time.Duration
	maxDelay  time.Duration
	batch     int
}

func New(
	tasks Store,
	logger *log.Logger,
	interval, baseDelay, maxDelay time.Duration,
) *Recovery {
	return &Recovery{
		store: tasks, logger: logger, interval: interval,
		baseDelay: baseDelay, maxDelay: maxDelay, batch: 100,
	}
}

func (r *Recovery) Run(ctx context.Context) error {
	r.logger.Printf("task recovery started with poll interval %s", r.interval)
	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	for {
		if err := r.RunOnce(ctx); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			r.logger.Printf("task recovery error: %v", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func (r *Recovery) RunOnce(ctx context.Context) error {
	recovered, err := r.store.RecoverAbandonedTasks(ctx, r.baseDelay, r.maxDelay, r.batch)
	if err != nil {
		return fmt.Errorf("recover abandoned tasks: %w", err)
	}
	for _, value := range recovered {
		r.logger.Printf(
			"recovery found abandoned task %s from offline worker %s",
			value.ID,
			value.WorkerID,
		)
		if value.Status == task.StatusRetrying {
			r.logger.Printf(
				"task %s moved to RETRYING after abandoned attempt %d; next attempt at %s",
				value.ID,
				value.AttemptCount,
				value.NextAttemptAt.Format(time.RFC3339),
			)
		} else {
			r.logger.Printf("task %s marked FAILED because retries were exhausted", value.ID)
		}
	}
	return nil
}
