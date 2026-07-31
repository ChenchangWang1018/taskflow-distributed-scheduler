package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/ChenchangWang1018/taskflow-distributed-scheduler/internal/task"
	_ "github.com/jackc/pgx/v5/stdlib"
)

var (
	ErrNotFound        = errors.New("task not found")
	ErrStaleCompletion = errors.New("task completion rejected because ownership changed")
)

type WorkerStatus string

const (
	WorkerActive  WorkerStatus = "ACTIVE"
	WorkerStopped WorkerStatus = "STOPPED"
	WorkerOffline WorkerStatus = "OFFLINE"
)

type WorkerRecord struct {
	ID               string       `json:"id"`
	Hostname         string       `json:"hostname"`
	Status           WorkerStatus `json:"status"`
	StartedAt        time.Time    `json:"started_at"`
	LastSeen         time.Time    `json:"last_seen"`
	CreatedAt        time.Time    `json:"created_at"`
	RunningTaskCount int          `json:"running_task_count"`
}

type ListOptions struct {
	Status   string
	Type     string
	WorkerID string
	Limit    int
	Offset   int
	Sort     string
	Order    string
}

type TaskStats struct {
	Total     int `json:"total"`
	Pending   int `json:"pending"`
	Running   int `json:"running"`
	Retrying  int `json:"retrying"`
	Succeeded int `json:"succeeded"`
	Failed    int `json:"failed"`
	Cancelled int `json:"cancelled"`
}

type WorkerStats struct {
	Total   int `json:"total"`
	Active  int `json:"active"`
	Stopped int `json:"stopped"`
	Offline int `json:"offline"`
}

type RecentStats struct {
	SucceededLast24Hours int `json:"succeeded_last_24h"`
	FailedLast24Hours    int `json:"failed_last_24h"`
}

type SystemStats struct {
	Tasks       TaskStats   `json:"tasks"`
	Workers     WorkerStats `json:"workers"`
	Recent      RecentStats `json:"recent"`
	GeneratedAt time.Time   `json:"generated_at"`
}

type CancellationResult string

const (
	CancellationImmediate CancellationResult = "IMMEDIATE"
	CancellationRequested CancellationResult = "REQUESTED"
	CancellationPending   CancellationResult = "PENDING"
	CancellationTerminal  CancellationResult = "TERMINAL"
)

type RecoveredTask struct {
	ID            string
	WorkerID      string
	Status        task.Status
	AttemptCount  int
	NextAttemptAt *time.Time
}

type Store interface {
	Create(context.Context, task.Task) (task.Task, error)
	List(context.Context) ([]task.Task, error)
	ListTasks(context.Context, ListOptions) ([]task.Task, int, error)
	ListWorkers(context.Context, ListOptions) ([]WorkerRecord, int, error)
	GetWorker(context.Context, string) (WorkerRecord, error)
	Stats(context.Context) (SystemStats, error)
	ListTaskAttempts(context.Context, string) ([]task.Attempt, error)
	Get(context.Context, string) (task.Task, error)
	Claim(context.Context, string, string) (task.Task, bool, error)
	Complete(context.Context, string, string, task.Status, *string) error
	Fail(context.Context, string, string, string, time.Time) (task.Status, error)
	FailAttempt(context.Context, string, string, string, time.Time, task.AttemptStatus) (task.Status, error)
	RequestTaskCancellation(context.Context, string) (task.Task, CancellationResult, error)
	IsTaskCancellationRequested(context.Context, string, string, int) (bool, error)
	CompleteTaskCancellation(context.Context, string, string, int, string) error
	ReadyRetries(context.Context, int) ([]string, error)
	RecoverAbandonedTasks(context.Context, time.Duration, time.Duration, int) ([]RecoveredTask, error)
	RegisterWorker(context.Context, string, string) (WorkerRecord, error)
	UpdateWorkerHeartbeat(context.Context, string) (bool, error)
	MarkStaleWorkersOffline(context.Context, time.Duration) ([]WorkerRecord, error)
	StopWorker(context.Context, string) error
}

