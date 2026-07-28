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

var ErrNotFound = errors.New("task not found")

type WorkerStatus string

const (
	WorkerActive  WorkerStatus = "ACTIVE"
	WorkerStopped WorkerStatus = "STOPPED"
)

type WorkerRecord struct {
	ID        string
	Hostname  string
	Status    WorkerStatus
	StartedAt time.Time
	LastSeen  time.Time
	CreatedAt time.Time
}

type Store interface {
	Create(context.Context, task.Task) (task.Task, error)
	List(context.Context) ([]task.Task, error)
	Get(context.Context, string) (task.Task, error)
	Claim(context.Context, string) (task.Task, bool, error)
	Complete(context.Context, string, task.Status, *string) error
	RegisterWorker(context.Context, string, string) (WorkerRecord, error)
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

const columns = `id::text, type, payload, status, error_message, created_at, updated_at, started_at, completed_at`

func scanTask(scanner interface{ Scan(...any) error }) (task.Task, error) {
	var value task.Task
	var status string
	err := scanner.Scan(&value.ID, &value.Type, &value.Payload, &status, &value.ErrorMessage,
		&value.CreatedAt, &value.UpdatedAt, &value.StartedAt, &value.CompletedAt)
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
	row := p.db.QueryRowContext(ctx, `INSERT INTO tasks (id, type, payload, status)
		VALUES ($1, $2, $3, $4) RETURNING `+columns,
		value.ID, value.Type, []byte(value.Payload), value.Status)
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

func (p *Postgres) Claim(ctx context.Context, id string) (task.Task, bool, error) {
	row := p.db.QueryRowContext(ctx, `UPDATE tasks SET status = 'RUNNING', started_at = now(), updated_at = now()
		WHERE id = $1 AND status = 'PENDING' RETURNING `+columns, id)
	value, err := scanTask(row)
	if errors.Is(err, ErrNotFound) {
		return task.Task{}, false, nil
	}
	return value, err == nil, err
}

func (p *Postgres) Complete(ctx context.Context, id string, status task.Status, message *string) error {
	if status != task.StatusSucceeded && status != task.StatusFailed {
		return fmt.Errorf("invalid completion status %q", status)
	}
	result, err := p.db.ExecContext(ctx, `UPDATE tasks SET status = $2, error_message = $3,
		completed_at = $4, updated_at = $4 WHERE id = $1 AND status = 'RUNNING'`,
		id, status, message, time.Now().UTC())
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return ErrNotFound
	}
	return err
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

func (p *Postgres) StopWorker(ctx context.Context, id string) error {
	result, err := p.db.ExecContext(ctx, `UPDATE workers
		SET status = 'STOPPED', last_seen = now()
		WHERE id = $1 AND status = 'ACTIVE'`, id)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return ErrNotFound
	}
	return err
}
