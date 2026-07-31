package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/store"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/task"
)

type memoryStore struct {
	mu                sync.Mutex
	tasks             map[string]task.Task
	claims            map[string]int
	registered        chan store.WorkerRecord
	stopped           chan string
	completed         chan string
	registeredData    store.WorkerRecord
	workers           map[string]store.WorkerRecord
	heartbeats        chan string
	heartbeatAttempts chan struct{}
	heartbeatErr      error
	attempts          map[string][]task.Attempt
}

func newMemoryStore(tasks ...task.Task) *memoryStore {
	values := make(map[string]task.Task, len(tasks))
	for _, value := range tasks {
		values[value.ID] = value
	}
	return &memoryStore{
		tasks:             values,
		claims:            make(map[string]int),
		registered:        make(chan store.WorkerRecord, 1),
		stopped:           make(chan string, 1),
		completed:         make(chan string, len(tasks)),
		workers:           make(map[string]store.WorkerRecord),
		heartbeats:        make(chan string, 100),
		heartbeatAttempts: make(chan struct{}, 100),
		attempts:          make(map[string][]task.Attempt),
	}
}

func (s *memoryStore) Create(_ context.Context, value task.Task) (task.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tasks[value.ID] = value
	return value, nil
}

func (s *memoryStore) List(context.Context) ([]task.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	values := make([]task.Task, 0, len(s.tasks))
	for _, value := range s.tasks {
		values = append(values, value)
	}
	return values, nil
}

func (s *memoryStore) ListTasks(context.Context, store.ListOptions) ([]task.Task, int, error) {
	values, err := s.List(context.Background())
	return values, len(values), err
}

func (s *memoryStore) ListWorkers(context.Context, store.ListOptions) ([]store.WorkerRecord, int, error) {
	return nil, 0, nil
}

func (s *memoryStore) GetWorker(context.Context, string) (store.WorkerRecord, error) {
	return store.WorkerRecord{}, store.ErrNotFound
}

func (s *memoryStore) Stats(context.Context) (store.SystemStats, error) {
	return store.SystemStats{}, nil
}

func (s *memoryStore) RequestTaskCancellation(_ context.Context, id string) (task.Task, store.CancellationResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, ok := s.tasks[id]
	if !ok {
		return task.Task{}, "", store.ErrNotFound
	}
	now := time.Now()
	switch value.Status {
	case task.StatusPending, task.StatusRetrying:
		value.Status = task.StatusCancelled
		value.CancellationRequestedAt = &now
		value.NextAttemptAt = nil
		value.WorkerID = nil
		value.CompletedAt = &now
		message := "task cancelled by request"
		value.ErrorMessage = &message
		s.tasks[id] = value
		return value, store.CancellationImmediate, nil
	case task.StatusRunning:
		pending := value.CancellationRequestedAt != nil
		value.CancellationRequestedAt = &now
		s.tasks[id] = value
		if pending {
			return value, store.CancellationPending, nil
		}
		return value, store.CancellationRequested, nil
	default:
		return value, store.CancellationTerminal, nil
	}
}

func TestPendingAndRetryingCancellationCannotExecute(t *testing.T) {
	for _, status := range []task.Status{task.StatusPending, task.StatusRetrying} {
		t.Run(string(status), func(t *testing.T) {
			value := testTask("cancel-before-run-" + string(status))
			value.Status = status
			if status == task.StatusRetrying {
				next := time.Now().Add(time.Hour)
				value.NextAttemptAt = &next
				staleWorkerID := "stale-owner"
				value.WorkerID = &staleWorkerID
			}
			tasks := newMemoryStore(value)
			cancelled, result, err := tasks.RequestTaskCancellation(context.Background(), value.ID)
			if err != nil || result != store.CancellationImmediate || cancelled.Status != task.StatusCancelled {
				t.Fatalf("RequestTaskCancellation() = %#v, %s, %v", cancelled, result, err)
			}
			if cancelled.AttemptCount != value.AttemptCount || cancelled.NextAttemptAt != nil || cancelled.WorkerID != nil {
				t.Fatalf("cancelled state = %#v", cancelled)
			}
			if _, claimed, _ := tasks.Claim(context.Background(), value.ID, "worker"); claimed {
				t.Fatal("stale queue message claimed a CANCELLED task")
			}
			attempts, _ := tasks.ListTaskAttempts(context.Background(), value.ID)
			if len(attempts) != 0 {
				t.Fatalf("unstarted cancellation fabricated attempts: %#v", attempts)
			}
			ready, _ := tasks.ReadyRetries(context.Background(), 10)
			if len(ready) != 0 {
				t.Fatalf("cancelled retry became ready: %#v", ready)
			}
		})
	}
}

