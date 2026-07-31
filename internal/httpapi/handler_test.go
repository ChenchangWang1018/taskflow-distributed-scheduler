package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/store"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/task"
)

type fakeStore struct {
	created  task.Task
	tasks    []task.Task
	workers  []store.WorkerRecord
	stats    store.SystemStats
	err      error
	attempts map[string][]task.Attempt
}

func (f *fakeStore) Create(_ context.Context, value task.Task) (task.Task, error) {
	f.created = value
	return value, nil
}
func (f *fakeStore) List(context.Context) ([]task.Task, error) { return f.tasks, nil }
func (f *fakeStore) ListTasks(_ context.Context, options store.ListOptions) ([]task.Task, int, error) {
	if f.err != nil {
		return nil, 0, f.err
	}
	items := make([]task.Task, 0)
	for _, value := range f.tasks {
		if options.Status != "" && string(value.Status) != options.Status {
			continue
		}
		if options.Type != "" && value.Type != options.Type {
			continue
		}
		if options.WorkerID != "" && (value.WorkerID == nil || *value.WorkerID != options.WorkerID) {
			continue
		}
		items = append(items, value)
	}
	total := len(items)
	if options.Offset >= len(items) {
		return []task.Task{}, total, nil
	}
	items = items[options.Offset:]
	if len(items) > options.Limit {
		items = items[:options.Limit]
	}
	return items, total, nil
}
func (f *fakeStore) ListWorkers(_ context.Context, options store.ListOptions) ([]store.WorkerRecord, int, error) {
	if f.err != nil {
		return nil, 0, f.err
	}
	items := make([]store.WorkerRecord, 0)
	for _, value := range f.workers {
		if options.Status == "" || string(value.Status) == options.Status {
			items = append(items, value)
		}
	}
	total := len(items)
	if options.Offset >= len(items) {
		return []store.WorkerRecord{}, total, nil
	}
	items = items[options.Offset:]
	if len(items) > options.Limit {
		items = items[:options.Limit]
	}
	return items, total, nil
}
func (f *fakeStore) GetWorker(_ context.Context, id string) (store.WorkerRecord, error) {
	if f.err != nil {
		return store.WorkerRecord{}, f.err
	}
	for _, value := range f.workers {
		if value.ID == id {
			return value, nil
		}
	}
	return store.WorkerRecord{}, store.ErrNotFound
}
func (f *fakeStore) Stats(context.Context) (store.SystemStats, error) {
	return f.stats, f.err
}
func (f *fakeStore) ListTaskAttempts(_ context.Context, taskID string) ([]task.Attempt, error) {
	if f.err != nil {
		return nil, f.err
	}
	return append([]task.Attempt(nil), f.attempts[taskID]...), nil
}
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
func (f *fakeStore) FailAttempt(
	context.Context, string, string, string, time.Time, task.AttemptStatus,
) (task.Status, error) {
	return task.StatusFailed, nil
}
func (f *fakeStore) RequestTaskCancellation(_ context.Context, id string) (task.Task, store.CancellationResult, error) {
	if f.err != nil {
		return task.Task{}, "", f.err
	}
	for index := range f.tasks {
		value := &f.tasks[index]
		if value.ID != id {
			continue
		}
		now := time.Now()
		switch value.Status {
		case task.StatusPending, task.StatusRetrying:
			value.Status = task.StatusCancelled
			value.CancellationRequestedAt = &now
			value.NextAttemptAt = nil
			return *value, store.CancellationImmediate, nil
		case task.StatusRunning:
			pending := value.CancellationRequestedAt != nil
			value.CancellationRequestedAt = &now
			if pending {
				return *value, store.CancellationPending, nil
			}
			return *value, store.CancellationRequested, nil
		default:
			return *value, store.CancellationTerminal, nil
		}
	}
	return task.Task{}, "", store.ErrNotFound
}
func (f *fakeStore) IsTaskCancellationRequested(context.Context, string, string, int) (bool, error) {
	return false, nil
}
func (f *fakeStore) CompleteTaskCancellation(context.Context, string, string, int, string) error {
	return nil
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

func TestCreateTaskTimeoutValidationAndDefault(t *testing.T) {
	tests := []struct {
		name       string
		timeout    string
		wantStatus int
		wantValue  int
	}{
		{"omitted uses configured default", "", http.StatusCreated, 42},
		{"minimum", `,"timeout_seconds":1`, http.StatusCreated, 1},
		{"maximum", `,"timeout_seconds":3600`, http.StatusCreated, 3600},
		{"zero rejected", `,"timeout_seconds":0`, http.StatusBadRequest, 0},
		{"negative rejected", `,"timeout_seconds":-1`, http.StatusBadRequest, 0},
		{"too large rejected", `,"timeout_seconds":3601`, http.StatusBadRequest, 0},
		{"fractional rejected", `,"timeout_seconds":1.5`, http.StatusBadRequest, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tasks := &fakeStore{}
			handler := NewHandler(tasks, &fakeQueue{}, log.New(io.Discard, "", 0), 42)
			body := bytes.NewBufferString(
				`{"type":"sleep","payload":{"duration_seconds":1}` + test.timeout + `}`,
			)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/tasks", body))
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.wantStatus, response.Body.String())
			}
			if test.wantStatus == http.StatusCreated {
				if tasks.created.TimeoutSeconds != test.wantValue {
					t.Fatalf("stored timeout = %d, want %d", tasks.created.TimeoutSeconds, test.wantValue)
				}
				var responseTask task.Task
				if err := json.Unmarshal(response.Body.Bytes(), &responseTask); err != nil {
					t.Fatal(err)
				}
				if responseTask.TimeoutSeconds != test.wantValue {
					t.Fatalf("response timeout = %d, want %d", responseTask.TimeoutSeconds, test.wantValue)
				}
			}
		})
	}
}

