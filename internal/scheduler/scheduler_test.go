package scheduler

import (
	"context"
	"io"
	"log"
	"sync"
	"testing"
	"time"
)

type retryRecord struct {
	status        string
	nextAttemptAt time.Time
}

type fakeStore struct {
	mu      sync.Mutex
	now     time.Time
	records map[string]retryRecord
}

func (s *fakeStore) ReadyRetries(_ context.Context, limit int) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := make([]string, 0)
	for id, record := range s.records {
		if len(ids) == limit {
			break
		}
		if record.status == "RETRYING" && !record.nextAttemptAt.After(s.now) {
			record.status = "PENDING"
			s.records[id] = record
			ids = append(ids, id)
		}
	}
	return ids, nil
}

type fakeQueue struct {
	mu     sync.Mutex
	pushed []string
}

func (q *fakeQueue) Push(_ context.Context, id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.pushed = append(q.pushed, id)
	return nil
}

func (q *fakeQueue) Pop(context.Context) (string, error) { return "", nil }

func TestRunOnceSchedulesOnlyEligibleRetries(t *testing.T) {
	now := time.Now()
	tasks := &fakeStore{
		now: now,
		records: map[string]retryRecord{
			"ready":  {status: "RETRYING", nextAttemptAt: now.Add(-time.Second)},
			"future": {status: "RETRYING", nextAttemptAt: now.Add(time.Second)},
			"other":  {status: "PENDING", nextAttemptAt: now.Add(-time.Second)},
		},
	}
	tasksQueue := &fakeQueue{}
	value := New(tasks, tasksQueue, log.New(io.Discard, "", 0), time.Second)
	if err := value.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(tasksQueue.pushed) != 1 || tasksQueue.pushed[0] != "ready" {
		t.Fatalf("enqueued IDs = %v, want [ready]", tasksQueue.pushed)
	}
}

func TestDuplicateSchedulerAttemptsDoNotEnqueueTwice(t *testing.T) {
	now := time.Now()
	tasks := &fakeStore{
		now: now,
		records: map[string]retryRecord{
			"task": {status: "RETRYING", nextAttemptAt: now},
		},
	}
	tasksQueue := &fakeQueue{}
	first := New(tasks, tasksQueue, log.New(io.Discard, "", 0), time.Second)
	second := New(tasks, tasksQueue, log.New(io.Discard, "", 0), time.Second)
	var wg sync.WaitGroup
	for _, value := range []*Scheduler{first, second} {
		wg.Add(1)
		go func(value *Scheduler) {
			defer wg.Done()
			if err := value.RunOnce(context.Background()); err != nil {
				t.Errorf("RunOnce() error = %v", err)
			}
		}(value)
	}
	wg.Wait()
	if len(tasksQueue.pushed) != 1 {
		t.Fatalf("enqueue count = %d, want 1", len(tasksQueue.pushed))
	}
	if tasks.records["task"].status != "PENDING" {
		t.Fatalf("status = %q, want PENDING", tasks.records["task"].status)
	}
}
