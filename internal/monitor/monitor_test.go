package monitor

import (
	"context"
	"io"
	"log"
	"sync"
	"testing"
	"time"

	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/store"
)

type fakeStore struct {
	mu      sync.Mutex
	now     time.Time
	workers map[string]store.WorkerRecord
	calls   chan struct{}
}

func (s *fakeStore) MarkStaleWorkersOffline(_ context.Context, threshold time.Duration) ([]store.WorkerRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := make([]store.WorkerRecord, 0)
	for id, worker := range s.workers {
		if worker.Status == store.WorkerActive && s.now.Sub(worker.LastSeen) > threshold {
			worker.Status = store.WorkerOffline
			s.workers[id] = worker
			changed = append(changed, worker)
		}
	}
	if s.calls != nil {
		s.calls <- struct{}{}
	}
	return changed, nil
}

func TestOfflineDetectionTransitionsOnlyStaleActiveWorkers(t *testing.T) {
	now := time.Now()
	workers := &fakeStore{
		now: now,
		workers: map[string]store.WorkerRecord{
			"stale":   {ID: "stale", Status: store.WorkerActive, LastSeen: now.Add(-20 * time.Second)},
			"recent":  {ID: "recent", Status: store.WorkerActive, LastSeen: now.Add(-time.Second)},
			"stopped": {ID: "stopped", Status: store.WorkerStopped, LastSeen: now.Add(-time.Hour)},
		},
	}
	monitor := New(workers, log.New(io.Discard, "", 0), 15*time.Second, time.Second)
	if err := monitor.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if workers.workers["stale"].Status != store.WorkerOffline {
		t.Fatal("stale ACTIVE worker was not marked OFFLINE")
	}
	if workers.workers["recent"].Status != store.WorkerActive {
		t.Fatal("recent ACTIVE worker changed status")
	}
	if workers.workers["stopped"].Status != store.WorkerStopped {
		t.Fatal("STOPPED worker changed status")
	}
}

func TestMultipleMonitorCallsTransitionWorkerOnce(t *testing.T) {
	now := time.Now()
	workers := &fakeStore{
		now: now,
		workers: map[string]store.WorkerRecord{
			"stale": {ID: "stale", Status: store.WorkerActive, LastSeen: now.Add(-time.Minute)},
		},
	}
	first, err := workers.MarkStaleWorkersOffline(context.Background(), 15*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	second, err := workers.MarkStaleWorkersOffline(context.Background(), 15*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 || len(second) != 0 {
		t.Fatalf("transition counts = %d then %d, want 1 then 0", len(first), len(second))
	}
}

func TestMonitorStopsOnContextCancellation(t *testing.T) {
	workers := &fakeStore{
		now:     time.Now(),
		workers: make(map[string]store.WorkerRecord),
		calls:   make(chan struct{}, 10),
	}
	monitor := New(workers, log.New(io.Discard, "", 0), time.Second, 10*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- monitor.Run(ctx) }()
	select {
	case <-workers.calls:
	case <-time.After(time.Second):
		t.Fatal("monitor did not poll")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("monitor did not stop")
	}
}