func TestTaskListQueryValidation(t *testing.T) {
	validSorts := []string{"created_at", "updated_at", "started_at", "completed_at", "status", "type"}
	tests := []struct {
		query string
		code  int
	}{
		{"", http.StatusOK},
		{"?limit=1&offset=0", http.StatusOK},
		{"?limit=100&offset=2", http.StatusOK},
		{"?limit=0", http.StatusBadRequest},
		{"?limit=101", http.StatusBadRequest},
		{"?limit=nope", http.StatusBadRequest},
		{"?offset=-1", http.StatusBadRequest},
		{"?offset=nope", http.StatusBadRequest},
		{"?status=failed", http.StatusOK},
		{"?status=INVALID", http.StatusBadRequest},
		{"?type=sleep", http.StatusOK},
		{"?type=", http.StatusBadRequest},
		{"?order=ASC", http.StatusOK},
		{"?order=desc", http.StatusOK},
		{"?order=sideways", http.StatusBadRequest},
		{"?sort=invalid", http.StatusBadRequest},
	}
	for _, sort := range validSorts {
		tests = append(tests, struct {
			query string
			code  int
		}{"?sort=" + sort, http.StatusOK})
	}
	for _, test := range tests {
		t.Run(test.query, func(t *testing.T) {
			handler := NewHandler(&fakeStore{}, &fakeQueue{}, log.New(io.Discard, "", 0))
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/tasks"+test.query, nil))
			if response.Code != test.code {
				t.Fatalf("status = %d, want %d; body=%s", response.Code, test.code, response.Body.String())
			}
			if response.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("content type = %q", response.Header().Get("Content-Type"))
			}
		})
	}
}

func TestTaskListResponsePaginationAndFilteredTotal(t *testing.T) {
	tasks := &fakeStore{tasks: []task.Task{
		{ID: "one", Type: "sleep", Status: task.StatusFailed},
		{ID: "two", Type: "sleep", Status: task.StatusSucceeded},
		{ID: "three", Type: "flaky", Status: task.StatusFailed},
	}}
	handler := NewHandler(tasks, &fakeQueue{}, log.New(io.Discard, "", 0))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(
		http.MethodGet, "/api/tasks?status=failed&type=sleep&limit=1&offset=0", nil,
	))
	var body listResponse[task.Task]
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || len(body.Items) != 1 ||
		body.Pagination.Total != 1 || body.Pagination.Limit != 1 {
		t.Fatalf("unexpected list response: %#v", body)
	}
}

