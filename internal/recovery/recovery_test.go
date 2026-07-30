package recovery

import (
	"context"
	"io"
	"log"
	"sync"
	"testing"
	"time"

	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/store"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/task"
)

type record struct {
	id            string
	workerID      *string
	workerStatus  store.WorkerStatus
	status        task.Status
	attemptCount  int
	maxRetries    int
	errorMessage  string
	nextAttemptAt *time.Time
}

type fakeStore struct {
	mu      sync.Mutex
	now     time.Time
	records map[string]record
	calls   chan struct{}
}

func (s *fakeStore) RecoverAbandonedTasks(
	_ context.Context,
	baseDelay, maxDelay time.Duration,
	limit int,
) ([]store.RecoveredTask, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	values := make([]store.RecoveredTask, 0)
	for id, value := range s.records {
		if len(values) == limit {
			break
		}
		if value.status != task.StatusRunning ||
			value.workerID == nil ||
			value.workerStatus != store.WorkerOffline {
			continue
		}
		workerID := *value.workerID
		value.workerID = nil
		value.errorMessage = "owning worker " + workerID + " went offline"
		recovered := store.RecoveredTask{
			ID: id, WorkerID: workerID, AttemptCount: value.attemptCount,
		}
		if value.attemptCount <= value.maxRetries {
			value.status = task.StatusRetrying
			next := s.now.Add(task.Backoff(value.attemptCount, baseDelay, maxDelay))
			value.nextAttemptAt = &next
			recovered.Status = task.StatusRetrying
			recovered.NextAttemptAt = &next
		} else {
			value.status = task.StatusFailed
			value.nextAttemptAt = nil
			recovered.Status = task.StatusFailed
		}
		s.records[id] = value
		values = append(values, recovered)
	}
	if s.calls != nil {
		s.calls <- struct{}{}
	}
	return values, nil
}

func workerID(value string) *string { return &value }

func TestRecoveryAppliesRetrySemantics(t *testing.T) {
	now := time.Now()
	tasks := &fakeStore{
		now: now,
		records: map[string]record{
			"retry": {
				id: "retry", workerID: workerID("offline"), workerStatus: store.WorkerOffline,
				status: task.StatusRunning, attemptCount: 2, maxRetries: 2,
			},
			"failed": {
				id: "failed", workerID: workerID("offline"), workerStatus: store.WorkerOffline,
				status: task.StatusRunning, attemptCount: 2, maxRetries: 1,
			},
			"active-owner": {
				id: "active-owner", workerID: workerID("active"), workerStatus: store.WorkerActive,
				status: task.StatusRunning, attemptCount: 1, maxRetries: 2,
			},
			"stopped-owner": {
				id: "stopped-owner", workerID: workerID("stopped"), workerStatus: store.WorkerStopped,
				status: task.StatusRunning, attemptCount: 1, maxRetries: 2,
			},
			"not-running": {
				id: "not-running", workerID: workerID("offline"), workerStatus: store.WorkerOffline,
				status: task.StatusPending, attemptCount: 1, maxRetries: 2,
			},
		},
	}
	recovery := New(tasks, log.New(io.Discard, "", 0), time.Second, 2*time.Second, time.Minute)
	if err := recovery.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}

	retry := tasks.records["retry"]
	if retry.status != task.StatusRetrying || retry.workerID != nil || retry.attemptCount != 2 {
		t.Fatalf("unexpected retry recovery: %#v", retry)
	}
	if retry.nextAttemptAt == nil || !retry.nextAttemptAt.Equal(now.Add(4*time.Second)) {
		t.Fatalf("next_attempt_at = %v, want %s", retry.nextAttemptAt, now.Add(4*time.Second))
	}
	if retry.errorMessage != "owning worker offline went offline" {
		t.Fatalf("error message = %q", retry.errorMessage)
	}
	failed := tasks.records["failed"]
	if failed.status != task.StatusFailed || failed.workerID != nil || failed.nextAttemptAt != nil {
		t.Fatalf("unexpected final recovery: %#v", failed)
	}
	for _, id := range []string{"active-owner", "stopped-owner", "not-running"} {
		if tasks.records[id].status != map[string]task.Status{
			"active-owner":  task.StatusRunning,
			"stopped-owner": task.StatusRunning,
			"not-running":   task.StatusPending,
		}[id] {
			t.Fatalf("%s was incorrectly recovered", id)
		}
	}
}

func TestMultipleRecoveryCallsRecoverOnce(t *testing.T) {
	tasks := &fakeStore{
		now: time.Now(),
		records: map[string]record{
			"task": {
				workerID: workerID("offline"), workerStatus: store.WorkerOffline,
				status: task.StatusRunning, attemptCount: 1, maxRetries: 1,
			},
		},
	}
	var wg sync.WaitGroup
	counts := make(chan int, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			values, _ := tasks.RecoverAbandonedTasks(context.Background(), time.Second, time.Minute, 10)
			counts <- len(values)
		}()
	}
	wg.Wait()
	close(counts)
	total := 0
	for count := range counts {
		total += count
	}
	if total != 1 {
		t.Fatalf("total recovered = %d, want 1", total)
	}
}

func TestRecoveryLoopStopsOnCancellation(t *testing.T) {
	tasks := &fakeStore{now: time.Now(), records: make(map[string]record), calls: make(chan struct{}, 10)}
	recovery := New(tasks, log.New(io.Discard, "", 0), 10*time.Millisecond, time.Second, time.Minute)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- recovery.Run(ctx) }()
	select {
	case <-tasks.calls:
	case <-time.After(time.Second):
		t.Fatal("recovery did not poll")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("recovery did not stop")
	}
}
