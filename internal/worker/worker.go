package worker

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/queue"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/store"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/task"
)

type Worker struct {
	store  store.Store
	queue  queue.Queue
	logger *log.Logger
	sleep  func(context.Context, time.Duration) error
}

func New(tasks store.Store, tasksQueue queue.Queue, logger *log.Logger) *Worker {
	return &Worker{
		store: tasks, queue: tasksQueue, logger: logger,
		sleep: func(ctx context.Context, duration time.Duration) error {
			timer := time.NewTimer(duration)
			defer timer.Stop()
			select {
			case <-timer.C:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
	}
}

func (w *Worker) Run(ctx context.Context) error {
	w.logger.Print("worker started and waiting for tasks")
	for {
		id, err := w.queue.Pop(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("pop task: %w", err)
		}
		if err := w.Execute(ctx, id); err != nil {
			w.logger.Printf("task %s processing error: %v", id, err)
		}
	}
}

func (w *Worker) Execute(ctx context.Context, id string) error {
	value, claimed, err := w.store.Claim(ctx, id)
	if err != nil {
		return fmt.Errorf("claim: %w", err)
	}
	if !claimed {
		w.logger.Printf("task %s skipped because it is not PENDING", id)
		return nil
	}
	w.logger.Printf("task %s started", id)
	payload, err := task.ParseSleepPayload(value.Payload)
	if err == nil && value.Type != "sleep" {
		err = fmt.Errorf("unsupported task type %q", value.Type)
	}
	if err == nil {
		err = w.sleep(ctx, time.Duration(payload.DurationSeconds)*time.Second)
	}
	if err != nil {
		message := err.Error()
		completionCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if updateErr := w.store.Complete(completionCtx, id, task.StatusFailed, &message); updateErr != nil {
			return fmt.Errorf("execute: %v; mark failed: %w", err, updateErr)
		}
		w.logger.Printf("task %s failed: %v", id, err)
		return nil
	}
	completionCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := w.store.Complete(completionCtx, id, task.StatusSucceeded, nil); err != nil {
		return fmt.Errorf("mark succeeded: %w", err)
	}
	w.logger.Printf("task %s succeeded", id)
	return nil
}