func TestTaskListEmptyResult(t *testing.T) {
	handler := NewHandler(&fakeStore{}, &fakeQueue{}, log.New(io.Discard, "", 0))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/tasks", nil))
	var body listResponse[task.Task]
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || body.Items == nil || len(body.Items) != 0 || body.Pagination.Total != 0 {
		t.Fatalf("unexpected empty response: %#v", body)
	}
}

func TestTaskListFiltersByWorkerID(t *testing.T) {
	workerID := "00000000-0000-4000-8000-000000000020"
	otherWorkerID := "00000000-0000-4000-8000-000000000021"
	handler := NewHandler(&fakeStore{tasks: []task.Task{
		{ID: "one", Type: "sleep", Status: task.StatusRunning, WorkerID: &workerID},
		{ID: "two", Type: "sleep", Status: task.StatusRunning, WorkerID: &otherWorkerID},
	}}, &fakeQueue{}, log.New(io.Discard, "", 0))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet,
		"/api/tasks?status=RUNNING&worker_id="+workerID, nil))
	var body listResponse[task.Task]
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || len(body.Items) != 1 || body.Items[0].ID != "one" ||
		body.Filters.WorkerID == nil || *body.Filters.WorkerID != workerID {
		t.Fatalf("unexpected worker task filter response: %#v", body)
	}

	invalid := httptest.NewRecorder()
	handler.ServeHTTP(invalid, httptest.NewRequest(http.MethodGet, "/api/tasks?worker_id=bad", nil))
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid worker ID status = %d", invalid.Code)
	}
}

func TestExistingTaskDetailStillWorks(t *testing.T) {
	id := "00000000-0000-4000-8000-000000000001"
	handler := NewHandler(&fakeStore{tasks: []task.Task{{ID: id, Type: "sleep"}}},
		&fakeQueue{}, log.New(io.Discard, "", 0))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/tasks/"+id, nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", response.Code, response.Body.String())
	}
}

func TestWorkerEndpoints(t *testing.T) {
	id := "00000000-0000-4000-8000-000000000002"
	workers := []store.WorkerRecord{{
		ID: id, Hostname: "worker-1", Status: store.WorkerActive, RunningTaskCount: 2,
	}}
	handler := NewHandler(&fakeStore{workers: workers}, &fakeQueue{}, log.New(io.Discard, "", 0))
	for _, path := range []string{
		"/api/workers",
		"/api/workers?status=active&limit=1&offset=0&sort=last_seen&order=asc",
		"/api/workers/" + id,
	} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusOK {
			t.Fatalf("%s status = %d; body=%s", path, response.Code, response.Body.String())
		}
		if path == "/api/workers/"+id {
			var value store.WorkerRecord
			if err := json.Unmarshal(response.Body.Bytes(), &value); err != nil {
				t.Fatal(err)
			}
			if value.RunningTaskCount != 2 {
				t.Fatalf("running_task_count = %d", value.RunningTaskCount)
			}
		}
	}
}

func TestWorkerEndpointErrors(t *testing.T) {
	handler := NewHandler(&fakeStore{}, &fakeQueue{}, log.New(io.Discard, "", 0))
	tests := []struct {
		path string
		code int
	}{
		{"/api/workers?status=unknown", http.StatusBadRequest},
		{"/api/workers?limit=0", http.StatusBadRequest},
		{"/api/workers/not-a-uuid", http.StatusBadRequest},
		{"/api/workers/00000000-0000-4000-8000-000000000099", http.StatusNotFound},
	}
	for _, test := range tests {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
		if response.Code != test.code {
			t.Fatalf("%s status = %d, want %d", test.path, response.Code, test.code)
		}
		var body map[string]map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body["error"]["code"] == "" || body["error"]["message"] == "" {
			t.Fatalf("missing error contract: %s", response.Body.String())
		}
	}
}

