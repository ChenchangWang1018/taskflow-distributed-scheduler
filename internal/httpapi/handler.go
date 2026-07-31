package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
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
}

func NewHandler(tasks store.Store, tasksQueue queue.Queue, logger *log.Logger, configuredTimeout ...int) http.Handler {
	defaultTimeoutSeconds := task.DefaultTimeoutSeconds
	if len(configuredTimeout) > 0 {
		defaultTimeoutSeconds = configuredTimeout[0]
	}
	h := &Handler{
		store: tasks, queue: tasksQueue, logger: logger,
		defaultTimeoutSeconds: defaultTimeoutSeconds,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", h.health)
	mux.HandleFunc("POST /api/tasks", h.createTask)
	mux.HandleFunc("GET /api/tasks", h.listTasks)
	mux.HandleFunc("GET /api/tasks/{id}", h.getTask)
	return recoverMiddleware(logger, mux)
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
	values, err := h.store.List(r.Context())
	if err != nil {
		h.internalError(w, "list tasks", err)
		return
	}
	writeJSON(w, http.StatusOK, values)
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
