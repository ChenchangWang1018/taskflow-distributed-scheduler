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
	ID        string
	Hostname  string
	Status    WorkerStatus
	StartedAt time.Time
	LastSeen  time.Time
	CreatedAt time.Time
}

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
	Get(context.Context, string) (task.Task, error)
	Claim(context.Context, string, string) (task.Task, bool, error)
	Complete(context.Context, string, string, task.Status, *string) error
	Fail(context.Context, string, string, string, time.Time) (task.Status, error)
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
	timeout_seconds`

func scanTask(scanner interface{ Scan(...any) error }) (task.Task, error) {
	var value task.Task
	var status string
	err := scanner.Scan(&value.ID, &value.Type, &value.Payload, &status, &value.ErrorMessage,
		&value.CreatedAt, &value.UpdatedAt, &value.StartedAt, &value.CompletedAt,
		&value.AttemptCount, &value.MaxRetries, &value.NextAttemptAt, &value.WorkerID,
		&value.TimeoutSeconds)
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

func (p *Postgres) Get(ctx context.Context, id string) (task.Task, error) {
	return scanTask(p.db.QueryRowContext(ctx, `SELECT `+columns+` FROM tasks WHERE id = $1`, id))
}

func (p *Postgres) Claim(ctx context.Context, id, workerID string) (task.Task, bool, error) {
	row := p.db.QueryRowContext(ctx, `UPDATE tasks SET status = 'RUNNING',
		attempt_count = attempt_count + 1, worker_id = $2, started_at = now(),
		completed_at = NULL, next_attempt_at = NULL, updated_at = now()
		WHERE id = $1 AND status = 'PENDING'
		  AND EXISTS (
			SELECT 1 FROM workers
			WHERE workers.id = $2 AND workers.status = 'ACTIVE'
		  )
		RETURNING `+columns, id, workerID)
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
	result, err := p.db.ExecContext(ctx, `UPDATE tasks SET status = $2, error_message = $3,
		completed_at = $4, next_attempt_at = NULL, updated_at = $4
		WHERE id = $1 AND status = 'RUNNING' AND worker_id = $5
		  AND EXISTS (
			SELECT 1 FROM workers
			WHERE workers.id = $5 AND workers.status = 'ACTIVE'
		  )`,
		id, status, message, time.Now().UTC(), workerID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return ErrStaleCompletion
	}
	return err
}

func (p *Postgres) Fail(
	ctx context.Context,
	id, workerID, message string,
	nextAttemptAt time.Time,
) (task.Status, error) {
	var status string
	err := p.db.QueryRowContext(ctx, `UPDATE tasks SET
		status = CASE WHEN attempt_count <= max_retries THEN 'RETRYING' ELSE 'FAILED' END,
		error_message = $2,
		next_attempt_at = CASE WHEN attempt_count <= max_retries THEN $3::timestamptz ELSE NULL END,
		completed_at = CASE WHEN attempt_count <= max_retries THEN NULL ELSE now() END,
		updated_at = now()
		WHERE id = $1 AND status = 'RUNNING' AND worker_id = $4
		  AND EXISTS (
			SELECT 1 FROM workers
			WHERE workers.id = $4 AND workers.status = 'ACTIVE'
		  )
		RETURNING status`, id, message, nextAttemptAt, workerID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrStaleCompletion
	}
	if err != nil {
		return "", err
	}
	return task.ParseStatus(status)
}

func (p *Postgres) RecoverAbandonedTasks(
	ctx context.Context,
	baseDelay, maxDelay time.Duration,
	limit int,
) ([]RecoveredTask, error) {
	rows, err := p.db.QueryContext(ctx, `WITH abandoned AS (
			SELECT task.id, task.worker_id
			FROM tasks AS task
			JOIN workers AS worker ON worker.id = task.worker_id
			WHERE task.status = 'RUNNING' AND worker.status = 'OFFLINE'
			ORDER BY task.started_at
			LIMIT $3
			FOR UPDATE OF task SKIP LOCKED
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
		SET status = 'PENDING', next_attempt_at = NULL, updated_at = now()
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
