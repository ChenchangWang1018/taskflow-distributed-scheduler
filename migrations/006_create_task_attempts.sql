CREATE TABLE task_attempts (
    id UUID PRIMARY KEY,
    task_id UUID NOT NULL REFERENCES tasks(id),
    attempt_number INTEGER NOT NULL,
    worker_id UUID REFERENCES workers(id),
    timeout_seconds INTEGER NOT NULL,
    status TEXT NOT NULL,
    started_at TIMESTAMPTZ NOT NULL,
    completed_at TIMESTAMPTZ,
    error_message TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT task_attempts_number_check CHECK (attempt_number >= 1),
    CONSTRAINT task_attempts_timeout_check CHECK (timeout_seconds BETWEEN 1 AND 3600),
    CONSTRAINT task_attempts_status_check
        CHECK (status IN ('RUNNING', 'SUCCEEDED', 'FAILED', 'TIMED_OUT', 'ABANDONED')),
    CONSTRAINT task_attempts_completion_check CHECK (
        (status = 'RUNNING' AND completed_at IS NULL) OR
        (status <> 'RUNNING' AND completed_at IS NOT NULL)
    ),
    CONSTRAINT task_attempts_task_number_key UNIQUE (task_id, attempt_number)
);

CREATE INDEX task_attempts_worker_started_idx
    ON task_attempts (worker_id, started_at DESC);

CREATE INDEX task_attempts_status_started_idx
    ON task_attempts (status, started_at DESC);
