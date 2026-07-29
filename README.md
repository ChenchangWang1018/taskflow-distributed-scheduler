 # TaskFlow

> **Under active development**

TaskFlow is a distributed asynchronous task execution system built with Go, PostgreSQL, and Redis. It separates task submission from execution, distributes queued work across independent worker processes, and prevents duplicate execution through atomic PostgreSQL task claiming.

The current implementation covers Phase 1, Phase 2, and Phase 3A retries. It is an educational portfolio project, not a production-ready or fully fault-tolerant task platform.

## Current features

- REST API for task submission and status queries
- PostgreSQL persistence for task and worker state
- Redis list-backed asynchronous task queue
- Separate Go API and worker services
- Multiple independently consuming worker processes
- Unique UUID-based worker registration with readable log names
- Configurable concurrency limit for each worker process
- Concurrent task execution with Go goroutines
- Atomic `PENDING` to `RUNNING` task transitions
- Duplicate execution prevention through atomic claiming
- Graceful worker shutdown that records `STOPPED`
- Configurable automatic retries with capped exponential backoff
- A separate retry scheduler with atomic retry-ready claiming
- Deterministic `flaky` and `always_fail` task types for retry testing
- Final `FAILED` state after retry exhaustion
- Docker Compose local deployment
- Automated Go tests, race detection, and vet verification

TaskFlow currently supports three task types:

```json
{
  "type": "sleep",
  "payload": {
    "duration_seconds": 5
  }
}
```

`duration_seconds` must be an integer from 1 to 30. The implemented task lifecycle is:

```text
PENDING -> RUNNING -----------------------> SUCCEEDED
             |
             +-> RETRYING -> PENDING
             |
             +----------------------------> FAILED
```

`attempt_count` is incremented atomically when an execution attempt starts. `max_retries` is the number of additional attempts permitted after the initial attempt, so `max_retries: 2` allows at most three total attempts. A failed attempt is retryable while `attempt_count <= max_retries`; otherwise it becomes terminally `FAILED`.

## Architecture

```text
Client
  |
API Server
  |
PostgreSQL + Redis Queue <--- Retry Scheduler
  |
+----------------+----------------+----------------+
|                |                |                |
Worker 1         Worker 2         Worker 3         Worker N
|                |                |                |
Configurable goroutine execution slots per worker
```

The API stores task metadata in PostgreSQL and pushes the task ID to a Redis list. Redis distributes queued IDs among blocking worker consumers, although it does not guarantee equal distribution across workers.

PostgreSQL is the source of truth for task and worker state. Before execution, a worker must atomically transition a task from `PENDING` to `RUNNING`:

```sql
UPDATE tasks
SET status = 'RUNNING',
    attempt_count = attempt_count + 1,
    worker_id = $2,
    started_at = now(),
    next_attempt_at = NULL,
    updated_at = now()
WHERE id = $1 AND status = 'PENDING'
RETURNING ...;
```

Only one worker or goroutine can receive a row from this update, so later attempts skip execution. This prevents duplicate execution through atomic claiming, but it is not a strict exactly-once delivery guarantee.

Each worker reserves a local execution slot before removing another ID from Redis. `WORKER_CONCURRENCY` controls the maximum number of tasks that one worker process can execute simultaneously.

When execution fails, the worker stores the error and either moves the task to `RETRYING` with a future `next_attempt_at`, or to `FAILED` if no retry remains. The scheduler polls for eligible retries, atomically moves them from `RETRYING` to `PENDING`, and then re-enqueues their IDs. `FOR UPDATE SKIP LOCKED` prevents multiple scheduler processes from selecting the same retry.

Backoff is calculated from the attempt that just failed:

```text
delay = min(base_delay * 2^(attempt_count - 1), maximum_delay)
```

With a two-second base, failures after attempts 1, 2, and 3 wait 2, 4, and 8 seconds. A later successful attempt clears `error_message` and `next_attempt_at`; a terminal failure retains its final error.

## Technology stack

- Go 1.23
- PostgreSQL 17
- Redis 7
- Docker and Docker Compose, including API, worker, and retry-scheduler services
- `pgx` PostgreSQL driver
- `go-redis` Redis client

## Run locally

Requirements: Docker with Docker Compose.

If an existing database volume does not contain the latest worker or retry columns, recreate the local development volumes once:

```bash
docker compose down -v
```

Start the complete system with one worker process:

```bash
docker compose up --build
```

Start three worker processes, each with the default concurrency of two:

```bash
docker compose up --build --scale worker=3
```

Override per-worker concurrency from the command line:

```bash
WORKER_CONCURRENCY=1 docker compose up --build --scale worker=1
```

The API is available at `http://localhost:8080`. If that port is occupied:

```bash
TASKFLOW_HOST_PORT=18080 docker compose up --build --scale worker=3
```

Check API health:

```bash
curl http://localhost:8080/health
```

Create a task:

```bash
curl -i -X POST http://localhost:8080/api/tasks \
  -H 'Content-Type: application/json' \
  -d '{"type":"sleep","payload":{"duration_seconds":5}}'
```

The API returns `201 Created` with a UUID and an initial status of `PENDING`. Inspect that task:

```bash
curl http://localhost:8080/api/tasks/<task-id>
```

List all tasks, newest first:

```bash
curl http://localhost:8080/api/tasks
```

Create a flaky task that fails on attempts 1 and 2, then succeeds on attempt 3:

```bash
curl -X POST http://localhost:8080/api/tasks \
  -H 'Content-Type: application/json' \
  -d '{
    "type":"flaky",
    "payload":{"fail_until_attempt":2,"duration_seconds":1},
    "max_retries":3
  }'
```

Create a task that exhausts two retries and finishes as `FAILED`:

```bash
curl -X POST http://localhost:8080/api/tasks \
  -H 'Content-Type: application/json' \
  -d '{
    "type":"always_fail",
    "payload":{"duration_seconds":1},
    "max_retries":2
  }'
```

`max_retries` is optional, defaults to zero, and accepts values from 0 to 10. The deterministic development task types accept an optional duration; `flaky.fail_until_attempt` accepts values from 1 to 11.

Stop the system with `Ctrl+C`, followed by:

```bash
docker compose down
```

## API

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/health` | Return API health |
| `POST` | `/api/tasks` | Validate, persist, and enqueue a task |
| `GET` | `/api/tasks` | List tasks by newest creation time |
| `GET` | `/api/tasks/{id}` | Retrieve one task by UUID |

Errors are returned as JSON. Unsupported task types and invalid sleep durations return `400 Bad Request`; unknown task IDs return `404 Not Found`.

## Configuration

Do not commit a real `.env` file. `.env.example` contains safe local-development values.

| Variable | Default | Purpose |
| --- | --- | --- |
| `API_PORT` | `8080` | API listening port inside the container |
| `DATABASE_URL` | required outside Compose | PostgreSQL connection string |
| `REDIS_ADDR` | `localhost:6379` | Redis address |
| `REDIS_PASSWORD` | empty | Redis password |
| `REDIS_DB` | `0` | Redis logical database |
| `TASK_QUEUE_NAME` | `taskflow:tasks` | Redis list name |
| `WORKER_CONCURRENCY` | `2` | Maximum simultaneous tasks per worker |
| `RETRY_BASE_DELAY_SECONDS` | `2` | Delay after the first failed attempt |
| `RETRY_MAX_DELAY_SECONDS` | `60` | Maximum exponential backoff delay |
| `RETRY_POLL_INTERVAL_SECONDS` | `1` | Retry scheduler polling interval |
| `TASKFLOW_HOST_PORT` | `8080` | Host port published by Compose |

`WORKER_CONCURRENCY` accepts values from 1 to 100. Docker Compose reads it from the invoking environment and resolves to `2` when it is unset.

PostgreSQL applies the SQL files under `migrations/` only when a new Compose database volume is initialized.

## Verification

Automated checks:

```bash
go test ./...
go test -race ./...
go vet ./...
docker compose config
```

Manual Phase 2 verification completed:

- Three workers with `WORKER_CONCURRENCY=2` executed six 10-second tasks concurrently; all completed in approximately 10 seconds.
- One worker with `WORKER_CONCURRENCY=1` executed two 10-second tasks serially in approximately 20 seconds.
- Enqueuing the same task ID more than once produced one successful claim, one execution, and one successful completion; later claims were rejected after the task was running or completed.
- A batch of 20 submissions produced 20 unique task IDs. All reached `SUCCEEDED`, none remained `PENDING` or `RUNNING`, and no duplicate processing or completion was observed.

The automated worker tests also cover registration, graceful stop behavior, competing atomic claims, duplicate-execution prevention, and the per-worker concurrency limit.

Phase 3A tests additionally cover retry request validation, attempt semantics, deterministic task failures, exponential backoff and its cap, `RUNNING` failure transitions, retry eligibility, atomic scheduling, and duplicate scheduler attempts.

Docker verification covered a flaky task succeeding on attempt 3, an always-failing task reaching `FAILED` after its initial attempt plus two retries, scheduler re-enqueueing after backoff, and duplicate Redis messages being rejected without incrementing the completed task's attempt count.

## Current limitations

The following features are not implemented:

- Periodic worker heartbeat updates
- Detection of crashed or unavailable workers
- Recovery or reassignment of abandoned `RUNNING` tasks
- Task timeout handling
- Monitoring dashboard
- Metrics and performance benchmarking dashboard
- Production authentication and authorization

Additional Phase 2 limitations:

- Redis list consumption does not provide acknowledgement or redelivery after a worker crash.
- PostgreSQL insertion and Redis enqueue are not transactional; an enqueue failure can leave a `PENDING` task without queued work.
- The scheduler changes a retry to `PENDING` before enqueueing it. If that Redis push fails, the task can remain `PENDING` without queued work; reconciliation belongs to a later reliability phase.
- A forcibly terminated worker can remain recorded as `ACTIVE` because heartbeat-based detection is not implemented.
- Only `sleep` plus the deterministic development-only `flaky` and `always_fail` task types are supported.

## Roadmap

### Phase 1 — Core task execution

- [x] Initialize the Go backend
- [x] Create the task submission API
- [x] Define the PostgreSQL task schema
- [x] Add the Redis-backed task queue
- [x] Build the worker service
- [x] Store and query task status

### Phase 2 — Distributed workers and concurrency

- [x] Support multiple worker processes
- [x] Add worker registration
- [x] Implement atomic task claiming
- [x] Add configurable worker concurrency
- [x] Prevent duplicate task execution
- [x] Add graceful worker shutdown status updates

### Phase 3 — Reliability

- [x] Add configurable automatic retries
- [x] Implement capped exponential backoff
- [x] Add deterministic retry test tasks
- [x] Add the retry scheduler
- [x] Mark tasks `FAILED` after retry exhaustion
- [ ] Add periodic worker heartbeats
- [ ] Detect unavailable workers
- [ ] Recover abandoned tasks
- [ ] Add task timeout handling

### Phase 4 — Monitoring

- [ ] Build a monitoring dashboard
- [ ] Display task and worker state
- [ ] Add metrics and performance benchmarking

### Phase 5 — Delivery improvements

- [ ] Add CI
- [ ] Add deployment automation and documentation

## License

This project is intended for educational and portfolio purposes.
