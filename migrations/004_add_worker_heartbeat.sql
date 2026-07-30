ALTER TABLE workers DROP CONSTRAINT IF EXISTS workers_status_check;
ALTER TABLE workers
    ADD CONSTRAINT workers_status_check
    CHECK (status IN ('ACTIVE', 'STOPPED', 'OFFLINE'));

CREATE INDEX IF NOT EXISTS workers_status_last_seen_idx
    ON workers (status, last_seen);
