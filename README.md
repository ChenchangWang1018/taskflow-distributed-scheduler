 # TaskFlow

> **Under active development**

TaskFlow is a distributed asynchronous task execution system built with Go, PostgreSQL, and Redis. It separates task submission from execution, distributes queued work across independent worker processes, and prevents duplicate execution through atomic PostgreSQL task claiming.

The current implementation covers Phase 1 through Phase 3C-2 reliability, Phase 4A–4C operational APIs, and Phase 4D-4 task and Worker operations. It is an educational portfolio project, not a production-ready or fully fault-tolerant task platform. The frontend provides a live Overview, task operations, and Worker fleet/detail observability without Worker management actions.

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
- Periodic worker heartbeats backed by PostgreSQL `last_seen`
- Configurable stale-worker detection in an independent monitor service
- Explicit `ACTIVE`, `STOPPED`, and `OFFLINE` worker states
- Atomic recovery of `RUNNING` tasks owned by `OFFLINE` workers
- Stale completion protection through worker ownership checks
- Independent recovery service that integrates with the retry scheduler
- Configurable per-attempt task timeouts with context-aware built-in tasks
- Timeout retry integration and stale late-result protection
- Healthy workers continue consuming after an individual task timeout
- Filtered, paginated, and deterministically sorted task browsing
- Worker list and detail APIs with current running-task counts
- Current task, worker, and recent 24-hour summary statistics
- Configurable origin allowlist for future frontend clients
- Immutable per-claim execution-attempt history
- Distinct `SUCCEEDED`, `FAILED`, `TIMED_OUT`, and `ABANDONED` attempt outcomes
- Task execution timeline API with worker identity and duration
- Atomic cancellation of pending and retrying tasks
- Cooperative cross-process cancellation of running attempts
- Cancellation-aware attempt history, statistics, retries, and recovery
- Docker Compose local deployment
- Automated Go tests, race detection, and vet verification
- Responsive React dashboard shell and design system
- Live statistics Overview with three-second polling and backend connection state
- Task lifecycle distribution, compact worker fleet health, recent task activity, and operational notices
- Responsive task filtering, sorting, pagination, detail, payload inspection, and attempt timelines
- Immediate and cooperative individual task cancellation UI
- Worker fleet filtering, pagination, heartbeat freshness, detail health, and current workload navigation

TaskFlow currently supports three task types:

```json
{
  "type": "sleep",
  "payload": {
    "duration_seconds": 5
  },
  "max_retries": 2,
  "timeout_seconds": 3
}
```

`duration_seconds` must be an integer from 1 to 30. `timeout_seconds` is optional and must be an integer from 1 to 3600 when supplied. Omission uses `TASK_DEFAULT_TIMEOUT_SECONDS`, which defaults to 60. Zero is rejected rather than having an ambiguous “disabled” meaning.

The timeout applies independently to every attempt, not to the task's lifetime across retries. The implemented task lifecycle is:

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
       ^
       |
Worker Monitor
       |
Task Recovery Service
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

Only one worker or goroutine can receive a row from this update, and the claiming worker must still be `ACTIVE`, so later or offline-worker attempts skip execution. This prevents duplicate execution through atomic claiming, but it is not a strict exactly-once delivery guarantee.

Each worker reserves a local execution slot before removing another ID from Redis. `WORKER_CONCURRENCY` controls the maximum number of tasks that one worker process can execute simultaneously.

When execution fails, the worker stores the error and either moves the task to `RETRYING` with a future `next_attempt_at`, or to `FAILED` if no retry remains. The scheduler polls for eligible retries, atomically moves them from `RETRYING` to `PENDING`, and then re-enqueues their IDs. `FOR UPDATE SKIP LOCKED` prevents multiple scheduler processes from selecting the same retry.

Each claimed attempt runs with a context deadline derived from the task's persisted `timeout_seconds`. The built-in `sleep`, `flaky`, and `always_fail` delays cooperatively stop on cancellation. At the deadline the worker stops waiting, records `task execution timed out after <duration>`, and uses the same ownership-guarded retry transition as an ordinary failure. Timeout handling does not increment `attempt_count`; only the next atomic claim does. A timeout releases the worker's execution slot and does not stop its heartbeat or other execution slots.

Completion and failure writes require the task to remain `RUNNING`, retain the same `worker_id`, and have an `ACTIVE` owner. Consequently a late result cannot overwrite a timeout, recovery, retry, or reassignment. This is stale-result protection, not exactly-once execution.