type Postgres struct {
	db *sql.DB
}

func Open(ctx context.Context, url string) (*Postgres, error) {
	db, err := sql.Open("pgx", url)
	if err != nil {
		return nil, fmt.Errorf("configure PostgreSQL: %w", err)
	}
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	return &Postgres{db: db}, nil
}

func (p *Postgres) Close() error { return p.db.Close() }

const columns = `id::text, type, payload, status, error_message, created_at, updated_at,
	started_at, completed_at, attempt_count, max_retries, next_attempt_at, worker_id::text,
	timeout_seconds, cancellation_requested_at`

func scanTask(scanner interface{ Scan(...any) error }) (task.Task, error) {
	var value task.Task
	var status string
	err := scanner.Scan(&value.ID, &value.Type, &value.Payload, &status, &value.ErrorMessage,
		&value.CreatedAt, &value.UpdatedAt, &value.StartedAt, &value.CompletedAt,
		&value.AttemptCount, &value.MaxRetries, &value.NextAttemptAt, &value.WorkerID,
		&value.TimeoutSeconds, &value.CancellationRequestedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return value, ErrNotFound
		}
		return value, err
	}
	value.Status, err = task.ParseStatus(status)
	return value, err
}

func (p *Postgres) Create(ctx context.Context, value task.Task) (task.Task, error) {
	row := p.db.QueryRowContext(ctx, `INSERT INTO tasks
		(id, type, payload, status, max_retries, timeout_seconds)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING `+columns,
		value.ID, value.Type, []byte(value.Payload), value.Status, value.MaxRetries,
		value.TimeoutSeconds)
	return scanTask(row)
}

