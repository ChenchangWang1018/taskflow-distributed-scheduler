# TaskFlow

TaskFlow is a small asynchronous task execution system built with Go, PostgreSQL, and Redis. Phase 1 accepts validated sleep tasks over HTTP, persists their state, queues them, and executes them in a separate worker process.

> This is an educational portfolio project under active development. Reliability and distributed-worker features listed below are planned, not implemented.

## Implemented in Phase 1

- Go API server with health, create, list, and get-task endpoints
- PostgreSQL task metadata and constrained lifecycle states
- Redis list queue with blocking worker consumption
- One worker with an atomic `PENDING` to `RUNNING` claim
- Sleep task execution and `SUCCEEDED`/`FAILED` completion recording
- Graceful process shutdown, structured JSON errors, and focused unit tests
- Docker Compose development environment

The currently supported lifecycle is:

```text
PENDING -> RUNNING -> SUCCEEDED
                   -> FAILED
```

## Architecture

```text
Client -> Go API -> PostgreSQL
             |
             v
        Redis list -> Go worker -> PostgreSQL
```

The API writes a task row before adding its UUID to Redis. The worker blocks on the Redis list, atomically claims the corresponding row, executes it, and records timestamps and the terminal status. HTTP handlers, database access, queue access, and worker execution are separate packages.

## Run locally

Requirements: Docker with Docker Compose.

```bash
docker compose up --build
```

The API is available at `http://localhost:8080`. PostgreSQL and Redis are only exposed to other Compose services.

Check health:

```bash
curl http://localhost:8080/health
```

Create a task:

```bash
curl -i -X POST http://localhost:8080/api/tasks \
  -H 'Content-Type: application/json' \
  -d '{"type":"sleep","payload":{"duration_seconds":5}}'
```

The response has HTTP status `201 Created` and includes a UUID with status `PENDING`. Copy the returned `id`, then inspect it:

```bash
curl http://localhost:8080/api/tasks/<task-id>
```

It should change to `RUNNING`, then to `SUCCEEDED` after roughly five seconds. List newest tasks first with:

```bash
curl http://localhost:8080/api/tasks
```

Stop the environment with `Ctrl+C`, then:

```bash
docker compose down
```

To also remove local PostgreSQL and Redis data:

```bash
docker compose down -v
```

## Configuration

Copy `.env.example` when running the binaries outside Compose. `DATABASE_URL` is required; the other settings have local defaults.

| Variable | Default |
| --- | --- |
| `API_PORT` | `8080` |
| `DATABASE_URL` | required |
| `REDIS_ADDR` | `localhost:6379` |
| `REDIS_PASSWORD` | empty |
| `REDIS_DB` | `0` |
| `TASK_QUEUE_NAME` | `taskflow:tasks` |

The Compose PostgreSQL container applies `migrations/001_create_tasks.sql` when its data volume is first initialized.

## Development checks

With Go 1.23 or newer installed:

```bash
go mod download
gofmt -w .
go test ./...
go vet ./...
docker compose config
```

## Current limitations

- Only `sleep` tasks with an integer duration from 1 to 30 seconds are supported.
- Compose starts one worker. No worker registry, heartbeat, concurrency controls, or multi-worker coordination exists yet.
- There are no retries, backoff, timeouts, distributed locks, abandoned-task recovery, or frontend dashboard.
- PostgreSQL insertion and Redis enqueue are not transactional. If enqueueing fails, a `PENDING` row can remain without queued work.
- The queue uses a basic Redis list and does not provide acknowledgement or redelivery after a worker crash.
- Schema migrations run automatically only for a newly initialized Compose database volume.

## Next phase

Phase 2 will focus on explicitly supporting multiple workers, worker registration, configurable concurrency, and stronger task-claim coordination. Reliability features such as retries, heartbeat monitoring, and failure recovery remain later work.

## License

This project is intended for educational and portfolio purposes.
