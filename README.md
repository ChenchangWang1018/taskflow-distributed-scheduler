# TaskFlow

> **Under active development**

TaskFlow is a distributed asynchronous task execution system built with Go, PostgreSQL, and Redis. It separates task submission from execution, distributes queued work across independent worker processes, and prevents duplicate execution through atomic PostgreSQL task claiming.

The current implementation covers Phase 1 and Phase 2. It is an educational portfolio project, not a production-ready or fully fault-tolerant task platform.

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
- Docker Compose local deployment
- Automated Go tests, race detection, and vet verification

TaskFlow currently supports one task type:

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
PENDING -> RUNNING -> SUCCEEDED
                   -> FAILED
```

## Architecture

```text
Client
  |
API Server
  |
PostgreSQL + Redis Queue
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
SET status = 'RUNNING', started_at = now(), updated_at = now()
WHERE id = $1 AND status = 'PENDING'
RETURNING ...;
```

Only one worker or goroutine can receive a row from this update, so later attempts skip execution. This prevents duplicate execution through atomic claiming, but it is not a strict exactly-once delivery guarantee.

Each worker reserves a local execution slot before removing another ID from Redis. `WORKER_CONCURRENCY` controls the maximum number of tasks that one worker process can execute simultaneously.

## Technology stack

- Go 1.23
- PostgreSQL 17
- Redis 7
- Docker and Docker Compose
- `pgx` PostgreSQL driver
- `go-redis` Redis client

## Run locally

Requirements: Docker with Docker Compose.

If an existing Phase 1 database volume does not contain the workers table, recreate the local development volumes once:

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

## Current limitations

The following features are not implemented:

- Automatic retries
- Exponential backoff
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
- A forcibly terminated worker can remain recorded as `ACTIVE` because heartbeat-based detection is not implemented.
- Only the `sleep` task type is supported.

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

- [ ] Add automatic retries
- [ ] Implement exponential backoff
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