func (p *Postgres) List(ctx context.Context) ([]task.Task, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT `+columns+` FROM tasks ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := make([]task.Task, 0)
	for rows.Next() {
		value, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

var taskSortColumns = map[string]string{
	"created_at": "created_at", "updated_at": "updated_at", "started_at": "started_at",
	"completed_at": "completed_at", "status": "status", "type": "type",
}

var workerSortColumns = map[string]string{
	"started_at": "worker.started_at", "last_seen": "worker.last_seen",
	"created_at": "worker.created_at", "status": "worker.status", "hostname": "worker.hostname",
}

func sortSQL(allowed map[string]string, field, order, secondary string) (string, error) {
	column, ok := allowed[field]
	if !ok {
		return "", fmt.Errorf("unsupported sort field %q", field)
	}
	if order != "asc" && order != "desc" {
		return "", fmt.Errorf("unsupported sort order %q", order)
	}
	return column + " " + order + ", " + secondary + " " + order, nil
}

func (p *Postgres) ListTasks(ctx context.Context, options ListOptions) ([]task.Task, int, error) {
	orderBy, err := sortSQL(taskSortColumns, options.Sort, options.Order, "id")
	if err != nil {
		return nil, 0, err
	}
	where := ` WHERE ($1 = '' OR status = $1) AND ($2 = '' OR type = $2)
		AND ($3 = '' OR worker_id = $3::uuid)`
	var total int
	if err := p.db.QueryRowContext(ctx, `SELECT count(*) FROM tasks`+where,
		options.Status, options.Type, options.WorkerID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := p.db.QueryContext(ctx, `SELECT `+columns+` FROM tasks`+where+
		` ORDER BY `+orderBy+` LIMIT $4 OFFSET $5`,
		options.Status, options.Type, options.WorkerID, options.Limit, options.Offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]task.Task, 0)
	for rows.Next() {
		value, err := scanTask(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, value)
	}
	return items, total, rows.Err()
}

func (p *Postgres) ListWorkers(ctx context.Context, options ListOptions) ([]WorkerRecord, int, error) {
	orderBy, err := sortSQL(workerSortColumns, options.Sort, options.Order, "worker.id")
	if err != nil {
		return nil, 0, err
	}
	where := ` WHERE ($1 = '' OR worker.status = $1)`
	var total int
	if err := p.db.QueryRowContext(ctx, `SELECT count(*) FROM workers AS worker`+where,
		options.Status).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := p.db.QueryContext(ctx, `SELECT worker.id::text, worker.hostname, worker.status,
		worker.started_at, worker.last_seen, worker.created_at,
		count(task.id) FILTER (WHERE task.status = 'RUNNING')
		FROM workers AS worker
		LEFT JOIN tasks AS task ON task.worker_id = worker.id AND task.status = 'RUNNING'`+
		where+` GROUP BY worker.id ORDER BY `+orderBy+` LIMIT $2 OFFSET $3`,
		options.Status, options.Limit, options.Offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]WorkerRecord, 0)
	for rows.Next() {
		var value WorkerRecord
		var status string
		if err := rows.Scan(&value.ID, &value.Hostname, &status, &value.StartedAt,
			&value.LastSeen, &value.CreatedAt, &value.RunningTaskCount); err != nil {
			return nil, 0, err
		}
		value.Status = WorkerStatus(status)
		items = append(items, value)
	}
	return items, total, rows.Err()
}

func (p *Postgres) GetWorker(ctx context.Context, id string) (WorkerRecord, error) {
	var value WorkerRecord
	var status string
	err := p.db.QueryRowContext(ctx, `SELECT worker.id::text, worker.hostname, worker.status,
		worker.started_at, worker.last_seen, worker.created_at,
		count(task.id) FILTER (WHERE task.status = 'RUNNING')
		FROM workers AS worker
		LEFT JOIN tasks AS task ON task.worker_id = worker.id AND task.status = 'RUNNING'
		WHERE worker.id = $1 GROUP BY worker.id`, id).Scan(
		&value.ID, &value.Hostname, &status, &value.StartedAt, &value.LastSeen,
		&value.CreatedAt, &value.RunningTaskCount)
	if errors.Is(err, sql.ErrNoRows) {
		return WorkerRecord{}, ErrNotFound
	}
	if err != nil {
		return WorkerRecord{}, err
	}
	value.Status = WorkerStatus(status)
	return value, nil
}

func (p *Postgres) Stats(ctx context.Context) (SystemStats, error) {
	var result SystemStats
	err := p.db.QueryRowContext(ctx, `SELECT count(*),
		count(*) FILTER (WHERE status = 'PENDING'),
		count(*) FILTER (WHERE status = 'RUNNING'),
		count(*) FILTER (WHERE status = 'RETRYING'),
		count(*) FILTER (WHERE status = 'SUCCEEDED'),
		count(*) FILTER (WHERE status = 'FAILED'),
		count(*) FILTER (WHERE status = 'CANCELLED'),
		count(*) FILTER (WHERE status = 'SUCCEEDED' AND completed_at >= now() - interval '24 hours'),
		count(*) FILTER (WHERE status = 'FAILED' AND completed_at >= now() - interval '24 hours')
		FROM tasks`).Scan(&result.Tasks.Total, &result.Tasks.Pending, &result.Tasks.Running,
		&result.Tasks.Retrying, &result.Tasks.Succeeded, &result.Tasks.Failed, &result.Tasks.Cancelled,
		&result.Recent.SucceededLast24Hours, &result.Recent.FailedLast24Hours)
	if err != nil {
		return result, err
	}
	err = p.db.QueryRowContext(ctx, `SELECT count(*),
		count(*) FILTER (WHERE status = 'ACTIVE'),
		count(*) FILTER (WHERE status = 'STOPPED'),
		count(*) FILTER (WHERE status = 'OFFLINE') FROM workers`).Scan(
		&result.Workers.Total, &result.Workers.Active, &result.Workers.Stopped,
		&result.Workers.Offline)
	result.GeneratedAt = time.Now().UTC()
	return result, err
}

func (p *Postgres) Get(ctx context.Context, id string) (task.Task, error) {
	return scanTask(p.db.QueryRowContext(ctx, `SELECT `+columns+` FROM tasks WHERE id = $1`, id))
}

func (p *Postgres) Claim(ctx context.Context, id, workerID string) (task.Task, bool, error) {
	row := p.db.QueryRowContext(ctx, `WITH claimed AS (
		UPDATE tasks SET status = 'RUNNING',
		attempt_count = attempt_count + 1, worker_id = $2, started_at = now(),
		completed_at = NULL, next_attempt_at = NULL, updated_at = now()
		WHERE id = $1 AND status = 'PENDING'
		  AND EXISTS (
			SELECT 1 FROM workers
			WHERE workers.id = $2 AND workers.status = 'ACTIVE'
		  )
		RETURNING tasks.*
	), attempt AS (
		INSERT INTO task_attempts
			(id, task_id, attempt_number, worker_id, timeout_seconds, status, started_at)
		SELECT gen_random_uuid(), id, attempt_count, worker_id, timeout_seconds, 'RUNNING', started_at
		FROM claimed
		RETURNING task_id
	)
	SELECT `+columns+` FROM claimed WHERE EXISTS (SELECT 1 FROM attempt)`, id, workerID)
	value, err := scanTask(row)
	if errors.Is(err, ErrNotFound) {
		return task.Task{}, false, nil
	}
	return value, err == nil, err
}

func (p *Postgres) Complete(ctx context.Context, id, workerID string, status task.Status, message *string) error {
	if status != task.StatusSucceeded && status != task.StatusFailed {
		return fmt.Errorf("invalid completion status %q", status)
	}
	var updatedID string
	err := p.db.QueryRowContext(ctx, `WITH closed_attempt AS (
		UPDATE task_attempts AS attempt SET status = $2, error_message = $3,
			completed_at = now(), updated_at = now()
		FROM tasks AS task
		WHERE attempt.task_id = task.id AND task.id = $1
		  AND attempt.attempt_number = task.attempt_count
		  AND attempt.worker_id = $4 AND attempt.status = 'RUNNING'
		  AND task.status = 'RUNNING' AND task.worker_id = $4
		  AND EXISTS (SELECT 1 FROM workers WHERE id = $4 AND status = 'ACTIVE')
		RETURNING attempt.task_id
	), completed_task AS (
		UPDATE tasks AS task SET status = $2, error_message = $3,
			completed_at = now(), next_attempt_at = NULL, worker_id = NULL, updated_at = now()
		FROM closed_attempt
		WHERE task.id = closed_attempt.task_id AND task.status = 'RUNNING' AND task.worker_id = $4
		RETURNING task.id
	)
	SELECT id::text FROM completed_task`, id, status, message, workerID).Scan(&updatedID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrStaleCompletion
	}
	return err
}

func (p *Postgres) Fail(
	ctx context.Context,
	id, workerID, message string,
	nextAttemptAt time.Time,
) (task.Status, error) {
	return p.FailAttempt(ctx, id, workerID, message, nextAttemptAt, task.AttemptFailed)
}

func (p *Postgres) FailAttempt(
	ctx context.Context,
	id, workerID, message string,
	nextAttemptAt time.Time,
	attemptStatus task.AttemptStatus,
) (task.Status, error) {
	if attemptStatus != task.AttemptFailed && attemptStatus != task.AttemptTimedOut {
		return "", fmt.Errorf("invalid failed attempt status %q", attemptStatus)
	}
	var status string
	err := p.db.QueryRowContext(ctx, `WITH closed_attempt AS (
		UPDATE task_attempts AS attempt SET status = $5, error_message = $2,
			completed_at = now(), updated_at = now()
		FROM tasks AS task
		WHERE attempt.task_id = task.id AND task.id = $1
		  AND attempt.attempt_number = task.attempt_count
		  AND attempt.worker_id = $4 AND attempt.status = 'RUNNING'
		  AND task.status = 'RUNNING' AND task.worker_id = $4
		  AND EXISTS (SELECT 1 FROM workers WHERE id = $4 AND status = 'ACTIVE')
		RETURNING attempt.task_id
	), failed_task AS (
		UPDATE tasks AS task SET
		status = CASE WHEN attempt_count <= max_retries THEN 'RETRYING' ELSE 'FAILED' END,
		error_message = $2,
		next_attempt_at = CASE WHEN attempt_count <= max_retries THEN $3::timestamptz ELSE NULL END,
		completed_at = CASE WHEN attempt_count <= max_retries THEN NULL ELSE now() END,
		worker_id = NULL,
		updated_at = now()
		FROM closed_attempt
		WHERE task.id = closed_attempt.task_id AND task.status = 'RUNNING' AND task.worker_id = $4
		RETURNING task.status
	)
	SELECT status FROM failed_task`, id, message, nextAttemptAt, workerID, attemptStatus).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrStaleCompletion
	}
	if err != nil {
		return "", err
	}
	return task.ParseStatus(status)
}