Backoff is calculated from the attempt that just failed:

```text
delay = min(base_delay * 2^(attempt_count - 1), maximum_delay)
```

With a two-second base, failures after attempts 1, 2, and 3 wait 2, 4, and 8 seconds. A later successful attempt clears `error_message` and `next_attempt_at`; a terminal failure retains its final error.

## Worker lifecycle

```text
new worker -> ACTIVE -> STOPPED   graceful SIGTERM or SIGINT
                     -> OFFLINE   heartbeat timeout detected by monitor
```

Each worker registers with a new UUID and database-generated `started_at` and `last_seen` timestamps. One heartbeat loop per worker periodically advances `last_seen`, but only while that record remains `ACTIVE`. A process restart creates a new worker identity; it does not reactivate an old `STOPPED` or `OFFLINE` record.

The independent monitor uses database time to atomically update stale records from `ACTIVE` to `OFFLINE`. The status guard makes multiple monitor instances safe and prevents repeated offline logs or changes to `STOPPED` workers. Graceful shutdown stops the heartbeat loop before recording `STOPPED`.

If a heartbeat reaches PostgreSQL but the worker record is no longer `ACTIVE`, the process treats that result as terminal: it logs once, cancels its shared run context, stops consuming queue items, and exits without rewriting the existing `OFFLINE` or `STOPPED` status. Temporary database or network heartbeat errors are logged and retried.

`OFFLINE` is the recovery signal for tasks still owned by that worker. Task leases, general execution timeouts, and active process cancellation are not implemented.

## Abandoned-task recovery

When a monitor marks a worker `OFFLINE`, the independent recovery service atomically selects `RUNNING` tasks still owned by that worker. Recovery does not increment `attempt_count` because the abandoned attempt was already counted when it started.

```text
OFFLINE owner + RUNNING task
              |
              +-> RETRYING -> PENDING -> RUNNING on a healthy worker
              |
              +-> FAILED when attempt_count > max_retries
```

For retryable tasks, recovery applies the same exponential backoff used for execution failures, records an informative error, clears `worker_id`, and leaves delayed enqueueing to the existing retry scheduler. When retries are exhausted, it clears ownership and marks the task `FAILED` with `completed_at`.

Recovery and completion are both guarded in PostgreSQL. Multiple recovery instances use locked, status-checked updates, so only one can recover a particular attempt. Worker success and failure updates require the task to remain `RUNNING` and owned by that worker, preventing a stale worker from overwriting recovered or reassigned state.

The delivery model is at-least-once. Atomic claims and ownership checks prevent ordinary duplicate concurrent execution and stale result writes, but a partitioned old process may continue producing external side effects after its task is recovered. TaskFlow does not claim exactly-once execution.

## Technology stack

- Go 1.23
- PostgreSQL 17
- Redis 7
- Docker and Docker Compose, including API, worker, retry-scheduler, worker-monitor, and recovery services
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

Run the frontend in a second terminal:

```bash
cd frontend
npm install
npm run dev
```

It opens at `http://localhost:5173` and uses `http://localhost:8080` by default. To use another API origin, copy `frontend/.env.example` to `frontend/.env` and set `VITE_API_BASE_URL`. See [frontend/README.md](frontend/README.md) for routes, commands, polling behavior, and the exact Phase 4D-2 scope.

Create a task:

```bash
curl -i -X POST http://localhost:8080/api/tasks \
  -H 'Content-Type: application/json' \
  -d '{"type":"sleep","payload":{"duration_seconds":5},"timeout_seconds":10}'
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

`timeout_seconds` is optional. Omission uses the finite configured default of 60 seconds; explicit values accept 1 through 3600 seconds. The value limits one attempt, so retries receive fresh deadlines.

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
| `GET` | `/api/tasks/{id}/attempts` | Retrieve the task's execution-attempt timeline |
| `POST` | `/api/tasks/{id}/cancel` | Cancel queued work or request running-attempt cancellation |
| `GET` | `/api/workers` | List and inspect worker lifecycle state |
| `GET` | `/api/workers/{id}` | Retrieve a worker and its running-task count |
| `GET` | `/api/stats` | Return current dashboard summary counts |

Errors are returned as JSON. Unsupported task types and invalid sleep durations return `400 Bad Request`; unknown task IDs return `404 Not Found`.

### Dashboard-ready collection APIs

`GET /api/tasks` supports:

| Parameter | Rules |
| --- | --- |
| `status` | Case-insensitive `PENDING`, `RUNNING`, `RETRYING`, `SUCCEEDED`, `FAILED`, or `CANCELLED` |
| `type` | Exact trimmed task type; an explicitly empty value is rejected |
| `worker_id` | Exact Worker UUID; limits results to tasks currently owned by that Worker |
| `limit` | Integer 1–100; default 20 |
| `offset` | Non-negative integer; default 0 |
| `sort` | `created_at`, `updated_at`, `started_at`, `completed_at`, `status`, or `type`; default `created_at` |
| `order` | Case-insensitive `asc` or `desc`; default `desc` |

The response contains `items`, `pagination` (`limit`, `offset`, and filtered `total`), and normalized `filters`. Empty results return HTTP 200 with an empty array. Every sort adds `id` in the same direction as a deterministic secondary key.

```json
{
  "items": [],
  "pagination": {"limit": 20, "offset": 0, "total": 0},
  "filters": {"status": null, "sort": "created_at", "order": "desc"}
}
```

`GET /api/workers` uses the same pagination rules. It accepts an `ACTIVE`, `STOPPED`, or `OFFLINE` status and sorting by `started_at`, `last_seen`, `created_at`, `status`, or `hostname`. The default is `started_at desc`. List and detail records include `running_task_count`, calculated from current `RUNNING` task ownership; concurrency utilization is not returned because configured concurrency is not persisted per worker.

`GET /api/stats` returns explicit counts for every current task and worker status plus `succeeded_last_24h`, `failed_last_24h`, and a UTC `generated_at`. Recent counts use terminal tasks whose `completed_at` falls within the preceding 24 hours. These are live operational values from efficient database aggregate queries, not a transactional historical snapshot, and may change immediately after the response.

New Phase 4A endpoint errors use a stable shape:

```json
{
  "error": {
    "code": "INVALID_QUERY_PARAMETER",
    "message": "limit must be between 1 and 100",
    "details": {"parameter": "limit"}
  }
}
```

Existing task creation and task-detail errors retain their original response shape for compatibility. Unexpected database details are logged server-side and are not returned to clients.

### Task cancellation

`POST /api/tasks/{id}/cancel` accepts no request body and supports `PENDING`, `RETRYING`, and `RUNNING` tasks:

| Current state | Response | Result |
| --- | --- | --- |
| `PENDING` | 200 | Immediately becomes `CANCELLED`; no attempt is created |
| `RETRYING` | 200 | Immediately becomes `CANCELLED`; `next_attempt_at` is cleared |
| `RUNNING` | 202 | Remains `RUNNING` with `cancellation_requested_at` until its worker acknowledges cancellation |
| Terminal | 409 | `TASK_NOT_CANCELLABLE` structured error |

A repeated request while running cancellation is pending returns 202 without duplicating state changes. Once the task is `CANCELLED`, another request returns 409.

PostgreSQL is the cross-process source of truth. Each running attempt checks its guarded task row every `TASK_CANCELLATION_POLL_INTERVAL_MS` and cancels its execution context when it observes a request. The worker then atomically changes the task and matching attempt to `CANCELLED`, records `task cancelled by request`, clears ownership, and releases its execution slot.

Cancellation, timeout, success, failure, and abandoned recovery all require the current task status, worker ownership, and attempt number. Only one terminal transition can win. Late results cannot overwrite `CANCELLED`; recovery ignores completed cancellation; and the scheduler selects only `RETRYING` tasks.

Cancelling a `PENDING` task can leave a stale ID in Redis. PostgreSQL remains authoritative: atomic claim rejects `CANCELLED`, `attempt_count` remains unchanged, and no attempt row is created.

Cancellation is cooperative, not rollback. Code that ignores context may continue producing effects after TaskFlow stops waiting, and already-issued external side effects cannot necessarily be undone.

### Task attempt history

Every successful atomic task claim creates exactly one `RUNNING` row in `task_attempts`. Its `attempt_number` is the task's newly incremented `attempt_count`; creation, retry scheduling, re-enqueueing, and rejected claims do not create attempts.

Attempt outcomes describe execution rather than scheduling:

| Attempt status | Meaning |
| --- | --- |
| `RUNNING` | A worker currently owns the attempt |
| `SUCCEEDED` | Execution completed successfully |
| `FAILED` | Execution returned an ordinary error, whether or not the task will retry |
| `TIMED_OUT` | The per-attempt deadline expired |
| `ABANDONED` | Recovery closed the attempt because its owning worker became `OFFLINE` |

The current graceful-shutdown path cancels in-flight execution contexts and records such cancellation as the ordinary `FAILED` outcome when the worker still owns the task; it is not classified as `TIMED_OUT`.

Task-level `RETRYING` is intentionally not an attempt status. For example, a flaky task can have attempt 1 `FAILED`, task state `RETRYING`, and then attempt 2 `SUCCEEDED`. A timeout-exhausted task can have two `TIMED_OUT` attempts and final task state `FAILED`.

```bash
curl http://localhost:8080/api/tasks/<task-id>/attempts
```

```json
{
  "items": [
    {
      "id": "...",
      "task_id": "...",
      "attempt_number": 1,
      "worker_id": "...",
      "worker_hostname": "worker-host",
      "timeout_seconds": 5,
      "status": "FAILED",
      "started_at": "2026-07-31T09:00:00Z",
      "completed_at": "2026-07-31T09:00:01Z",
      "duration_ms": 1000,
      "error_message": "simulated failure",
      "created_at": "2026-07-31T09:00:00Z",
      "updated_at": "2026-07-31T09:00:01Z"
    }
  ],
  "task": {"id": "...", "status": "RETRYING", "attempt_count": 1}
}
```

Attempts are ordered by `attempt_number` ascending. Terminal attempts have a non-negative `duration_ms` derived from database timestamps; a running attempt has `completed_at`, `duration_ms`, and `error_message` as `null`. Malformed IDs return structured HTTP 400 errors, missing tasks return structured HTTP 404 errors, and an existing unclaimed task returns HTTP 200 with `items: []`.

Claim plus attempt creation is one PostgreSQL statement. Success, failure, and timeout close the matching `RUNNING` attempt before the ownership-guarded task transition can occur. Abandoned recovery closes the current attempt inside its existing locked recovery statement. The unique `(task_id, attempt_number)` constraint prevents duplicate history numbers.

Attempt history begins when migration `006_create_task_attempts.sql` is applied. Existing tasks are not backfilled because their historical worker ownership and timestamps cannot be reconstructed truthfully.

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
| `WORKER_HEARTBEAT_INTERVAL_SECONDS` | `5` | Worker heartbeat interval |
| `WORKER_OFFLINE_THRESHOLD_SECONDS` | `15` | Age after which an `ACTIVE` worker is stale |
| `WORKER_MONITOR_POLL_INTERVAL_SECONDS` | `5` | Worker monitor polling interval |
| `TASK_RECOVERY_POLL_INTERVAL_SECONDS` | `5` | Abandoned-task recovery polling interval |
| `TASK_DEFAULT_TIMEOUT_SECONDS` | `60` | Timeout used when a task request omits `timeout_seconds` |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:3000,http://localhost:5173` | Comma-separated exact frontend origins |
| `TASK_CANCELLATION_POLL_INTERVAL_MS` | `500` | Cancellation polling interval; accepts 100–10000ms |
| `TASKFLOW_HOST_PORT` | `8080` | Host port published by Compose |

