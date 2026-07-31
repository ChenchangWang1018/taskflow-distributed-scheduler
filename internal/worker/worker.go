package worker

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/queue"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/store"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/task"
)

type Worker struct {
	store                    store.Store
	queue                    queue.Queue
	logger                   *log.Logger
	sleep                    func(context.Context, time.Duration) error
	id                       string
	name                     string
	host                     string
	limit                    int
	retryBaseDelay           time.Duration
	retryMaxDelay            time.Duration
	heartbeatInterval        time.Duration
	cancellationPollInterval time.Duration
}

func New(
	tasks store.Store,
	tasksQueue queue.Queue,
	logger *log.Logger,
	id, name, hostname string,
	concurrency int,
	retryBaseDelay, retryMaxDelay time.Duration,
	heartbeatInterval time.Duration,
	optionalCancellationPollInterval ...time.Duration,
) *Worker {
	cancellationPollInterval := 500 * time.Millisecond
	if len(optionalCancellationPollInterval) > 0 {
		cancellationPollInterval = optionalCancellationPollInterval[0]
	}
	return &Worker{
		store: tasks, queue: tasksQueue, logger: logger,
		id: id, name: name, host: hostname, limit: concurrency,
		retryBaseDelay: retryBaseDelay, retryMaxDelay: retryMaxDelay,
		heartbeatInterval:        heartbeatInterval,
		cancellationPollInterval: cancellationPollInterval,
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
	runCtx, stopRun := context.WithCancel(ctx)
	lifecycleLost := make(chan struct{})
	var heartbeat sync.WaitGroup
	heartbeat.Add(1)
	go func() {
		defer heartbeat.Done()
		w.runHeartbeat(runCtx, stopRun, lifecycleLost)
	}()
	defer func() {
		stopRun()
		heartbeat.Wait()
		select {
		case <-lifecycleLost:
			return
		default:
		}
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
		case <-runCtx.Done():
			tasks.Wait()
			return nil
		}
		id, err := w.queue.Pop(runCtx)
		if err != nil {
			<-slots
			if runCtx.Err() != nil {
				tasks.Wait()
				return nil
			}
			return fmt.Errorf("pop task: %w", err)
		}
		tasks.Add(1)
		go func() {
			defer tasks.Done()
			defer func() { <-slots }()
			if err := w.Execute(runCtx, id); err != nil {
				w.logger.Printf("%s task %s processing error: %v", w.name, id, err)
			}
		}()
	}
}

func (w *Worker) runHeartbeat(ctx context.Context, stopRun context.CancelFunc, lifecycleLost chan<- struct{}) {
	ticker := time.NewTicker(w.heartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			updated, err := w.store.UpdateWorkerHeartbeat(ctx, w.id)
			if err != nil {
				if ctx.Err() == nil {
					w.logger.Printf("%s heartbeat update failed: %v", w.name, err)
				}
				continue
			}
			if !updated {
				w.logger.Printf("%s is no longer ACTIVE; stopping worker process", w.name)
				close(lifecycleLost)
				stopRun()
				return
			}
		}
	}
}