func TestRunningCancellationKeepsWorkerHealthy(t *testing.T) {
	first := testTask("running-cancel")
	first.TimeoutSeconds = 10
	second := testTask("after-cancel")
	tasks := newMemoryStore(first, second)
	queue := &channelQueue{ids: make(chan string, 2)}
	queue.ids <- first.ID
	queue.ids <- second.ID
	worker := New(tasks, queue, log.New(io.Discard, "", 0), "cancel-worker", "worker-cancel",
		"test-host", 1, time.Second, time.Minute, time.Hour, 10*time.Millisecond)
	var calls int
	var callsMu sync.Mutex
	worker.sleep = func(ctx context.Context, _ time.Duration) error {
		callsMu.Lock()
		calls++
		call := calls
		callsMu.Unlock()
		if call == 1 {
			<-ctx.Done()
			return ctx.Err()
		}
		return nil
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- worker.Run(ctx) }()
	<-tasks.registered
	deadline := time.After(time.Second)
	for {
		tasks.mu.Lock()
		claimed := tasks.claims[first.ID] == 1
		tasks.mu.Unlock()
		if claimed {
			break
		}
		select {
		case <-deadline:
			t.Fatal("first task was not claimed")
		default:
			time.Sleep(time.Millisecond)
		}
	}
	if _, result, err := tasks.RequestTaskCancellation(context.Background(), first.ID); err != nil || result != store.CancellationRequested {
		t.Fatalf("request cancellation = %s, %v", result, err)
	}
	select {
	case completedID := <-tasks.completed:
		if completedID != second.ID {
			t.Fatalf("completed = %s, want %s", completedID, second.ID)
		}
	case <-time.After(time.Second):
		t.Fatal("worker did not execute another task after cancellation")
	}
	cancelled, _ := tasks.Get(context.Background(), first.ID)
	attempts, _ := tasks.ListTaskAttempts(context.Background(), first.ID)
	if cancelled.Status != task.StatusCancelled || cancelled.AttemptCount != 1 ||
		len(attempts) != 1 || attempts[0].Status != task.AttemptCancelled || attempts[0].CompletedAt == nil {
		t.Fatalf("cancelled task/attempt = %#v / %#v", cancelled, attempts)
	}
	tasks.mu.Lock()
	workerStatus := tasks.workers["cancel-worker"].Status
	tasks.mu.Unlock()
	if workerStatus != store.WorkerActive {
		t.Fatalf("worker status = %s", workerStatus)
	}
	stop()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func (s *memoryStore) IsTaskCancellationRequested(_ context.Context, id, workerID string, attempt int) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, ok := s.tasks[id]
	return ok && value.Status == task.StatusRunning && value.WorkerID != nil &&
		*value.WorkerID == workerID && value.AttemptCount == attempt &&
		value.CancellationRequestedAt != nil, nil
}

func (s *memoryStore) CompleteTaskCancellation(
	_ context.Context, id, workerID string, attempt int, message string,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, ok := s.tasks[id]
	if !ok || value.Status != task.StatusRunning || value.WorkerID == nil ||
		*value.WorkerID != workerID || value.AttemptCount != attempt || value.CancellationRequestedAt == nil {
		return store.ErrStaleCompletion
	}
	if !s.closeAttempt(id, attempt, workerID, task.AttemptCancelled, &message) {
		return store.ErrStaleCompletion
	}
	value.Status = task.StatusCancelled
	value.ErrorMessage = &message
	value.WorkerID = nil
	value.NextAttemptAt = nil
	s.tasks[id] = value
	return nil
}

func (s *memoryStore) ListTaskAttempts(_ context.Context, taskID string) ([]task.Attempt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]task.Attempt(nil), s.attempts[taskID]...), nil
}

func (s *memoryStore) Get(_ context.Context, id string) (task.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, ok := s.tasks[id]
	if !ok {
		return task.Task{}, store.ErrNotFound
	}
	return value, nil
}

func (s *memoryStore) Claim(_ context.Context, id, workerID string) (task.Task, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, ok := s.tasks[id]
	if !ok || value.Status != task.StatusPending {
		return task.Task{}, false, nil
	}
	if worker, exists := s.workers[workerID]; exists && worker.Status != store.WorkerActive {
		return task.Task{}, false, nil
	}
	value.Status = task.StatusRunning
	value.AttemptCount++
	value.WorkerID = &workerID
	now := time.Now()
	hostname := s.workers[workerID].Hostname
	s.attempts[id] = append(s.attempts[id], task.Attempt{
		ID: fmt.Sprintf("%s-%d", id, value.AttemptCount), TaskID: id,
		AttemptNumber: value.AttemptCount, WorkerID: &workerID, WorkerHostname: &hostname,
		TimeoutSeconds: value.TimeoutSeconds, Status: task.AttemptRunning,
		StartedAt: now, CreatedAt: now, UpdatedAt: now,
	})
	s.tasks[id] = value
	s.claims[id]++
	return value, true, nil
}

func (s *memoryStore) Fail(
	_ context.Context,
	id, workerID, message string,
	nextAttemptAt time.Time,
) (task.Status, error) {
	return s.FailAttempt(context.Background(), id, workerID, message, nextAttemptAt, task.AttemptFailed)
}

