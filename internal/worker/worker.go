package worker

import (
	"context"
	"fmt"
	"log"
	"sync"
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
	id     string
	name   string
	host   string
	limit  int
}

func New(tasks store.Store, tasksQueue queue.Queue, logger *log.Logger, id, name, hostname string, concurrency int) *Worker {
	return &Worker{
		store: tasks, queue: tasksQueue, logger: logger,
		id: id, name: name, host: hostname, limit: concurrency,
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

func (w *Worker) Run(ctx context.Context) (runErr error) {
	if _, err := w.store.RegisterWorker(ctx, w.id, w.host); err != nil {
		return fmt.Errorf("register worker: %w", err)
	}
	w.logger.Printf("%s registered with concurrency %d", w.name, w.limit)
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := w.store.StopWorker(stopCtx, w.id); err != nil {
			if runErr == nil {
				runErr = fmt.Errorf("stop worker: %w", err)
			} else {
				w.logger.Printf("%s could not be marked STOPPED: %v", w.name, err)
			}
			return
		}
		w.logger.Printf("%s marked STOPPED", w.name)
	}()

	slots := make(chan struct{}, w.limit)
	var tasks sync.WaitGroup
	for {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			tasks.Wait()
			return nil
		}
		id, err := w.queue.Pop(ctx)
		if err != nil {
			<-slots
			if ctx.Err() != nil {
				tasks.Wait()
				return nil
			}
			return fmt.Errorf("pop task: %w", err)
		}
		tasks.Add(1)
		go func() {
			defer tasks.Done()
			defer func() { <-slots }()
			if err := w.Execute(ctx, id); err != nil {
				w.logger.Printf("%s task %s processing error: %v", w.name, id, err)
			}
		}()
	}
}

func (w *Worker) Execute(ctx context.Context, id string) error {
	value, claimed, err := w.store.Claim(ctx, id)
	if err != nil {
		return fmt.Errorf("claim: %w", err)
	}
	if !claimed {
		w.logger.Printf("%s failed to claim task %s because it was already running or completed", w.name, id)
		return nil
	}
	w.logger.Printf("%s claimed task %s", w.name, id)
	w.logger.Printf("%s processing task %s", w.name, id)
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
		w.logger.Printf("%s task %s failed: %v", w.name, id, err)
		return nil
	}
	completionCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := w.store.Complete(completionCtx, id, task.StatusSucceeded, nil); err != nil {
		return fmt.Errorf("mark succeeded: %w", err)
	}
	w.logger.Printf("%s task %s succeeded", w.name, id)
	return nil
}
