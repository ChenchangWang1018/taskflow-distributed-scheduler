ALTER TABLE tasks
    ADD COLUMN IF NOT EXISTS timeout_seconds INTEGER NOT NULL DEFAULT 60;

ALTER TABLE tasks DROP CONSTRAINT IF EXISTS tasks_timeout_seconds_check;
ALTER TABLE tasks
    ADD CONSTRAINT tasks_timeout_seconds_check
    CHECK (timeout_seconds BETWEEN 1 AND 3600);