func (s *memoryStore) FailAttempt(
	_ context.Context,
	id, workerID, message string,
	nextAttemptAt time.Time,
	attemptStatus task.AttemptStatus,
) (task.Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, ok := s.tasks[id]
	if !ok || value.Status != task.StatusRunning || value.WorkerID == nil || *value.WorkerID != workerID {
		return "", store.ErrStaleCompletion
	}
	if worker, exists := s.workers[workerID]; exists && worker.Status != store.WorkerActive {
		return "", store.ErrStaleCompletion
	}
	if !s.closeAttempt(id, value.AttemptCount, workerID, attemptStatus, &message) {
		return "", store.ErrStaleCompletion
	}
	value.ErrorMessage = &message
	if value.AttemptCount <= value.MaxRetries {
		value.Status = task.StatusRetrying
		value.NextAttemptAt = &nextAttemptAt
	} else {
		value.Status = task.StatusFailed
		value.NextAttemptAt = nil
	}
	value.WorkerID = nil
	s.tasks[id] = value
	return value.Status, nil
}

func (s *memoryStore) RecoverAbandonedTasks(
	_ context.Context,
	baseDelay, maxDelay time.Duration,
	limit int,
) ([]store.RecoveredTask, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	recovered := make([]store.RecoveredTask, 0)
	for id, value := range s.tasks {
		if len(recovered) == limit {
			break
		}
		if value.Status != task.StatusRunning || value.WorkerID == nil {
			continue
		}
		workerID := *value.WorkerID
		worker, ok := s.workers[workerID]
		if !ok || worker.Status != store.WorkerOffline {
			continue
		}
		message := "owning worker " + workerID + " went offline"
		s.closeAttempt(id, value.AttemptCount, workerID, task.AttemptAbandoned, &message)
		value.ErrorMessage = &message
		value.WorkerID = nil
		record := store.RecoveredTask{ID: id, WorkerID: workerID, AttemptCount: value.AttemptCount}
		if value.AttemptCount <= value.MaxRetries {
			value.Status = task.StatusRetrying
			next := time.Now().Add(task.Backoff(value.AttemptCount, baseDelay, maxDelay))
			value.NextAttemptAt = &next
			record.Status = task.StatusRetrying
			record.NextAttemptAt = &next
		} else {
			value.Status = task.StatusFailed
			value.NextAttemptAt = nil
			record.Status = task.StatusFailed
		}
		s.tasks[id] = value
		recovered = append(recovered, record)
	}
	return recovered, nil
}