`WORKER_CONCURRENCY` accepts values from 1 to 100. Docker Compose reads it from the invoking environment and resolves to `2` when it is unset.

All heartbeat settings must be positive, and the offline threshold must be at least twice the heartbeat interval to reduce false positives.

`TASK_DEFAULT_TIMEOUT_SECONDS` must be an integer from 1 through 3600.

CORS origins must be explicit HTTP or HTTPS origins without paths, queries, or fragments. Matching requests receive `Access-Control-Allow-Origin`; unconfigured origins receive no CORS permission. Preflight supports `GET`, `POST`, and `OPTIONS` with the `Content-Type` header. Credentials and wildcard origins are not enabled.

Phase 4A uses the existing `tasks_created_at_idx`, task retry index, and worker status indexes. No new index migration was added: the flexible sort choices and current portfolio-scale workload do not justify several speculative composite indexes. Filtering, sorting, pagination, counts, worker running-task aggregation, and statistics all execute in PostgreSQL rather than loading complete tables into Go.

Phase 4B adds a unique `(task_id, attempt_number)` index through its constraint, plus `(worker_id, started_at DESC)` for future worker-oriented history and `(status, started_at DESC)` for operational outcome queries. No redundant standalone task-attempt index is added because the unique constraint already supports ordered per-task timelines.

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

