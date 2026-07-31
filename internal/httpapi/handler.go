package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/queue"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/store"
	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/task"
)

type Handler struct {
	store                 store.Store
	queue                 queue.Queue
	logger                *log.Logger
	defaultTimeoutSeconds int
	allowedOrigins        map[string]struct{}
}

func NewHandler(tasks store.Store, tasksQueue queue.Queue, logger *log.Logger, configuredTimeout ...int) http.Handler {
	defaultTimeoutSeconds := task.DefaultTimeoutSeconds
	if len(configuredTimeout) > 0 {
		defaultTimeoutSeconds = configuredTimeout[0]
	}
	return newHandler(tasks, tasksQueue, logger, defaultTimeoutSeconds, nil)
}

func NewHandlerWithConfig(
	tasks store.Store,
	tasksQueue queue.Queue,
	logger *log.Logger,
	defaultTimeoutSeconds int,
	allowedOrigins []string,
) http.Handler {
	return newHandler(tasks, tasksQueue, logger, defaultTimeoutSeconds, allowedOrigins)
}

func newHandler(
	tasks store.Store,
	tasksQueue queue.Queue,
	logger *log.Logger,
	defaultTimeoutSeconds int,
	allowedOrigins []string,
) http.Handler {
	origins := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		origins[origin] = struct{}{}
	}
	h := &Handler{
		store: tasks, queue: tasksQueue, logger: logger,
		defaultTimeoutSeconds: defaultTimeoutSeconds,
		allowedOrigins:        origins,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", h.health)
	mux.HandleFunc("POST /api/tasks", h.createTask)
	mux.HandleFunc("GET /api/tasks", h.listTasks)
	mux.HandleFunc("GET /api/tasks/{id}", h.getTask)
	mux.HandleFunc("GET /api/tasks/{id}/attempts", h.listTaskAttempts)
	mux.HandleFunc("POST /api/tasks/{id}/cancel", h.cancelTask)
	mux.HandleFunc("GET /api/workers", h.listWorkers)
	mux.HandleFunc("GET /api/workers/{id}", h.getWorker)
	mux.HandleFunc("GET /api/stats", h.stats)
	return corsMiddleware(origins, recoverMiddleware(logger, mux))
}

func (h *Handler) cancelTask(w http.ResponseWriter, r *http.Request) {
	id := strings.ToLower(r.PathValue("id"))
	if !validUUID(id) {
		writeAPIError(w, http.StatusBadRequest, "INVALID_UUID", "invalid task ID", "")
		return
	}
	value, result, err := h.store.RequestTaskCancellation(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, "TASK_NOT_FOUND", "task not found", "")
		return
	}
	if err != nil {
		h.internalAPIError(w, "cancel task", err)
		return
	}
	switch result {
	case store.CancellationImmediate:
		h.logger.Printf("task %s cancelled before execution", id)
		writeJSON(w, http.StatusOK, value)
	case store.CancellationRequested, store.CancellationPending:
		if result == store.CancellationRequested {
			h.logger.Printf("task %s cancellation requested", id)
		}
		writeJSON(w, http.StatusAccepted, value)
	case store.CancellationTerminal:
		writeAPIError(w, http.StatusConflict, "TASK_NOT_CANCELLABLE", "task is already in a terminal state", "")
	default:
		h.internalAPIError(w, "cancel task", errors.New("unknown cancellation result"))
	}
}

type taskAttemptsResponse struct {
	Items []task.Attempt      `json:"items"`
	Task  taskAttemptsSummary `json:"task"`
}

type taskAttemptsSummary struct {
	ID           string      `json:"id"`
	Status       task.Status `json:"status"`
	AttemptCount int         `json:"attempt_count"`
}

func (h *Handler) listTaskAttempts(w http.ResponseWriter, r *http.Request) {
	id := strings.ToLower(r.PathValue("id"))
	if !validUUID(id) {
		writeAPIError(w, http.StatusBadRequest, "INVALID_UUID", "invalid task ID", "")
		return
	}
	value, err := h.store.Get(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, "TASK_NOT_FOUND", "task not found", "")
		return
	}
	if err != nil {
		h.internalAPIError(w, "get task attempts summary", err)
		return
	}
	items, err := h.store.ListTaskAttempts(r.Context(), id)
	if err != nil {
		h.internalAPIError(w, "list task attempts", err)
		return
	}
	if items == nil {
		items = make([]task.Attempt, 0)
	}
	writeJSON(w, http.StatusOK, taskAttemptsResponse{
		Items: items,
		Task:  taskAttemptsSummary{ID: value.ID, Status: value.Status, AttemptCount: value.AttemptCount},
	})
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "healthy"})
}