func (s *memoryStore) ReadyRetries(_ context.Context, limit int) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := make([]string, 0)
	now := time.Now()
	for id, value := range s.tasks {
		if len(ids) == limit {
			break
		}
		if value.Status == task.StatusRetrying && value.NextAttemptAt != nil && !value.NextAttemptAt.After(now) {
			value.Status = task.StatusPending
			value.NextAttemptAt = nil
			value.WorkerID = nil
			s.tasks[id] = value
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (s *memoryStore) Complete(
	_ context.Context,
	id, workerID string,
	status task.Status,
	_ *string,
) error {
	s.mu.Lock()
	value, ok := s.tasks[id]
	if !ok || value.Status != task.StatusRunning || value.WorkerID == nil || *value.WorkerID != workerID {
		s.mu.Unlock()
		return store.ErrStaleCompletion
	}
	if worker, exists := s.workers[workerID]; exists && worker.Status != store.WorkerActive {
		s.mu.Unlock()
		return store.ErrStaleCompletion
	}
	if !s.closeAttempt(id, value.AttemptCount, workerID, task.AttemptSucceeded, nil) {
		s.mu.Unlock()
		return store.ErrStaleCompletion
	}
	value.Status = status
	value.WorkerID = nil
	s.tasks[id] = value
	s.mu.Unlock()
	s.completed <- id
	return nil
}

func (s *memoryStore) closeAttempt(
	id string,
	number int,
	workerID string,
	status task.AttemptStatus,
	message *string,
) bool {
	values := s.attempts[id]
	for index := range values {
		value := &values[index]
		if value.AttemptNumber == number && value.WorkerID != nil && *value.WorkerID == workerID &&
			value.Status == task.AttemptRunning {
			now := time.Now()
			duration := now.Sub(value.StartedAt).Milliseconds()
			if duration < 0 {
				duration = 0
			}
			value.Status = status
			value.CompletedAt = &now
			value.DurationMS = &duration
			value.ErrorMessage = message
			value.UpdatedAt = now
			s.attempts[id] = values
			return true
		}
	}
	return false
}

func (s *memoryStore) RegisterWorker(_ context.Context, id, hostname string) (store.WorkerRecord, error) {
	now := time.Now()
	record := store.WorkerRecord{
		ID: id, Hostname: hostname, Status: store.WorkerActive,
		StartedAt: now, LastSeen: now, CreatedAt: now,
	}
	s.mu.Lock()
	s.registeredData = record
	s.workers[id] = record
	s.mu.Unlock()
	s.registered <- record
	return record, nil
}

func (s *memoryStore) UpdateWorkerHeartbeat(_ context.Context, id string) (bool, error) {
	s.mu.Lock()
	err := s.heartbeatErr
	s.mu.Unlock()
	s.heartbeatAttempts <- struct{}{}
	if err != nil {
		return false, err
	}
	s.mu.Lock()
	record, ok := s.workers[id]
	if !ok || record.Status != store.WorkerActive {
		s.mu.Unlock()
		return false, nil
	}
	record.LastSeen = time.Now()
	s.workers[id] = record
	s.mu.Unlock()
	s.heartbeats <- id
	return true, nil
}

func (s *memoryStore) setHeartbeatError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.heartbeatErr = err
}

func (s *memoryStore) MarkStaleWorkersOffline(_ context.Context, threshold time.Duration) ([]store.WorkerRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	workers := make([]store.WorkerRecord, 0)
	for id, record := range s.workers {
		if record.Status == store.WorkerActive && now.Sub(record.LastSeen) > threshold {
			record.Status = store.WorkerOffline
			s.workers[id] = record
			workers = append(workers, record)
		}
	}
	return workers, nil
}

func (s *memoryStore) StopWorker(_ context.Context, id string) error {
	s.mu.Lock()
	record := s.workers[id]
	record.Status = store.WorkerStopped
	record.LastSeen = time.Now()
	s.workers[id] = record
	s.mu.Unlock()
	s.stopped <- id
	return nil
}

type channelQueue struct {
	ids chan string
}

func (q *channelQueue) Push(ctx context.Context, id string) error {
	select {
	case q.ids <- id:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (q *channelQueue) Pop(ctx context.Context) (string, error) {
	select {
	case id := <-q.ids:
		return id, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func testTask(id string) task.Task {
	return task.Task{
		ID:             id,
		Type:           "sleep",
		Payload:        json.RawMessage(`{"duration_seconds":1}`),
		Status:         task.StatusPending,
		TimeoutSeconds: task.DefaultTimeoutSeconds,
	}
}

func newTestWorker(tasks store.Store, tasksQueue *channelQueue, id string, concurrency int) *Worker {
	return New(
		tasks,
		tasksQueue,
		log.New(io.Discard, "", 0),
		id,
		"worker-"+id,
		"test-host",
		concurrency,
		time.Second,
		time.Minute,
		time.Hour,
	)
}

func TestWorkerRegistrationAndGracefulStop(t *testing.T) {
	tasks := newMemoryStore()
	tasksQueue := &channelQueue{ids: make(chan string)}
	worker := newTestWorker(tasks, tasksQueue, "worker-id", 1)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- worker.Run(ctx) }()

	select {
	case record := <-tasks.registered:
		if record.ID != "worker-id" || record.Hostname != "test-host" || record.Status != store.WorkerActive {
			t.Fatalf("unexpected registration: %#v", record)
		}
	case <-time.After(time.Second):
		t.Fatal("worker was not registered")
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	select {
	case id := <-tasks.stopped:
		if id != "worker-id" {
			t.Fatalf("stopped worker = %q, want worker-id", id)
		}
	default:
		t.Fatal("worker was not marked stopped")
	}
}

func TestHeartbeatUpdatesActiveWorkerAndStopsWithContext(t *testing.T) {
	tasks := newMemoryStore()
	worker := New(
		tasks,
		&channelQueue{ids: make(chan string)},
		log.New(io.Discard, "", 0),
		"heartbeat-worker",
		"worker-heartbeat",
		"test-host",
		1,
		time.Second,
		time.Minute,
		10*time.Millisecond,
	)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- worker.Run(ctx) }()
	registered := <-tasks.registered
	select {
	case <-tasks.heartbeats:
	case <-time.After(time.Second):
		t.Fatal("heartbeat was not updated")
	}
	tasks.mu.Lock()
	updated := tasks.workers[registered.ID].LastSeen
	tasks.mu.Unlock()
	if !updated.After(registered.LastSeen) {
		t.Fatal("last_seen did not advance")
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	select {
	case <-tasks.heartbeats:
		t.Fatal("heartbeat continued after Run returned")
	case <-time.After(30 * time.Millisecond):
	}
}

func TestHeartbeatDoesNotReactivateTerminalWorkers(t *testing.T) {
	for _, status := range []store.WorkerStatus{store.WorkerStopped, store.WorkerOffline} {
		t.Run(string(status), func(t *testing.T) {
			tasks := newMemoryStore()
			tasks.workers["worker"] = store.WorkerRecord{ID: "worker", Status: status}
			updated, err := tasks.UpdateWorkerHeartbeat(context.Background(), "worker")
			if err != nil {
				t.Fatal(err)
			}
			if updated || tasks.workers["worker"].Status != status {
				t.Fatalf("heartbeat changed %s worker", status)
			}
		})
	}
}

func TestTransientHeartbeatFailureDoesNotStopWorker(t *testing.T) {
	tasks := newMemoryStore()
	worker := New(
		tasks,
		&channelQueue{ids: make(chan string)},
		log.New(io.Discard, "", 0),
		"transient-worker",
		"worker-transient",
		"test-host",
		1,
		time.Second,
		time.Minute,
		10*time.Millisecond,
	)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- worker.Run(ctx) }()
	<-tasks.registered
	tasks.setHeartbeatError(errors.New("temporary database error"))
	select {
	case <-tasks.heartbeatAttempts:
	case <-time.After(time.Second):
		t.Fatal("heartbeat was not attempted")
	}
	select {
	case err := <-done:
		t.Fatalf("worker stopped after transient heartbeat failure: %v", err)
	default:
	}
	tasks.setHeartbeatError(nil)
	select {
	case <-tasks.heartbeats:
	case <-time.After(time.Second):
		t.Fatal("worker did not retry heartbeat after transient failure")
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestNonActiveHeartbeatStopsWorkerAndConsumption(t *testing.T) {
	tasks := newMemoryStore(testTask("queued-after-loss"))
	tasksQueue := &channelQueue{ids: make(chan string, 1)}
	var logs bytes.Buffer
	worker := New(
		tasks,
		tasksQueue,
		log.New(&logs, "", 0),
		"stale-worker",
		"worker-stale",
		"test-host",
		1,
		time.Second,
		time.Minute,
		10*time.Millisecond,
	)
	done := make(chan error, 1)
	go func() { done <- worker.Run(context.Background()) }()
	<-tasks.registered
	tasks.mu.Lock()
	record := tasks.workers["stale-worker"]
	record.Status = store.WorkerOffline
	tasks.workers["stale-worker"] = record
	tasks.mu.Unlock()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("worker did not stop after losing ACTIVE status")
	}
	if !strings.Contains(logs.String(), "is no longer ACTIVE; stopping worker process") {
		t.Fatalf("missing terminal lifecycle log: %s", logs.String())
	}
	tasks.mu.Lock()
	status := tasks.workers["stale-worker"].Status
	tasks.mu.Unlock()
	if status != store.WorkerOffline {
		t.Fatalf("worker status = %s, want OFFLINE", status)
	}
	select {
	case tasksQueue.ids <- "queued-after-loss":
	default:
		t.Fatal("test queue unexpectedly full")
	}
	time.Sleep(30 * time.Millisecond)
	tasks.mu.Lock()
	claims := tasks.claims["queued-after-loss"]
	tasks.mu.Unlock()
	if claims != 0 {
		t.Fatalf("stale worker claimed %d tasks after lifecycle loss", claims)
	}
	select {
	case <-tasks.heartbeatAttempts:
	default:
	}
	select {
	case <-tasks.heartbeatAttempts:
		t.Fatal("heartbeat loop continued after lifecycle loss")
	case <-time.After(30 * time.Millisecond):
	}
}

func TestAtomicClaimAllowsOnlyOneClaim(t *testing.T) {
	tasks := newMemoryStore(testTask("task-1"))
	var claimed int
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, ok, err := tasks.Claim(context.Background(), "task-1", "worker")
			if err != nil {
				t.Errorf("Claim() error = %v", err)
			}
			if ok {
				tasks.mu.Lock()
				claimed++
				tasks.mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if claimed != 1 {
		t.Fatalf("successful claims = %d, want 1", claimed)
	}
	attempts, _ := tasks.ListTaskAttempts(context.Background(), "task-1")
	if len(attempts) != 1 || attempts[0].AttemptNumber != 1 || attempts[0].Status != task.AttemptRunning {
		t.Fatalf("attempts after competing claims = %#v", attempts)
	}
}

func TestTwoWorkersDoNotExecuteSameTask(t *testing.T) {
	tasks := newMemoryStore(testTask("task-1"))
	tasksQueue := &channelQueue{ids: make(chan string)}
	first := newTestWorker(tasks, tasksQueue, "one", 1)
	second := newTestWorker(tasks, tasksQueue, "two", 1)
	var executions int
	var mu sync.Mutex
	execute := func(context.Context, time.Duration) error {
		mu.Lock()
		executions++
		mu.Unlock()
		return nil
	}
	first.sleep = execute
	second.sleep = execute

	var wg sync.WaitGroup
	for _, worker := range []*Worker{first, second} {
		wg.Add(1)
		go func(worker *Worker) {
			defer wg.Done()
			if err := worker.Execute(context.Background(), "task-1"); err != nil {
				t.Errorf("Execute() error = %v", err)
			}
		}(worker)
	}
	wg.Wait()
	if executions != 1 {
		t.Fatalf("task executions = %d, want 1", executions)
	}
	if tasks.claims["task-1"] != 1 {
		t.Fatalf("task claims = %d, want 1", tasks.claims["task-1"])
	}
	completedTask, _ := tasks.Get(context.Background(), "task-1")
	attempts, _ := tasks.ListTaskAttempts(context.Background(), "task-1")
	if completedTask.WorkerID != nil || len(attempts) != 1 || attempts[0].WorkerID == nil {
		t.Fatalf("completion ownership = task %#v, attempts %#v", completedTask, attempts)
	}
}

func TestFailureTransitionsToRetryingWhenRetriesRemain(t *testing.T) {
	value := testTask("retry-task")
	value.Type = "always_fail"
	value.Payload = json.RawMessage(`{"duration_seconds":0}`)
	value.MaxRetries = 1
	tasks := newMemoryStore(value)
	worker := newTestWorker(tasks, &channelQueue{ids: make(chan string)}, "retry-worker", 1)
	worker.sleep = func(context.Context, time.Duration) error { return nil }

	if err := worker.Execute(context.Background(), value.ID); err != nil {
		t.Fatal(err)
	}
	got, err := tasks.Get(context.Background(), value.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != task.StatusRetrying || got.AttemptCount != 1 || got.NextAttemptAt == nil || got.WorkerID != nil {
		t.Fatalf("unexpected retry state: %#v", got)
	}
	attempts, _ := tasks.ListTaskAttempts(context.Background(), value.ID)
	if len(attempts) != 1 || attempts[0].Status != task.AttemptFailed ||
		attempts[0].CompletedAt == nil || attempts[0].ErrorMessage == nil || attempts[0].WorkerID == nil {
		t.Fatalf("failed attempt was not closed: %#v", attempts)
	}
}

func TestFailureTransitionsToFailedWhenRetriesExhausted(t *testing.T) {
	value := testTask("failed-task")
	value.Type = "always_fail"
	value.Payload = json.RawMessage(`{"duration_seconds":0}`)
	value.MaxRetries = 0
	tasks := newMemoryStore(value)
	worker := newTestWorker(tasks, &channelQueue{ids: make(chan string)}, "failure-worker", 1)
	worker.sleep = func(context.Context, time.Duration) error { return nil }

	if err := worker.Execute(context.Background(), value.ID); err != nil {
		t.Fatal(err)
	}
	got, err := tasks.Get(context.Background(), value.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != task.StatusFailed || got.AttemptCount != 1 || got.NextAttemptAt != nil || got.WorkerID != nil {
		t.Fatalf("unexpected terminal state: %#v", got)
	}
}

func TestStaleWorkerCannotCompleteRecoveredTask(t *testing.T) {
	workerID := "offline-worker"
	value := testTask("abandoned-task")
	value.Status = task.StatusRunning
	value.AttemptCount = 1
	value.MaxRetries = 1
	value.WorkerID = &workerID
	tasks := newMemoryStore(value)
	tasks.workers[workerID] = store.WorkerRecord{ID: workerID, Status: store.WorkerOffline}

	recovered, err := tasks.RecoverAbandonedTasks(context.Background(), time.Second, time.Minute, 10)
	if err != nil || len(recovered) != 1 {
		t.Fatalf("RecoverAbandonedTasks() = %v, %v", recovered, err)
	}
	if err := tasks.Complete(
		context.Background(),
		value.ID,
		workerID,
		task.StatusSucceeded,
		nil,
	); !errors.Is(err, store.ErrStaleCompletion) {
		t.Fatalf("stale completion error = %v", err)
	}
	got, _ := tasks.Get(context.Background(), value.ID)
	if got.Status != task.StatusRetrying || got.WorkerID != nil || got.AttemptCount != 1 {
		t.Fatalf("recovered task changed after stale completion: %#v", got)
	}
}

func TestHealthyWorkerCanClaimRecoveredTask(t *testing.T) {
	oldWorkerID := "offline-worker"
	value := testTask("recoverable-task")
	value.Status = task.StatusRunning
	value.AttemptCount = 1
	value.MaxRetries = 1
	value.WorkerID = &oldWorkerID
	tasks := newMemoryStore(value)
	tasks.workers[oldWorkerID] = store.WorkerRecord{ID: oldWorkerID, Status: store.WorkerOffline}
	if _, err := tasks.RecoverAbandonedTasks(context.Background(), time.Second, time.Minute, 10); err != nil {
		t.Fatal(err)
	}
	tasks.mu.Lock()
	pending := tasks.tasks[value.ID]
	pending.Status = task.StatusPending
	pending.NextAttemptAt = nil
	tasks.tasks[value.ID] = pending
	tasks.mu.Unlock()

	claimed, ok, err := tasks.Claim(context.Background(), value.ID, "healthy-worker")
	if err != nil || !ok {
		t.Fatalf("Claim() = %#v, %v, %v", claimed, ok, err)
	}
	if claimed.AttemptCount != 2 || claimed.WorkerID == nil || *claimed.WorkerID != "healthy-worker" {
		t.Fatalf("unexpected new claim: %#v", claimed)
	}
}

func TestOfflineWorkerCannotClaimNewTask(t *testing.T) {
	tasks := newMemoryStore(testTask("pending-task"))
	tasks.workers["offline-worker"] = store.WorkerRecord{
		ID: "offline-worker", Status: store.WorkerOffline,
	}
	_, claimed, err := tasks.Claim(context.Background(), "pending-task", "offline-worker")
	if err != nil {
		t.Fatal(err)
	}
	if claimed {
		t.Fatal("OFFLINE worker claimed a task")
	}
}

func TestWorkerConcurrencyLimit(t *testing.T) {
	const taskCount = 6
	values := make([]task.Task, 0, taskCount)
	tasksQueue := &channelQueue{ids: make(chan string, taskCount)}
	for i := range taskCount {
		id := string(rune('a' + i))
		values = append(values, testTask(id))
		tasksQueue.ids <- id
	}
	tasks := newMemoryStore(values...)
	worker := newTestWorker(tasks, tasksQueue, "limited", 2)
	started := make(chan struct{}, taskCount)
	release := make(chan struct{})
	var mu sync.Mutex
	active, maximum := 0, 0
	worker.sleep = func(ctx context.Context, _ time.Duration) error {
		mu.Lock()
		active++
		if active > maximum {
			maximum = active
		}
		mu.Unlock()
		started <- struct{}{}
		select {
		case <-release:
		case <-ctx.Done():
			return ctx.Err()
		}
		mu.Lock()
		active--
		mu.Unlock()
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- worker.Run(ctx) }()
	for range 2 {
		select {
		case <-started:
		case <-time.After(time.Second):
			t.Fatal("two tasks did not start")
		}
	}
	select {
	case <-started:
		t.Fatal("a third task started while both concurrency slots were occupied")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	for range taskCount {
		select {
		case <-tasks.completed:
		case <-time.After(time.Second):
			t.Fatal("tasks did not complete")
		}
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if maximum != 2 {
		t.Fatalf("maximum concurrency = %d, want 2", maximum)
	}
}

func TestTimeoutUsesRetrySemanticsWithoutIncrementingAttempt(t *testing.T) {
	for _, test := range []struct {
		name       string
		maxRetries int
		wantStatus task.Status
	}{
		{"retry remains", 1, task.StatusRetrying},
		{"retries exhausted", 0, task.StatusFailed},
	} {
		t.Run(test.name, func(t *testing.T) {
			value := testTask("timeout-task")
			value.MaxRetries = test.maxRetries
			value.TimeoutSeconds = 1
			tasks := newMemoryStore(value)
			worker := newTestWorker(tasks, &channelQueue{ids: make(chan string)}, "timeout-worker", 1)
			worker.sleep = func(ctx context.Context, _ time.Duration) error {
				<-ctx.Done()
				return ctx.Err()
			}

			if err := worker.Execute(context.Background(), value.ID); err != nil {
				t.Fatal(err)
			}
			got, err := tasks.Get(context.Background(), value.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != test.wantStatus || got.AttemptCount != 1 || got.WorkerID != nil {
				t.Fatalf("timeout state = %#v, want status %s and attempt 1", got, test.wantStatus)
			}
			if got.ErrorMessage == nil || !strings.Contains(*got.ErrorMessage, "timed out after 1s") {
				t.Fatalf("timeout error was not stored: %#v", got.ErrorMessage)
			}
			if test.wantStatus == task.StatusRetrying && got.NextAttemptAt == nil {
				t.Fatal("retrying timeout has no next_attempt_at")
			}
			attempts, _ := tasks.ListTaskAttempts(context.Background(), value.ID)
			if len(attempts) != 1 || attempts[0].Status != task.AttemptTimedOut || attempts[0].WorkerID == nil {
				t.Fatalf("timeout attempt lost historical ownership: %#v", attempts)
			}
		})
	}
}

func TestWorkerRemainsHealthyAndConsumesAfterTimeout(t *testing.T) {
	timedOut := testTask("times-out")
	timedOut.TimeoutSeconds = 1
	normal := testTask("normal")
	tasks := newMemoryStore(timedOut, normal)
	tasksQueue := &channelQueue{ids: make(chan string, 2)}
	tasksQueue.ids <- timedOut.ID
	tasksQueue.ids <- normal.ID
	worker := New(
		tasks,
		tasksQueue,
		log.New(io.Discard, "", 0),
		"healthy-worker",
		"worker-healthy",
		"test-host",
		1,
		time.Second,
		time.Minute,
		10*time.Millisecond,
	)
	var calls int
	var callsMu sync.Mutex
	worker.sleep = func(ctx context.Context, _ time.Duration) error {
		callsMu.Lock()
		calls++
		call := calls
		callsMu.Unlock()
		if call == 1 {
			<-ctx.Done()
			return ctx.Err()
		}
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- worker.Run(ctx) }()
	<-tasks.registered

	select {
	case id := <-tasks.completed:
		if id != normal.ID {
			t.Fatalf("completed task = %q, want %q", id, normal.ID)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not consume a normal task after timeout")
	}
	select {
	case <-tasks.heartbeats:
	case <-time.After(time.Second):
		t.Fatal("heartbeat did not continue after task timeout")
	}
	tasks.mu.Lock()
	workerStatus := tasks.workers["healthy-worker"].Status
	timeoutState := tasks.tasks[timedOut.ID]
	tasks.mu.Unlock()
	if workerStatus != store.WorkerActive {
		t.Fatalf("worker status = %s, want ACTIVE", workerStatus)
	}
	if timeoutState.Status != task.StatusFailed {
		t.Fatalf("timed-out task status = %s, want FAILED", timeoutState.Status)
	}
	attempts, _ := tasks.ListTaskAttempts(context.Background(), timedOut.ID)
	if len(attempts) != 1 || attempts[0].Status != task.AttemptTimedOut || attempts[0].DurationMS == nil {
		t.Fatalf("timeout attempt = %#v", attempts)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestRecoveryClosesClaimedAttemptAsAbandoned(t *testing.T) {
	value := testTask("abandoned-history")
	value.MaxRetries = 1
	tasks := newMemoryStore(value)
	workerID := "offline-owner"
	tasks.workers[workerID] = store.WorkerRecord{ID: workerID, Hostname: "worker-old", Status: store.WorkerActive}
	claimed, ok, err := tasks.Claim(context.Background(), value.ID, workerID)
	if err != nil || !ok || claimed.AttemptCount != 1 {
		t.Fatalf("Claim() = %#v, %v, %v", claimed, ok, err)
	}
	tasks.mu.Lock()
	worker := tasks.workers[workerID]
	worker.Status = store.WorkerOffline
	tasks.workers[workerID] = worker
	tasks.mu.Unlock()
	recovered, err := tasks.RecoverAbandonedTasks(context.Background(), time.Second, time.Minute, 1)
	if err != nil || len(recovered) != 1 {
		t.Fatalf("RecoverAbandonedTasks() = %#v, %v", recovered, err)
	}
	attempts, _ := tasks.ListTaskAttempts(context.Background(), value.ID)
	if len(attempts) != 1 || attempts[0].Status != task.AttemptAbandoned ||
		attempts[0].CompletedAt == nil || attempts[0].ErrorMessage == nil {
		t.Fatalf("abandoned attempt = %#v", attempts)
	}
	recoveredTask, _ := tasks.Get(context.Background(), value.ID)
	if recoveredTask.WorkerID != nil || attempts[0].WorkerID == nil || *attempts[0].WorkerID != workerID {
		t.Fatalf("recovery ownership cleanup = task %#v, attempts %#v", recoveredTask, attempts)
	}
}

func TestAbandonedFinalFailureClearsTaskOwnership(t *testing.T) {
	value := testTask("abandoned-final")
	value.MaxRetries = 0
	tasks := newMemoryStore(value)
	workerID := "offline-final-owner"
	tasks.workers[workerID] = store.WorkerRecord{ID: workerID, Status: store.WorkerActive}
	if _, claimed, err := tasks.Claim(context.Background(), value.ID, workerID); err != nil || !claimed {
		t.Fatalf("Claim() = %v, %v", claimed, err)
	}
	tasks.mu.Lock()
	worker := tasks.workers[workerID]
	worker.Status = store.WorkerOffline
	tasks.workers[workerID] = worker
	tasks.mu.Unlock()
	if recovered, err := tasks.RecoverAbandonedTasks(context.Background(), time.Second, time.Minute, 1); err != nil || len(recovered) != 1 {
		t.Fatalf("RecoverAbandonedTasks() = %#v, %v", recovered, err)
	}
	got, _ := tasks.Get(context.Background(), value.ID)
	attempts, _ := tasks.ListTaskAttempts(context.Background(), value.ID)
	if got.Status != task.StatusFailed || got.WorkerID != nil || len(attempts) != 1 || attempts[0].WorkerID == nil {
		t.Fatalf("final recovery ownership = task %#v, attempts %#v", got, attempts)
	}
}

func TestLateExecutionResultCannotOverwriteTimeout(t *testing.T) {
	value := testTask("late-result")
	value.TimeoutSeconds = 1
	tasks := newMemoryStore(value)
	worker := newTestWorker(tasks, &channelQueue{ids: make(chan string)}, "late-worker", 1)
	returnLate := make(chan struct{})
	worker.sleep = func(context.Context, time.Duration) error {
		<-returnLate
		return nil
	}
	done := make(chan error, 1)
	go func() { done <- worker.Execute(context.Background(), value.ID) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("worker kept waiting for non-cooperative execution after timeout")
	}
	close(returnLate)
	time.Sleep(20 * time.Millisecond)
	got, _ := tasks.Get(context.Background(), value.ID)
	if got.Status != task.StatusFailed || got.AttemptCount != 1 {
		t.Fatalf("late success overwrote timeout state: %#v", got)
	}
}

func TestTimeoutAndRecoveryOnlyOneTransitionWins(t *testing.T) {
	workerID := "race-worker"
	value := testTask("race-task")
	value.Status = task.StatusRunning
	value.AttemptCount = 1
	value.MaxRetries = 1
	value.WorkerID = &workerID
	tasks := newMemoryStore(value)
	tasks.workers[workerID] = store.WorkerRecord{ID: workerID, Status: store.WorkerOffline}

	var recovered []store.RecoveredTask
	var failErr error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		recovered, _ = tasks.RecoverAbandonedTasks(context.Background(), time.Second, time.Minute, 1)
	}()
	go func() {
		defer wg.Done()
		_, failErr = tasks.Fail(context.Background(), value.ID, workerID, "timed out", time.Now().Add(time.Second))
	}()
	wg.Wait()
	if len(recovered) != 1 || !errors.Is(failErr, store.ErrStaleCompletion) {
		t.Fatalf("recovery = %#v, timeout error = %v; want recovery only", recovered, failErr)
	}
	got, _ := tasks.Get(context.Background(), value.ID)
	if got.AttemptCount != 1 || got.Status != task.StatusRetrying {
		t.Fatalf("race changed retry accounting: %#v", got)
	}
}
