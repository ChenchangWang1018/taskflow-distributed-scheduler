CREATE TABLE IF NOT EXISTS workers (
    id UUID PRIMARY KEY,
    hostname TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'ACTIVE',
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT workers_status_check
        CHECK (status IN ('ACTIVE', 'STOPPED'))
);

CREATE INDEX IF NOT EXISTS workers_status_idx ON workers (status);
