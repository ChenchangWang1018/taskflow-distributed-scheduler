ALTER TABLE tasks
    ADD COLUMN IF NOT EXISTS attempt_count INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS max_retries INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS next_attempt_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS worker_id UUID REFERENCES workers(id);

ALTER TABLE tasks DROP CONSTRAINT IF EXISTS tasks_status_check;
ALTER TABLE tasks
    ADD CONSTRAINT tasks_status_check
    CHECK (status IN ('PENDING', 'RUNNING', 'RETRYING', 'SUCCEEDED', 'FAILED'));

ALTER TABLE tasks DROP CONSTRAINT IF EXISTS tasks_attempt_count_check;
ALTER TABLE tasks
    ADD CONSTRAINT tasks_attempt_count_check CHECK (attempt_count >= 0);

ALTER TABLE tasks DROP CONSTRAINT IF EXISTS tasks_max_retries_check;
ALTER TABLE tasks
    ADD CONSTRAINT tasks_max_retries_check CHECK (max_retries BETWEEN 0 AND 10);

CREATE INDEX IF NOT EXISTS tasks_retry_ready_idx
    ON tasks (next_attempt_at)
    WHERE status = 'RETRYING';