Heartbeat and monitor tests cover timestamp advancement, active-only updates, graceful stop, stale detection, protection of recent and stopped records, multiple-monitor safety, and context cancellation.

Docker verification confirmed that healthy `last_seen` timestamps advance, SIGKILL results in `OFFLINE` after the configured threshold, and graceful SIGTERM results in `STOPPED` that the monitor does not overwrite.

Phase 3C-1 verification confirmed that an abandoned attempt remains counted once, recovery moves a retryable task through `RETRYING`, the scheduler re-enqueues it after backoff, a healthy worker claims the next attempt, and the task completes successfully.

Phase 3C-2 tests cover request and configuration validation, default persistence, context cancellation for every built-in task type, retry and terminal timeout transitions, attempt accounting, stored timeout errors, continued worker heartbeat and task consumption, non-cooperative late results, and the timeout-versus-recovery race.

## Manual task-timeout verification

Use short retry delays:

```bash
RETRY_BASE_DELAY_SECONDS=1 \
RETRY_MAX_DELAY_SECONDS=2 \
RETRY_POLL_INTERVAL_SECONDS=1 \
docker compose up --build
```

Submit a task whose two permitted attempts both exceed their deadlines:

```bash
curl -X POST http://localhost:8080/api/tasks \
  -H 'Content-Type: application/json' \
  -d '{
    "type":"sleep",
    "payload":{"duration_seconds":10},
    "max_retries":1,
    "timeout_seconds":2
  }'
```

Copy the returned ID and observe `RUNNING -> RETRYING -> PENDING -> RUNNING -> FAILED`:

```bash
watch -n 1 curl -s http://localhost:8080/api/tasks/<task-id>
docker compose logs -f worker scheduler
```

The final response has `attempt_count: 2`, a timeout error, and `timeout_seconds: 2`; the test finishes much sooner than two complete 10-second sleeps.

Then prove the worker remains healthy:

```bash
curl -X POST http://localhost:8080/api/tasks \
  -H 'Content-Type: application/json' \
  -d '{"type":"sleep","payload":{"duration_seconds":1},"timeout_seconds":5}'

docker compose exec postgres psql -U taskflow -d taskflow -c \
  "SELECT id, status, last_seen FROM workers ORDER BY created_at DESC;"
```

The second task succeeds and the worker remains `ACTIVE` with advancing heartbeats.

## Manual worker-lifecycle verification

Start three workers:

```bash
docker compose up --build --scale worker=3
```

Inspect worker state:

```bash
docker compose exec postgres psql -U taskflow -d taskflow -c \
  "SELECT id, hostname, status, started_at, last_seen FROM workers ORDER BY created_at;"
```

Run that query twice more than five seconds apart. Healthy workers remain `ACTIVE` and their `last_seen` values advance.

For graceful shutdown, list containers and stop one with SIGTERM:

```bash
docker compose ps worker
docker stop --time 10 <worker-container>
```

Query the workers table again. The selected worker becomes `STOPPED` and remains `STOPPED` after waiting longer than the offline threshold.

For forced termination, start multiple workers, select another container, and send SIGKILL:

```bash
docker compose up -d --scale worker=3
docker compose ps worker
docker kill --signal KILL <worker-container>
```

Wait longer than the offline threshold plus one monitor poll, then query the workers table. The killed worker becomes `OFFLINE`; healthy workers remain `ACTIVE`. The recovery service then processes any `RUNNING` tasks owned by the killed worker.

To verify multiple-monitor safety:

```bash
docker compose up -d --scale monitor=2
docker compose exec postgres psql -U taskflow -d taskflow -c \
  "INSERT INTO workers (id, hostname, status, last_seen) VALUES
   ('00000000-0000-4000-8000-000000000004', 'stale-test', 'ACTIVE', now() - interval '1 minute');"
```

After one poll, the synthetic worker is `OFFLINE`. Each monitor uses an atomic `WHERE status = 'ACTIVE'` update, so only one transition returns and logs that worker.

To verify stale-process self-termination, select an active worker ID and mark only its database record offline:

```bash
docker compose exec postgres psql -U taskflow -d taskflow -c \
  "UPDATE workers SET status = 'OFFLINE' WHERE id = '<worker-id>' AND status = 'ACTIVE';"
docker compose logs -f worker
```