func (p *Postgres) RequestTaskCancellation(
	ctx context.Context,
	id string,
) (task.Task, CancellationResult, error) {
	var originalStatus string
	var alreadyRequested, updated bool
	err := p.db.QueryRowContext(ctx, `WITH candidate AS (
		SELECT id, status, cancellation_requested_at FROM tasks WHERE id = $1 FOR UPDATE
	), updated AS (
		UPDATE tasks AS task SET
			status = CASE WHEN candidate.status IN ('PENDING', 'RETRYING') THEN 'CANCELLED' ELSE task.status END,
			cancellation_requested_at = coalesce(task.cancellation_requested_at, now()),
			next_attempt_at = CASE WHEN candidate.status IN ('PENDING', 'RETRYING') THEN NULL ELSE task.next_attempt_at END,
			worker_id = CASE WHEN candidate.status IN ('PENDING', 'RETRYING') THEN NULL ELSE task.worker_id END,
			completed_at = CASE WHEN candidate.status IN ('PENDING', 'RETRYING') THEN now() ELSE task.completed_at END,
			error_message = CASE WHEN candidate.status IN ('PENDING', 'RETRYING') THEN 'task cancelled by request' ELSE task.error_message END,
			updated_at = now()
		FROM candidate
		WHERE task.id = candidate.id AND candidate.status IN ('PENDING', 'RETRYING', 'RUNNING')
		RETURNING task.id
	)
	SELECT candidate.status, candidate.cancellation_requested_at IS NOT NULL,
		EXISTS (SELECT 1 FROM updated) FROM candidate`, id).Scan(
		&originalStatus, &alreadyRequested, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return task.Task{}, "", ErrNotFound
	}
	if err != nil {
		return task.Task{}, "", err
	}
	value, err := p.Get(ctx, id)
	if err != nil {
		return task.Task{}, "", err
	}
	if !updated {
		return value, CancellationTerminal, nil
	}
	if originalStatus == string(task.StatusRunning) {
		if alreadyRequested {
			return value, CancellationPending, nil
		}
		return value, CancellationRequested, nil
	}
	return value, CancellationImmediate, nil
}