func (h *Handler) createTask(w http.ResponseWriter, r *http.Request) {
	var request task.CreateRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON request")
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "request must contain one JSON object")
		return
	}
	if err := request.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	id, err := newUUID()
	if err != nil {
		h.internalError(w, "generate task ID", err)
		return
	}
	timeoutSeconds := h.defaultTimeoutSeconds
	if request.TimeoutSeconds != nil {
		timeoutSeconds = *request.TimeoutSeconds
	}
	created, err := h.store.Create(r.Context(), task.Task{
		ID: id, Type: request.Type, Payload: request.Payload, Status: task.StatusPending,
		MaxRetries: request.MaxRetries, TimeoutSeconds: timeoutSeconds,
	})
	if err != nil {
		h.internalError(w, "create task", err)
		return
	}
	if err := h.queue.Push(r.Context(), created.ID); err != nil {
		// The database row remains PENDING so that a later recovery mechanism can
		// safely enqueue it; Phase 1 intentionally does not implement that recovery.
		h.internalError(w, "enqueue task", err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) listTasks(w http.ResponseWriter, r *http.Request) {
	options, queryErr := parseListOptions(r.URL.Query(), true)
	if queryErr != nil {
		writeAPIError(w, http.StatusBadRequest, queryErr.Code, queryErr.Message, queryErr.Parameter)
		return
	}
	values, total, err := h.store.ListTasks(r.Context(), options)
	if err != nil {
		h.internalAPIError(w, "list tasks", err)
		return
	}
	writeJSON(w, http.StatusOK, listResponse[task.Task]{
		Items:      values,
		Pagination: pagination{Limit: options.Limit, Offset: options.Offset, Total: total},
		Filters: filters{Status: nullable(options.Status), Type: nullable(options.Type), WorkerID: nullable(options.WorkerID),
			Sort: options.Sort, Order: options.Order},
	})
}

type listResponse[T any] struct {
	Items      []T        `json:"items"`
	Pagination pagination `json:"pagination"`
	Filters    filters    `json:"filters,omitempty"`
}

type pagination struct {
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
	Total  int `json:"total"`
}

type filters struct {
	Status   *string `json:"status"`
	Type     *string `json:"type,omitempty"`
	WorkerID *string `json:"worker_id,omitempty"`
	Sort     string  `json:"sort"`
	Order    string  `json:"order"`
}

type queryError struct {
	Code, Message, Parameter string
}

func parseListOptions(values url.Values, tasks bool) (store.ListOptions, *queryError) {
	options := store.ListOptions{Limit: 20, Sort: "started_at", Order: "desc"}
	if tasks {
		options.Sort = "created_at"
	}
	if value := values.Get("limit"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > 100 {
			return options, &queryError{"INVALID_QUERY_PARAMETER", "limit must be between 1 and 100", "limit"}
		}
		options.Limit = parsed
	} else if values.Has("limit") {
		return options, &queryError{"INVALID_QUERY_PARAMETER", "limit must be between 1 and 100", "limit"}
	}
	if value := values.Get("offset"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 0 {
			return options, &queryError{"INVALID_QUERY_PARAMETER", "offset must be a non-negative integer", "offset"}
		}
		options.Offset = parsed
	} else if values.Has("offset") {
		return options, &queryError{"INVALID_QUERY_PARAMETER", "offset must be a non-negative integer", "offset"}
	}
	if values.Has("status") {
		options.Status = strings.ToUpper(strings.TrimSpace(values.Get("status")))
		if options.Status == "" {
			return options, &queryError{"INVALID_QUERY_PARAMETER", "status must not be empty", "status"}
		}
		if tasks {
			if _, err := task.ParseStatus(options.Status); err != nil {
				return options, &queryError{"INVALID_TASK_STATUS", "unsupported task status", "status"}
			}
		} else if !validWorkerStatus(options.Status) {
			return options, &queryError{"INVALID_WORKER_STATUS", "unsupported worker status", "status"}
		}
	}
	if tasks && values.Has("type") {
		options.Type = strings.TrimSpace(values.Get("type"))
		if options.Type == "" {
			return options, &queryError{"INVALID_QUERY_PARAMETER", "type must not be empty", "type"}
		}
	}
	if tasks && values.Has("worker_id") {
		options.WorkerID = strings.ToLower(strings.TrimSpace(values.Get("worker_id")))
		if !validUUID(options.WorkerID) {
			return options, &queryError{"INVALID_UUID", "invalid worker ID", "worker_id"}
		}
	}
	if values.Has("sort") {
		options.Sort = strings.ToLower(strings.TrimSpace(values.Get("sort")))
	}
	allowedSort := map[string]bool{"started_at": true, "last_seen": true, "created_at": true,
		"status": true, "hostname": true}
	if tasks {
		allowedSort = map[string]bool{"created_at": true, "updated_at": true, "started_at": true,
			"completed_at": true, "status": true, "type": true}
	}
	if !allowedSort[options.Sort] {
		return options, &queryError{"INVALID_QUERY_PARAMETER", "unsupported sort field", "sort"}
	}
	if values.Has("order") {
		options.Order = strings.ToLower(strings.TrimSpace(values.Get("order")))
	}
	if options.Order != "asc" && options.Order != "desc" {
		return options, &queryError{"INVALID_QUERY_PARAMETER", `order must be "asc" or "desc"`, "order"}
	}
	return options, nil
}

func validWorkerStatus(value string) bool {
	switch store.WorkerStatus(value) {
	case store.WorkerActive, store.WorkerStopped, store.WorkerOffline:
		return true
	default:
		return false
	}
}

func nullable(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func (h *Handler) listWorkers(w http.ResponseWriter, r *http.Request) {
	options, queryErr := parseListOptions(r.URL.Query(), false)
	if queryErr != nil {
		writeAPIError(w, http.StatusBadRequest, queryErr.Code, queryErr.Message, queryErr.Parameter)
		return
	}
	values, total, err := h.store.ListWorkers(r.Context(), options)
	if err != nil {
		h.internalAPIError(w, "list workers", err)
		return
	}
	writeJSON(w, http.StatusOK, listResponse[store.WorkerRecord]{
		Items: values, Pagination: pagination{options.Limit, options.Offset, total},
		Filters: filters{Status: nullable(options.Status), Sort: options.Sort, Order: options.Order},
	})
}

func (h *Handler) getWorker(w http.ResponseWriter, r *http.Request) {
	id := strings.ToLower(r.PathValue("id"))
	if !validUUID(id) {
		writeAPIError(w, http.StatusBadRequest, "INVALID_UUID", "invalid worker ID", "")
		return
	}
	value, err := h.store.GetWorker(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeAPIError(w, http.StatusNotFound, "WORKER_NOT_FOUND", "worker not found", "")
		return
	}
	if err != nil {
		h.internalAPIError(w, "get worker", err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (h *Handler) stats(w http.ResponseWriter, r *http.Request) {
	value, err := h.store.Stats(r.Context())
	if err != nil {
		h.internalAPIError(w, "get stats", err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (h *Handler) getTask(w http.ResponseWriter, r *http.Request) {
	id := strings.ToLower(r.PathValue("id"))
	if !validUUID(id) {
		writeError(w, http.StatusBadRequest, "invalid task ID")
		return
	}
	value, err := h.store.Get(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "task not found")
		return
	}
	if err != nil {
		h.internalError(w, "get task", err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func (h *Handler) internalError(w http.ResponseWriter, operation string, err error) {
	h.logger.Printf("%s: %v", operation, err)
	writeError(w, http.StatusInternalServerError, "internal server error")
}

func (h *Handler) internalAPIError(w http.ResponseWriter, operation string, err error) {
	h.logger.Printf("%s: %v", operation, err)
	writeAPIError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "internal server error", "")
}

func writeAPIError(w http.ResponseWriter, status int, code, message, parameter string) {
	type errorBody struct {
		Code    string            `json:"code"`
		Message string            `json:"message"`
		Details map[string]string `json:"details,omitempty"`
	}
	body := errorBody{Code: code, Message: message}
	if parameter != "" {
		body.Details = map[string]string{"parameter": parameter}
	}
	writeJSON(w, status, map[string]errorBody{"error": body})
}

func corsMiddleware(origins map[string]struct{}, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if _, allowed := origins[origin]; allowed && origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		http.Error(w, `{"error":"failed to encode response"}`, http.StatusInternalServerError)
	}
}

func recoverMiddleware(logger *log.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if value := recover(); value != nil {
				logger.Printf("panic handling request: %v", value)
				writeError(w, http.StatusInternalServerError, "internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func newUUID() (string, error) {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	bytes[6] = (bytes[6] & 0x0f) | 0x40
	bytes[8] = (bytes[8] & 0x3f) | 0x80
	value := hex.EncodeToString(bytes[:])
	return value[0:8] + "-" + value[8:12] + "-" + value[12:16] + "-" + value[16:20] + "-" + value[20:32], nil
}

func validUUID(value string) bool {
	if len(value) != 36 || value[8] != '-' || value[13] != '-' || value[18] != '-' || value[23] != '-' {
		return false
	}
	_, err := hex.DecodeString(strings.ReplaceAll(value, "-", ""))
	return err == nil
}
