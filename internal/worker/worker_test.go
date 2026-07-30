package worker

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"sync"
	"testing"
	"time"

	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/store"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/task"
)

type memoryStore struct {
	mu             sync.Mutex
	tasks          map[string]task.Task
	claims         map[string]int
	registered     chan store.WorkerRecord
	stopped        chan string
	completed      chan string
	registeredData store.WorkerRecord
	workers        map[string]store.WorkerRecord
	heartbeats     chan string
}

func newMemoryStore(tasks ...task.Task) *memoryStore {
	values := make(map[string]task.Task, len(tasks))
	for _, value := range tasks {
		values[value.ID] = value
	}
	return &memoryStore{
		tasks:      values,
		claims:     make(map[string]int),
		registered: make(chan store.WorkerRecord, 1),
		stopped:    make(chan string, 1),
		completed:  make(chan string, len(tasks)),
		workers:    make(map[string]store.WorkerRecord),
		heartbeats: make(chan string, 100),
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
	value.Status = task.StatusRunning
	value.AttemptCount++
	value.WorkerID = &workerID
	s.tasks[id] = value
	s.claims[id]++
	return value, true, nil
}

func (s *memoryStore) Fail(_ context.Context, id, message string, nextAttemptAt time.Time) (task.Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, ok := s.tasks[id]
	if !ok || value.Status != task.StatusRunning {
		return "", store.ErrNotFound
	}
	value.ErrorMessage = &message
	if value.AttemptCount <= value.MaxRetries {
		value.Status = task.StatusRetrying
		value.NextAttemptAt = &nextAttemptAt
	} else {
		value.Status = task.StatusFailed
		value.NextAttemptAt = nil
	}
	s.tasks[id] = value
	return value.Status, nil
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
			s.tasks[id] = value
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (s *memoryStore) Complete(_ context.Context, id string, status task.Status, _ *string) error {
	s.mu.Lock()
	value, ok := s.tasks[id]
	if !ok || value.Status != task.StatusRunning {
		s.mu.Unlock()
		return store.ErrNotFound
	}
	value.Status = status
	s.tasks[id] = value
	s.mu.Unlock()
	s.completed <- id
	return nil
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
		ID:      id,
		Type:    "sleep",
		Payload: json.RawMessage(`{"duration_seconds":1}`),
		Status:  task.StatusPending,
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
	if got.Status != task.StatusRetrying || got.AttemptCount != 1 || got.NextAttemptAt == nil {
		t.Fatalf("unexpected retry state: %#v", got)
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
	if got.Status != task.StatusFailed || got.AttemptCount != 1 || got.NextAttemptAt != nil {
		t.Fatalf("unexpected terminal state: %#v", got)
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