func TestStatsEndpointIncludesZeroCountsAndRFC3339Time(t *testing.T) {
	now := time.Now().UTC()
	stats := store.SystemStats{
		Tasks:       store.TaskStats{Total: 9, Succeeded: 6, Failed: 3},
		Workers:     store.WorkerStats{Total: 2, Active: 1, Offline: 1},
		Recent:      store.RecentStats{SucceededLast24Hours: 4, FailedLast24Hours: 2},
		GeneratedAt: now,
	}
	handler := NewHandler(&fakeStore{stats: stats}, &fakeQueue{}, log.New(io.Discard, "", 0))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/stats", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d", response.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	tasks := body["tasks"].(map[string]any)
	for _, key := range []string{"total", "pending", "running", "retrying", "succeeded", "failed", "cancelled"} {
		if _, ok := tasks[key]; !ok {
			t.Fatalf("missing task statistic %q", key)
		}
	}
	if tasks["total"] != float64(9) || tasks["succeeded"] != float64(6) {
		t.Fatalf("incorrect task counts: %#v", tasks)
	}
	recent := body["recent"].(map[string]any)
	if recent["succeeded_last_24h"] != float64(4) || recent["failed_last_24h"] != float64(2) {
		t.Fatalf("incorrect recent counts: %#v", recent)
	}
	if _, err := time.Parse(time.RFC3339Nano, body["generated_at"].(string)); err != nil {
		t.Fatalf("generated_at: %v", err)
	}
}

func TestInternalAPIErrorDoesNotLeakDatabaseError(t *testing.T) {
	handler := NewHandler(&fakeStore{err: errors.New("secret SQL detail")},
		&fakeQueue{}, log.New(io.Discard, "", 0))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/stats", nil))
	if response.Code != http.StatusInternalServerError ||
		strings.Contains(response.Body.String(), "secret SQL detail") {
		t.Fatalf("unexpected response: %d %s", response.Code, response.Body.String())
	}
}

func TestCORS(t *testing.T) {
	handler := NewHandlerWithConfig(&fakeStore{}, &fakeQueue{}, log.New(io.Discard, "", 0),
		60, []string{"http://localhost:3000"})
	allowed := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/stats", nil)
	request.Header.Set("Origin", "http://localhost:3000")
	handler.ServeHTTP(allowed, request)
	if allowed.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3000" {
		t.Fatal("configured origin was not allowed")
	}
	blocked := httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodGet, "/api/stats", nil)
	request.Header.Set("Origin", "http://evil.example")
	handler.ServeHTTP(blocked, request)
	if blocked.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("unconfigured origin was allowed")
	}
	preflight := httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodOptions, "/api/tasks", nil)
	request.Header.Set("Origin", "http://localhost:3000")
	request.Header.Set("Access-Control-Request-Method", "GET")
	handler.ServeHTTP(preflight, request)
	if preflight.Code != http.StatusNoContent ||
		preflight.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Fatalf("unsafe or failed preflight: %#v", preflight.Result().Header)
	}
}

func TestTaskAttemptsEndpoint(t *testing.T) {
	id := "00000000-0000-4000-8000-000000000010"
	workerID := "00000000-0000-4000-8000-000000000020"
	hostname := "worker-one"
	errorMessage := "simulated failure"
	now := time.Now().UTC()
	completed := now.Add(time.Second)
	duration := int64(1000)
	attempts := []task.Attempt{
		{ID: "attempt-1", TaskID: id, AttemptNumber: 1, WorkerID: &workerID,
			WorkerHostname: &hostname, Status: task.AttemptFailed, StartedAt: now,
			CompletedAt: &completed, DurationMS: &duration, ErrorMessage: &errorMessage},
		{ID: "attempt-2", TaskID: id, AttemptNumber: 2, WorkerID: &workerID,
			WorkerHostname: &hostname, Status: task.AttemptSucceeded, StartedAt: completed,
			CompletedAt: &completed, DurationMS: &duration},
	}
	tasks := &fakeStore{
		tasks:    []task.Task{{ID: id, Status: task.StatusSucceeded, AttemptCount: 2}},
		attempts: map[string][]task.Attempt{id: attempts},
	}
	handler := NewHandler(tasks, &fakeQueue{}, log.New(io.Discard, "", 0))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/tasks/"+id+"/attempts", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d; body=%s", response.Code, response.Body.String())
	}
	var body taskAttemptsResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) != 2 || body.Items[0].AttemptNumber != 1 || body.Items[1].AttemptNumber != 2 {
		t.Fatalf("attempt order = %#v", body.Items)
	}
	if body.Items[0].WorkerHostname == nil || *body.Items[0].WorkerHostname != hostname ||
		body.Items[0].DurationMS == nil || *body.Items[0].DurationMS < 0 {
		t.Fatalf("attempt fields = %#v", body.Items[0])
	}
	if body.Task.ID != id || body.Task.Status != task.StatusSucceeded || body.Task.AttemptCount != 2 {
		t.Fatalf("task summary = %#v", body.Task)
	}
}