func (p *Postgres) IsTaskCancellationRequested(
	ctx context.Context,
	id, workerID string,
	attemptNumber int,
) (bool, error) {
	var requested bool
	err := p.db.QueryRowContext(ctx, `SELECT cancellation_requested_at IS NOT NULL
		FROM tasks WHERE id = $1 AND status = 'RUNNING' AND worker_id = $2
		AND attempt_count = $3`, id, workerID, attemptNumber).Scan(&requested)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return requested, err
}

func (p *Postgres) CompleteTaskCancellation(
	ctx context.Context,
	id, workerID string,
	attemptNumber int,
	message string,
) error {
	var updatedID string
	err := p.db.QueryRowContext(ctx, `WITH cancelled_attempt AS (
		UPDATE task_attempts AS attempt SET status = 'CANCELLED', error_message = $4,
			completed_at = now(), updated_at = now()
		FROM tasks AS task
		WHERE attempt.task_id = task.id AND task.id = $1
		  AND attempt.attempt_number = $3 AND task.attempt_count = $3
		  AND attempt.worker_id = $2 AND attempt.status = 'RUNNING'
		  AND task.status = 'RUNNING' AND task.worker_id = $2
		  AND task.cancellation_requested_at IS NOT NULL
		RETURNING attempt.task_id
	), cancelled_task AS (
		UPDATE tasks AS task SET status = 'CANCELLED', error_message = $4,
			completed_at = now(), next_attempt_at = NULL, worker_id = NULL, updated_at = now()
		FROM cancelled_attempt
		WHERE task.id = cancelled_attempt.task_id AND task.status = 'RUNNING'
		  AND task.worker_id = $2 AND task.attempt_count = $3
		RETURNING task.id
	)
	SELECT id::text FROM cancelled_task`, id, workerID, attemptNumber, message).Scan(&updatedID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrStaleCompletion
	}
	return err
}