Within one heartbeat interval, that worker logs that it is no longer `ACTIVE`, stops consuming tasks, and exits. Its database status remains `OFFLINE`.

## Manual abandoned-task recovery

Use accelerated liveness settings for a short local test:

```bash
WORKER_HEARTBEAT_INTERVAL_SECONDS=1 \
WORKER_OFFLINE_THRESHOLD_SECONDS=3 \
WORKER_MONITOR_POLL_INTERVAL_SECONDS=1 \
TASK_RECOVERY_POLL_INTERVAL_SECONDS=1 \
RETRY_BASE_DELAY_SECONDS=1 \
docker compose up --build --scale worker=2
```

Submit a recoverable 30-second task:

```bash
curl -X POST http://localhost:8080/api/tasks \
  -H 'Content-Type: application/json' \
  -d '{"type":"sleep","payload":{"duration_seconds":30},"max_retries":1}'
```

Copy the returned task ID, wait for it to become `RUNNING`, and find its owning container:

```bash
docker compose exec postgres psql -U taskflow -d taskflow -c \
  "SELECT task.id, task.status, task.attempt_count, worker.id AS worker_id, worker.hostname
   FROM tasks AS task
   JOIN workers AS worker ON worker.id = task.worker_id
   WHERE task.id = '<task-id>';"
```

The hostname is the worker container's short ID. Kill it without graceful shutdown:

```bash
docker kill --signal KILL <worker-hostname>
```

Inspect the task and service logs:

```bash
curl http://localhost:8080/api/tasks/<task-id>
docker compose logs monitor recovery scheduler worker
```

The expected flow is `RUNNING -> RETRYING -> PENDING -> RUNNING -> SUCCEEDED`, with `attempt_count` changing from 1 to 2 only when the healthy worker claims the retry.

## Current limitations

The following features are not implemented:

- Task leases
- Production authentication and authorization
- Task creation UI, Worker management actions, and bulk task actions
- Real-time WebSocket or SSE updates
- Historical time-series metrics

Current implementation limitations:

- Redis list consumption does not provide acknowledgement or redelivery after a worker crash.
- PostgreSQL insertion and Redis enqueue are not transactional; an enqueue failure can leave a `PENDING` task without queued work.
- The scheduler changes a retry to `PENDING` before enqueueing it. If that Redis push fails, the task can remain `PENDING` without queued work; reconciliation belongs to a later reliability phase.
- Offline detection is threshold-based and does not prove that a process is permanently unavailable.
- Recovery cannot cancel a stale process that is still executing, so external side effects must be designed for at-least-once execution.
- Timeout cancellation is cooperative. TaskFlow stops waiting at the deadline, but arbitrary task code may ignore its context and continue running.
- Already-issued external side effects cannot necessarily be rolled back after a timeout, cancellation, recovery, or retry.
- TaskFlow does not provide strict exactly-once execution.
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
- [x] Add periodic worker heartbeats
- [x] Detect stale workers and mark them `OFFLINE`
- [x] Add the independent worker monitor
- [x] Recover `RUNNING` tasks owned by `OFFLINE` workers
- [x] Reject stale worker completions after recovery
- [x] Add an independent, multi-instance-safe recovery service
- [x] Add per-attempt task timeout handling
- [x] Integrate timeouts with retries and terminal failure
- [x] Add context-aware cancellation for built-in task types
- [x] Reject stale late results after timeout

### Phase 4 — Monitoring

- [x] Add filtered, paginated task browsing APIs
- [x] Add worker list and detail visibility
- [x] Add current system summary statistics
- [x] Add configurable CORS for frontend development
- [x] Persist one history record per successful task claim
- [x] Record success, failure, timeout, and abandoned attempt outcomes
- [x] Add the task execution timeline API
- [x] Add pending and retrying task cancellation
- [x] Add cooperative running-attempt cancellation
- [x] Integrate cancellation with attempt history and stale-result protection
- [x] Establish the frontend shell, design system, routing, and stats Overview
- [x] Enhance Overview with lifecycle, worker fleet, recent activity, and operational health
- [x] Build task browsing, Task Detail, attempt timeline, and cancellation controls
- [x] Build Worker fleet, Worker Detail, heartbeat, and current workload views
- [ ] Add real-time updates
- [ ] Add historical metrics and performance benchmarking

### Phase 5 — Delivery improvements

- [ ] Add CI
- [ ] Add deployment automation and documentation

## License

This project is intended for educational and portfolio purposes.