func TestTaskAttemptsEndpointErrorsAndEmptyHistory(t *testing.T) {
	id := "00000000-0000-4000-8000-000000000011"
	handler := NewHandler(&fakeStore{tasks: []task.Task{{ID: id, Status: task.StatusPending}}},
		&fakeQueue{}, log.New(io.Discard, "", 0))
	tests := []struct {
		path string
		code int
	}{
		{"/api/tasks/not-a-uuid/attempts", http.StatusBadRequest},
		{"/api/tasks/00000000-0000-4000-8000-000000000099/attempts", http.StatusNotFound},
		{"/api/tasks/" + id + "/attempts", http.StatusOK},
	}
	for _, test := range tests {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
		if response.Code != test.code {
			t.Fatalf("%s status = %d, want %d; body=%s", test.path, response.Code, test.code, response.Body.String())
		}
		if test.code == http.StatusOK {
			var body taskAttemptsResponse
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Items == nil || len(body.Items) != 0 {
				t.Fatalf("empty attempts = %#v", body.Items)
			}
		} else {
			var body map[string]map[string]any
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body["error"]["code"] == "" {
				t.Fatalf("structured error = %s, %v", response.Body.String(), err)
			}
		}
	}
}

func TestCancelTaskEndpoint(t *testing.T) {
	pendingID := "00000000-0000-4000-8000-000000000031"
	runningID := "00000000-0000-4000-8000-000000000032"
	succeededID := "00000000-0000-4000-8000-000000000033"
	tasks := &fakeStore{tasks: []task.Task{
		{ID: pendingID, Status: task.StatusPending},
		{ID: runningID, Status: task.StatusRunning},
		{ID: succeededID, Status: task.StatusSucceeded},
	}}
	handler := NewHandler(tasks, &fakeQueue{}, log.New(io.Discard, "", 0))
	tests := []struct {
		path      string
		code      int
		errorCode string
	}{
		{"/api/tasks/" + pendingID + "/cancel", http.StatusOK, ""},
		{"/api/tasks/" + runningID + "/cancel", http.StatusAccepted, ""},
		{"/api/tasks/" + runningID + "/cancel", http.StatusAccepted, ""},
		{"/api/tasks/" + succeededID + "/cancel", http.StatusConflict, "TASK_NOT_CANCELLABLE"},
		{"/api/tasks/bad/cancel", http.StatusBadRequest, "INVALID_UUID"},
		{"/api/tasks/00000000-0000-4000-8000-000000000099/cancel", http.StatusNotFound, "TASK_NOT_FOUND"},
		{"/api/tasks/" + pendingID + "/cancel", http.StatusConflict, "TASK_NOT_CANCELLABLE"},
	}
	for _, test := range tests {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, test.path, nil))
		if response.Code != test.code || response.Header().Get("Content-Type") != "application/json" {
			t.Fatalf("%s = %d %s", test.path, response.Code, response.Body.String())
		}
		if test.errorCode != "" {
			var body map[string]map[string]any
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body["error"]["code"] != test.errorCode {
				t.Fatalf("error response = %s, %v", response.Body.String(), err)
			}
		}
	}
}