func (w *Worker) Execute(ctx context.Context, id string) error {
	value, claimed, err := w.store.Claim(ctx, id, w.id)
	if err != nil {
		return fmt.Errorf("claim: %w", err)
	}
	if !claimed {
		w.logger.Printf("%s failed to claim task %s because it was already running or completed", w.name, id)
		return nil
	}
	timeoutSeconds := value.TimeoutSeconds
	if timeoutSeconds == 0 {
		// Compatibility for in-memory callers and rows created before the
		// additive timeout migration is applied.
		timeoutSeconds = task.DefaultTimeoutSeconds
	}
	timeout := time.Duration(timeoutSeconds) * time.Second
	w.logger.Printf("%s claimed task %s attempt %d with timeout %s", w.name, id, value.AttemptCount, timeout)
	w.logger.Printf("%s processing task %s attempt %d", w.name, id, value.AttemptCount)
	attemptCtx, cancelAttempt := context.WithTimeout(ctx, timeout)
	cancellationTicker := time.NewTicker(w.cancellationPollInterval)
	defer cancellationTicker.Stop()
	result := make(chan error, 1)
	go func() {
		result <- task.Execute(attemptCtx, value, w.sleep)
	}()
	timedOut := false
	explicitlyCancelled := false

waitForAttempt:
	for {
		select {
		case err = <-result:
			timedOut = errors.Is(attemptCtx.Err(), context.DeadlineExceeded)
			break waitForAttempt
		case <-attemptCtx.Done():
			err = attemptCtx.Err()
			timedOut = errors.Is(err, context.DeadlineExceeded)
			break waitForAttempt
		case <-cancellationTicker.C:
			requested, checkErr := w.store.IsTaskCancellationRequested(
				attemptCtx, id, w.id, value.AttemptCount,
			)
			if checkErr != nil {
				if attemptCtx.Err() == nil {
					w.logger.Printf("%s task %s cancellation check failed: %v", w.name, id, checkErr)
				}
				continue
			}
			if requested {
				explicitlyCancelled = true
				err = context.Canceled
				w.logger.Printf("%s observed cancellation for task %s attempt %d", w.name, id, value.AttemptCount)
				break waitForAttempt
			}
		}
	}
	cancelAttempt()
	if explicitlyCancelled {
		message := "task cancelled by request"
		completionCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if cancelErr := w.store.CompleteTaskCancellation(
			completionCtx, id, w.id, value.AttemptCount, message,
		); cancelErr != nil {
			if errors.Is(cancelErr, store.ErrStaleCompletion) {
				w.logger.Printf("stale cancellation rejected for task %s by worker %s", id, w.id)
				return nil
			}
			return fmt.Errorf("record cancellation: %w", cancelErr)
		}
		w.logger.Printf("task %s attempt %d marked CANCELLED", id, value.AttemptCount)
		return nil
	}
	if err != nil {
		message := err.Error()
		if timedOut {
			message = fmt.Sprintf("task execution timed out after %s", timeout)
			w.logger.Printf("%s task %s timed out on attempt %d after %s", w.name, id, value.AttemptCount, timeout)
		}
		completionCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		delay := task.Backoff(value.AttemptCount, w.retryBaseDelay, w.retryMaxDelay)
		nextAttemptAt := time.Now().UTC().Add(delay)
		attemptStatus := task.AttemptFailed
		if timedOut {
			attemptStatus = task.AttemptTimedOut
		}
		status, updateErr := w.store.FailAttempt(
			completionCtx, id, w.id, message, nextAttemptAt, attemptStatus,
		)
		if updateErr != nil {
			if errors.Is(updateErr, store.ErrStaleCompletion) {
				w.logger.Printf("stale completion rejected for task %s by worker %s", id, w.id)
				return nil
			}
			return fmt.Errorf("execute: %v; record failure: %w", err, updateErr)
		}
		w.logger.Printf("%s task %s failed on attempt %d: %v", w.name, id, value.AttemptCount, err)
		if status == task.StatusRetrying {
			if timedOut {
				w.logger.Printf("task %s moved to RETRYING after timeout", id)
			} else {
				w.logger.Printf("task %s scheduled for retry at %s", id, nextAttemptAt.Format(time.RFC3339))
			}
		} else {
			if timedOut {
				w.logger.Printf("task %s marked FAILED after timeout because retries were exhausted", id)
			} else {
				w.logger.Printf("%s task %s exhausted retries and is FAILED", w.name, id)
			}
		}
		return nil
	}
	completionCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := w.store.Complete(completionCtx, id, w.id, task.StatusSucceeded, nil); err != nil {
		if errors.Is(err, store.ErrStaleCompletion) {
			w.logger.Printf("stale completion rejected for task %s by worker %s", id, w.id)
			return nil
		}
		return fmt.Errorf("mark succeeded: %w", err)
	}
	w.logger.Printf("%s task %s succeeded on attempt %d", w.name, id, value.AttemptCount)
	return nil
}
