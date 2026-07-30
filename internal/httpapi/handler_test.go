package httpapi

import (
	"bytes"
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/store"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/task"
)

type fakeStore struct {
	created task.Task
	tasks   []task.Task
}

func (f *fakeStore) Create(_ context.Context, value task.Task) (task.Task, error) {
	f.created = value
	return value, nil
}
func (f *fakeStore) List(context.Context) ([]task.Task, error) { return f.tasks, nil }
func (f *fakeStore) Get(_ context.Context, id string) (task.Task, error) {
	for _, value := range f.tasks {
		if value.ID == id {
			return value, nil
		}
	}
	return task.Task{}, store.ErrNotFound
}
func (f *fakeStore) Claim(context.Context, string, string) (task.Task, bool, error) {
	return task.Task{}, false, nil
}
func (f *fakeStore) Complete(context.Context, string, string, task.Status, *string) error {
	return nil
}
func (f *fakeStore) Fail(context.Context, string, string, string, time.Time) (task.Status, error) {
	return task.StatusFailed, nil
}
func (f *fakeStore) ReadyRetries(context.Context, int) ([]string, error) { return nil, nil }
func (f *fakeStore) RecoverAbandonedTasks(
	context.Context,
	time.Duration,
	time.Duration,
	int,
) ([]store.RecoveredTask, error) {
	return nil, nil
}
func (f *fakeStore) RegisterWorker(context.Context, string, string) (store.WorkerRecord, error) {
	return store.WorkerRecord{}, nil
}
func (f *fakeStore) UpdateWorkerHeartbeat(context.Context, string) (bool, error) {
	return true, nil
}
func (f *fakeStore) MarkStaleWorkersOffline(context.Context, time.Duration) ([]store.WorkerRecord, error) {
	return nil, nil
}
func (f *fakeStore) StopWorker(context.Context, string) error { return nil }

type fakeQueue struct{ pushed string }

func (f *fakeQueue) Push(_ context.Context, id string) error { f.pushed = id; return nil }
func (f *fakeQueue) Pop(context.Context) (string, error)     { return "", nil }

func TestHealth(t *testing.T) {
	handler := NewHandler(&fakeStore{}, &fakeQueue{}, log.New(io.Discard, "", 0))
	request := httptest.NewRequest(http.MethodGet, "/health", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
}

func TestCreateTask(t *testing.T) {
	tasks := &fakeStore{}
	tasksQueue := &fakeQueue{}
	handler := NewHandler(tasks, tasksQueue, log.New(io.Discard, "", 0))
	body := bytes.NewBufferString(`{"type":"sleep","payload":{"duration_seconds":1}}`)
	request := httptest.NewRequest(http.MethodPost, "/api/tasks", body)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusCreated, response.Body.String())
	}
	if tasks.created.Status != task.StatusPending || tasksQueue.pushed != tasks.created.ID {
		t.Fatalf("created task was not stored and queued: %#v, queued=%q", tasks.created, tasksQueue.pushed)
	}
}

func TestCreateTaskRejectsInvalidPayload(t *testing.T) {
	handler := NewHandler(&fakeStore{}, &fakeQueue{}, log.New(io.Discard, "", 0))
	body := bytes.NewBufferString(`{"type":"sleep","payload":{"duration_seconds":60}}`)
	request := httptest.NewRequest(http.MethodPost, "/api/tasks", body)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

func TestCreateTaskAcceptsMaxRetries(t *testing.T) {
	tasks := &fakeStore{}
	handler := NewHandler(tasks, &fakeQueue{}, log.New(io.Discard, "", 0))
	body := bytes.NewBufferString(`{"type":"sleep","payload":{"duration_seconds":1},"max_retries":3}`)
	request := httptest.NewRequest(http.MethodPost, "/api/tasks", body)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", response.Code, http.StatusCreated, response.Body.String())
	}
	if tasks.created.MaxRetries != 3 {
		t.Fatalf("max_retries = %d, want 3", tasks.created.MaxRetries)
	}
}
