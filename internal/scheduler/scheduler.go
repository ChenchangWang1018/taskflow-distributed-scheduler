package scheduler

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/queue"
)

type Store interface {
	ReadyRetries(context.Context, int) ([]string, error)
}

type Scheduler struct {
	store    Store
	queue    queue.Queue
	logger   *log.Logger
	interval time.Duration
	batch    int
}

func New(tasks Store, tasksQueue queue.Queue, logger *log.Logger, interval time.Duration) *Scheduler {
	return &Scheduler{
		store: tasks, queue: tasksQueue, logger: logger, interval: interval, batch: 100,
	}
}

func (s *Scheduler) Run(ctx context.Context) error {
	s.logger.Printf("retry scheduler started with poll interval %s", s.interval)
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		if err := s.RunOnce(ctx); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			s.logger.Printf("retry scheduling error: %v", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func (s *Scheduler) RunOnce(ctx context.Context) error {
	ids, err := s.store.ReadyRetries(ctx, s.batch)
	if err != nil {
		return fmt.Errorf("select ready retries: %w", err)
	}
	for _, id := range ids {
		if err := s.queue.Push(ctx, id); err != nil {
			return fmt.Errorf("enqueue retry %s: %w", id, err)
		}
		s.logger.Printf("retry scheduler re-enqueued task %s", id)
	}
	return nil
}