func (p *Postgres) ListTaskAttempts(ctx context.Context, taskID string) ([]task.Attempt, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT attempt.id::text, attempt.task_id::text,
		attempt.attempt_number, attempt.worker_id::text, worker.hostname,
		attempt.timeout_seconds, attempt.status, attempt.started_at, attempt.completed_at,
		CASE WHEN attempt.completed_at IS NULL THEN NULL
			ELSE GREATEST(0, floor(extract(epoch FROM (attempt.completed_at - attempt.started_at)) * 1000))::bigint
		END,
		attempt.error_message, attempt.created_at, attempt.updated_at
		FROM task_attempts AS attempt
		LEFT JOIN workers AS worker ON worker.id = attempt.worker_id
		WHERE attempt.task_id = $1 ORDER BY attempt.attempt_number ASC`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]task.Attempt, 0)
	for rows.Next() {
		var value task.Attempt
		var status string
		if err := rows.Scan(&value.ID, &value.TaskID, &value.AttemptNumber, &value.WorkerID,
			&value.WorkerHostname, &value.TimeoutSeconds, &status, &value.StartedAt,
			&value.CompletedAt, &value.DurationMS, &value.ErrorMessage, &value.CreatedAt,
			&value.UpdatedAt); err != nil {
			return nil, err
		}
		value.Status, err = task.ParseAttemptStatus(status)
		if err != nil {
			return nil, err
		}
		if err := value.Validate(); err != nil {
			return nil, err
		}
		items = append(items, value)
	}
	return items, rows.Err()
}

func (p *Postgres) RecoverAbandonedTasks(
	ctx context.Context,
	baseDelay, maxDelay time.Duration,
	limit int,
) ([]RecoveredTask, error) {
	rows, err := p.db.QueryContext(ctx, `WITH abandoned AS (
			SELECT task.id, task.worker_id, task.attempt_count
			FROM tasks AS task
			JOIN workers AS worker ON worker.id = task.worker_id
			WHERE task.status = 'RUNNING' AND worker.status = 'OFFLINE'
			ORDER BY task.started_at
			LIMIT $3
			FOR UPDATE OF task SKIP LOCKED
		), closed_attempt AS (
			UPDATE task_attempts AS attempt
			SET status = 'ABANDONED', completed_at = now(),
				error_message = 'owning worker went offline', updated_at = now()
			FROM abandoned
			WHERE attempt.task_id = abandoned.id
			  AND attempt.attempt_number = abandoned.attempt_count
			  AND attempt.worker_id = abandoned.worker_id
			  AND attempt.status = 'RUNNING'
			RETURNING attempt.task_id
		)
		UPDATE tasks AS task
		SET status = CASE WHEN task.attempt_count <= task.max_retries THEN 'RETRYING' ELSE 'FAILED' END,
			error_message = 'owning worker ' || abandoned.worker_id::text || ' went offline',
			next_attempt_at = CASE
				WHEN task.attempt_count <= task.max_retries THEN
					now() + make_interval(secs => LEAST(
						$1::double precision * power(2::double precision, GREATEST(task.attempt_count - 1, 0)),
						$2::double precision
					))
				ELSE NULL
			END,
			completed_at = CASE WHEN task.attempt_count <= task.max_retries THEN NULL ELSE now() END,
			worker_id = NULL,
			updated_at = now()
		FROM abandoned
		WHERE task.id = abandoned.id
		  AND task.status = 'RUNNING'
		  AND task.worker_id = abandoned.worker_id
		RETURNING task.id::text, abandoned.worker_id::text, task.status,
			task.attempt_count, task.next_attempt_at`,
		baseDelay.Seconds(), maxDelay.Seconds(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	recovered := make([]RecoveredTask, 0)
	for rows.Next() {
		var value RecoveredTask
		var status string
		if err := rows.Scan(&value.ID, &value.WorkerID, &status, &value.AttemptCount, &value.NextAttemptAt); err != nil {
			return nil, err
		}
		value.Status, err = task.ParseStatus(status)
		if err != nil {
			return nil, err
		}
		recovered = append(recovered, value)
	}
	return recovered, rows.Err()
}

func (p *Postgres) ReadyRetries(ctx context.Context, limit int) ([]string, error) {
	rows, err := p.db.QueryContext(ctx, `WITH ready AS (
			SELECT id FROM tasks
			WHERE status = 'RETRYING' AND next_attempt_at <= now()
			ORDER BY next_attempt_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE tasks AS task
		SET status = 'PENDING', next_attempt_at = NULL, worker_id = NULL, updated_at = now()
		FROM ready
		WHERE task.id = ready.id AND task.status = 'RETRYING'
		RETURNING task.id::text`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (p *Postgres) RegisterWorker(ctx context.Context, id, hostname string) (WorkerRecord, error) {
	var worker WorkerRecord
	var status string
	err := p.db.QueryRowContext(ctx, `INSERT INTO workers (id, hostname, status)
		VALUES ($1, $2, 'ACTIVE')
		RETURNING id::text, hostname, status, started_at, last_seen, created_at`,
		id, hostname,
	).Scan(&worker.ID, &worker.Hostname, &status, &worker.StartedAt, &worker.LastSeen, &worker.CreatedAt)
	if err != nil {
		return WorkerRecord{}, err
	}
	worker.Status = WorkerStatus(status)
	return worker, nil
}

func (p *Postgres) UpdateWorkerHeartbeat(ctx context.Context, id string) (bool, error) {
	result, err := p.db.ExecContext(ctx, `UPDATE workers
		SET last_seen = now()
		WHERE id = $1 AND status = 'ACTIVE'`, id)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

func (p *Postgres) MarkStaleWorkersOffline(ctx context.Context, threshold time.Duration) ([]WorkerRecord, error) {
	rows, err := p.db.QueryContext(ctx, `UPDATE workers
		SET status = 'OFFLINE'
		WHERE status = 'ACTIVE'
		  AND last_seen < now() - ($1 * interval '1 microsecond')
		RETURNING id::text, hostname, status, started_at, last_seen, created_at`,
		threshold.Microseconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	workers := make([]WorkerRecord, 0)
	for rows.Next() {
		var worker WorkerRecord
		var status string
		if err := rows.Scan(&worker.ID, &worker.Hostname, &status, &worker.StartedAt, &worker.LastSeen, &worker.CreatedAt); err != nil {
			return nil, err
		}
		worker.Status = WorkerStatus(status)
		workers = append(workers, worker)
	}
	return workers, rows.Err()
}

func (p *Postgres) StopWorker(ctx context.Context, id string) error {
	result, err := p.db.ExecContext(ctx, `UPDATE workers
		SET status = 'STOPPED', last_seen = now()
		WHERE id = $1 AND status IN ('ACTIVE', 'OFFLINE')`, id)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return ErrNotFound
	}
	return err
}
