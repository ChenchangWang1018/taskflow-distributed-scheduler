# TaskFlow

TaskFlow is a distributed asynchronous task scheduler built with Go, PostgreSQL, Redis, React, and Docker. It demonstrates multi-worker execution, ownership-safe state transitions, retries, timeout and cancellation handling, worker health monitoring, abandoned-task recovery, persistent attempt history, and a responsive operations dashboard.

This repository is an educational portfolio project. It models important distributed-systems failure modes and race conditions, but it is not a hardened production task platform.

## Live Demo

**[Open the live TaskFlow dashboard](https://taskflow-web-nqi4mka4qq-uw.a.run.app)**

The public dashboard is deployed on Google Cloud. The React frontend is served by
Nginx on Cloud Run, while the Go API, PostgreSQL, Redis, worker, scheduler,
monitor, and recovery services run on a private Compute Engine VM with no
external IPv4 address. Cloud Run reaches the API through private VPC networking.


## Key features

### Distributed execution

- Redis list-backed asynchronous queue with independently consuming workers
- Multiple worker processes with configurable per-process concurrency
- Atomic PostgreSQL `PENDING` to `RUNNING` claims
- Duplicate-claim prevention and worker-ownership guards
- UUID worker identities, readable log names, registration, and graceful `STOPPED` state

### Reliability and recovery

- Configurable retries with capped exponential backoff
- Dedicated, multi-instance-safe retry scheduler
- Per-attempt deadlines and cooperative context cancellation
- Periodic heartbeats with `ACTIVE`, `STOPPED`, and `OFFLINE` worker states
- Independent monitor and abandoned-task recovery services
- Stale-result rejection after timeout, cancellation, recovery, or ownership change

### Lifecycle and observability

- PostgreSQL-backed task, worker, and attempt state
- One durable history record per successfully claimed attempt
- Task cancellation from `PENDING`, `RETRYING`, or `RUNNING`
- Filtered, sorted, and offset-paginated task and worker APIs
- Current task/worker counts and recent outcome statistics
- Structured operational API errors, with legacy string errors retained on older create/detail handlers

### Operations dashboard

- Live system Overview with lifecycle distribution and fleet health
- Task explorer, Task Detail, JSON payload inspection, and attempt timeline
- Worker explorer, heartbeat freshness, Worker Detail, and current workload
- Task/worker cross-navigation and cooperative cancellation controls
- Task Creation page with verified presets, JSON formatting, and client-side validation
- Responsive dark UI with loading, empty, stale, disconnected, and error states

## Architecture

```mermaid
flowchart LR
    Browser[React dashboard] --> API[Go API]
    Client[API client] --> API
    API --> Postgres[(PostgreSQL)]
    API --> Redis[(Redis queue)]
    Redis --> Workers[Worker processes]
    Workers --> Postgres
    Scheduler[Retry scheduler] --> Postgres
    Scheduler --> Redis
    Monitor[Worker monitor] --> Postgres
    Recovery[Recovery service] --> Postgres
```

| Service | Responsibility |
| --- | --- |
| API | Validates requests, persists tasks, enqueues task IDs, exposes operational APIs, and applies CORS policy |
| PostgreSQL | Source of truth for task lifecycle, current ownership, workers, attempts, and statistics |
| Redis | Queue transport for task IDs consumed with blocking pops |
| Worker | Registers, heartbeats, claims tasks atomically, executes with bounded concurrency, and persists outcomes |
| Scheduler | Selects retry-ready tasks with locking, returns them to `PENDING`, and re-enqueues them |
| Monitor | Marks stale `ACTIVE` workers `OFFLINE` according to heartbeat age |
| Recovery | Closes attempts abandoned by `OFFLINE` workers and schedules a retry or final failure |
| Frontend | Polling-based React operations console for tasks, attempts, workers, statistics, cancellation, and creation |

A normal task moves through the system as follows:

1. A dashboard user or API client submits a task.
2. The API validates and inserts the task in PostgreSQL, then pushes its ID to Redis.
3. A worker receives the ID and atomically claims the task only if it remains `PENDING` and the worker remains `ACTIVE`.
4. The claim increments `attempt_count`, assigns `tasks.worker_id`, and creates the matching `RUNNING` attempt in the same PostgreSQL statement.
5. Success, failure, timeout, cancellation, retry scheduling, and recovery use status/owner/attempt guards so stale processes cannot overwrite newer state.
6. The dashboard observes the persisted state through bounded polling rather than WebSocket or SSE connections.

## Live Deployment Architecture

The live portfolio deployment exposes only the web entry point publicly while keeping the backend VM private.

Traffic path: **Public browser → Cloud Run (React + Nginx) → Direct VPC → private Compute Engine API → PostgreSQL / Redis / workers.**

Deployment characteristics:

- **Cloud Run** serves the production React build through Nginx and provides the public HTTPS endpoint.
- **Nginx** serves SPA routes and reverse-proxies `/api/*` and `/health` to the private backend.
- **Compute Engine** hosts the Dockerized backend stack on a private VM without an external IPv4 address.
- **Direct VPC networking** carries Cloud Run-to-API traffic over the Google Cloud VPC.
- **Docker Compose** runs PostgreSQL, Redis, API, worker, scheduler, monitor, and recovery services on the VM.
- The live demo uses one worker with bounded concurrency to fit the small portfolio VM footprint.


## Task and attempt lifecycle

Task states and attempt outcomes are intentionally separate.

```mermaid
stateDiagram-v2
    [*] --> PENDING: create
    PENDING --> RUNNING: atomic claim
    PENDING --> CANCELLED: cancel before claim
    RUNNING --> SUCCEEDED: execution succeeds
    RUNNING --> RETRYING: failure, timeout, or abandoned owner with retry available
    RUNNING --> FAILED: retries exhausted
    RUNNING --> CANCELLED: worker acknowledges cancellation
    RETRYING --> PENDING: retry scheduler
    RETRYING --> CANCELLED: cancel before retry
    SUCCEEDED --> [*]
    FAILED --> [*]
    CANCELLED --> [*]
```

Task statuses:

- `PENDING` — persisted and eligible to be claimed
- `RUNNING` — currently owned by one worker
- `RETRYING` — waiting until `next_attempt_at`
- `SUCCEEDED` — terminal success
- `FAILED` — terminal failure after retry exhaustion
- `CANCELLED` — terminal cancellation

Attempt statuses:

- `RUNNING` — the persisted execution attempt is in progress
- `SUCCEEDED` — execution completed successfully
- `FAILED` — execution returned an ordinary error
- `TIMED_OUT` — the per-attempt deadline expired
- `ABANDONED` — recovery closed the attempt after its owner became `OFFLINE`
- `CANCELLED` — the worker acknowledged a running-task cancellation request

Important semantics:

- `max_retries` counts additional attempts after the first. `max_retries: 2` permits at most three attempts.
- `timeout_seconds` applies independently to each attempt, not to the task's complete retry lifetime.
- Running cancellation is cooperative. Built-in executors honor context cancellation, but already-issued external side effects cannot be rolled back.
- `tasks.worker_id` represents current ownership and is non-null only while the task is `RUNNING`.
- `task_attempts.worker_id` is retained as historical ownership after an attempt finishes.
- `attempt_count` increments only when a worker successfully claims a new attempt.

## Dashboard

The frontend is a React 19, TypeScript, Vite, Tailwind CSS, React Router, TanStack Query, and Framer Motion application.

| Route | Purpose |
| --- | --- |
| `/` | Live statistics, lifecycle distribution, worker fleet, recent activity, and operational notices |
| `/tasks` | URL-backed task filtering, sorting, pagination, and navigation |
| `/tasks/new` | Task presets, JSON payload editing, validation, and submission |
| `/tasks/:taskId` | Task metadata, payload, attempts, ownership, and cancellation |
| `/workers` | Worker status filtering, sorting, pagination, and heartbeat freshness |
| `/workers/:workerId` | Worker health, metadata, current running-task count, and current workload |

The Overview and task collections poll every three seconds. Active Task Detail and attempt history poll every 1.5 seconds. Worker collections poll every five seconds; active Worker Detail and workload poll every 2.5 seconds. Polling stops for terminal task and worker detail states, and previous values remain visible during background refresh failures.

## Built-in demonstration tasks

The backend accepts only the following executor types. Adding arbitrary external task types requires backend implementation.

### `sleep`

Waits and then succeeds.

```json
{
  "type": "sleep",
  "payload": { "duration_seconds": 3 },
  "max_retries": 0,
  "timeout_seconds": 10
}
```

- `duration_seconds` is required and must be an integer from 1 through 30.

### `flaky`

Fails through `fail_until_attempt`, then succeeds if another attempt is available.

```json
{
  "type": "flaky",
  "payload": {
    "fail_until_attempt": 2,
    "duration_seconds": 1
  },
  "max_retries": 2,
  "timeout_seconds": 10
}
```

- `fail_until_attempt` is required and must be an integer from 1 through 11.
- `duration_seconds` is optional and accepts integers from 0 through 30. Missing or zero duration uses one second.

### `always_fail`

Waits and then returns an intentional failure on every attempt.

```json
{
  "type": "always_fail",
  "payload": { "duration_seconds": 1 },
  "max_retries": 2,
  "timeout_seconds": 10
}
```

- `duration_seconds` is optional and accepts integers from 0 through 30. Missing or zero duration uses one second.

Top-level request fields are restricted to `type`, `payload`, `max_retries`, and `timeout_seconds`. `max_retries` defaults to zero and accepts 0–10. An omitted timeout uses `TASK_DEFAULT_TIMEOUT_SECONDS`, which defaults to 60 seconds.

## Quick start

### Requirements

- Docker with Docker Compose
- Node.js 20 or newer and npm
- Go 1.23 or newer only when running or testing the backend outside Docker

### 1. Clone and configure

```bash
git clone https://github.com/ChenchangWang1018/taskflow-distributed-scheduler.git
cd taskflow-distributed-scheduler
cp .env.example .env
```

The checked-in values are local-development defaults; do not put real credentials in `.env`.

### 2. Start the backend with multiple workers

```bash
docker compose up -d --build --scale worker=2 --scale recovery=2
docker compose ps
```

This starts PostgreSQL, Redis, the API, two workers, one scheduler, one monitor, and two recovery processes. PostgreSQL applies `migrations/*.sql` automatically when a new database volume is initialized.

The API is available at `http://localhost:8080`. Check it with:

```bash
curl http://localhost:8080/health
curl http://localhost:8080/api/stats
```

To publish the API on a different host port:

```bash
TASKFLOW_HOST_PORT=8081 docker compose up -d --build --scale worker=2 --scale recovery=2
```

### 3. Start the dashboard

```bash
cd frontend
npm install
cp .env.example .env
npm run dev
```

Open `http://localhost:5173`. The frontend uses `http://localhost:8080` unless `VITE_API_BASE_URL` specifies another API origin.

For the production build and local preview:

```bash
npm run build
npm run preview
```

Preview is served at `http://localhost:4173` by default. The Compose CORS defaults allow both the Vite development and preview origins.

### 4. Stop the stack

```bash
docker compose down
```

This preserves the named PostgreSQL and Redis volumes. Do not add `--volumes` unless you intentionally want to delete local data.

## Environment variables

The root `.env.example` documents application defaults. Compose supplies container-network values for PostgreSQL and Redis and reads the `${...}` tuning overrides shown in `docker-compose.yml`.

| Variable | Default | Purpose |
| --- | --- | --- |
| `API_PORT` | `8080` | API listen port when running the Go binary directly |
| `TASKFLOW_HOST_PORT` | `8080` | Host port published by Docker Compose |
| `DATABASE_URL` | required | PostgreSQL connection string; Compose supplies its internal service URL |
| `REDIS_ADDR` | `localhost:6379` | Redis address when running directly; Compose uses `redis:6379` |
| `REDIS_PASSWORD` | empty | Redis password |
| `REDIS_DB` | `0` | Non-negative Redis logical database |
| `TASK_QUEUE_NAME` | `taskflow:tasks` | Redis list name |
| `WORKER_CONCURRENCY` | `2` | Concurrent executions per worker; accepts 1–100 |
| `RETRY_BASE_DELAY_SECONDS` | `2` | Delay after the first failed attempt |
| `RETRY_MAX_DELAY_SECONDS` | `60` | Exponential-backoff cap; must be at least the base delay |
| `RETRY_POLL_INTERVAL_SECONDS` | `1` | Retry scheduler polling interval |
| `WORKER_HEARTBEAT_INTERVAL_SECONDS` | `5` | Worker heartbeat interval |
| `WORKER_OFFLINE_THRESHOLD_SECONDS` | `15` | Stale threshold; must be at least twice the heartbeat interval |
| `WORKER_MONITOR_POLL_INTERVAL_SECONDS` | `5` | Monitor polling interval |
| `TASK_RECOVERY_POLL_INTERVAL_SECONDS` | `5` | Abandoned-task recovery polling interval |
| `TASK_DEFAULT_TIMEOUT_SECONDS` | `60` | Per-attempt default; accepts 1–3600 |
| `TASK_CANCELLATION_POLL_INTERVAL_MS` | `500` | Running cancellation polling; accepts 100–10000 ms |
| `CORS_ALLOWED_ORIGINS` | local ports 3000, 5173, 4173 | Comma-separated exact HTTP/HTTPS origins |

`CORS_ALLOWED_ORIGINS` does not accept wildcards, paths, query strings, or fragments. Matching requests receive `Access-Control-Allow-Origin`; credentials are not enabled.

The frontend has one optional variable:

| Variable | Default | Purpose |
| --- | --- | --- |
| `VITE_API_BASE_URL` | `http://localhost:8080` | API origin used by browser requests |

## Creating a task

The primary workflow is the dashboard at `http://localhost:5173/tasks/new`. It provides editable Quick success, Long-running, Always fail, Retry then succeed, and Timeout demo presets.

API clients can submit the same request directly:

```bash
curl -i -X POST http://localhost:8080/api/tasks \
  -H 'Content-Type: application/json' \
  -d '{
    "type": "sleep",
    "payload": {"duration_seconds": 3},
    "max_retries": 1,
    "timeout_seconds": 10
  }'
```

The API returns HTTP `201 Created` with the persisted task in `PENDING` state and its generated UUID.

## API overview

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/health` | API health check |
| `POST` | `/api/tasks` | Validate, persist, and enqueue a task |
| `GET` | `/api/tasks` | Filter, sort, and paginate tasks |
| `GET` | `/api/tasks/{id}` | Retrieve Task Detail |
| `GET` | `/api/tasks/{id}/attempts` | Retrieve ordered execution-attempt history |
| `POST` | `/api/tasks/{id}/cancel` | Cancel queued work or request running cancellation |
| `GET` | `/api/workers` | Filter, sort, and paginate workers |
| `GET` | `/api/workers/{id}` | Retrieve worker metadata and running-task count |
| `GET` | `/api/stats` | Retrieve current task, worker, and recent outcome counts |

`GET /api/tasks` supports `status`, `type`, `worker_id`, `limit`, `offset`, `sort`, and `order`. `GET /api/workers` supports `status`, `limit`, `offset`, `sort`, and `order`. Limits accept 1–100, offsets are non-negative, and every database sort adds the UUID as a deterministic secondary key.

Immediate cancellation of `PENDING` or `RETRYING` work returns HTTP 200. A running cancellation request returns HTTP 202 until the worker acknowledges it. Terminal tasks return HTTP 409.

## Testing and verification

Backend checks:

```bash
gofmt -w .
go test ./...
go test -race ./...
go vet ./...
docker compose config
```

Frontend checks:

```bash
cd frontend
npm install
npm run lint
npm run build
npm test -- --run
```

The frontend test command resolves to Vitest through the existing `test` package script.

## Project structure

```text
.
├── cmd/                  # API, worker, scheduler, monitor, and recovery entry points
├── internal/
│   ├── config/           # Environment parsing and validation
│   ├── httpapi/          # HTTP routes, request validation, errors, and CORS
│   ├── monitor/          # Heartbeat-based offline detection
│   ├── queue/            # Redis queue adapter
│   ├── recovery/         # Abandoned-attempt recovery loop
│   ├── scheduler/        # Retry-ready scheduling loop
│   ├── store/            # PostgreSQL queries and guarded transitions
│   ├── task/             # Task contracts, validation, execution, and backoff
│   └── worker/           # Registration, heartbeat, concurrency, and execution lifecycle
├── migrations/           # Ordered PostgreSQL schema migrations
├── frontend/             # React operations dashboard
├── Dockerfile.*          # Per-service Go container builds
└── docker-compose.yml    # Local PostgreSQL, Redis, and application services
```

## Engineering highlights

### Atomic claim and attempt creation

Task claim is a PostgreSQL statement that updates only `PENDING` work owned by an `ACTIVE` worker candidate. It increments the attempt counter and inserts the matching `RUNNING` attempt in the same statement. A second worker cannot claim the same task after the first transition wins.

### Ownership-safe completion

Success, failure, timeout, and running cancellation verify the task status, worker UUID, current attempt number, attempt status, and—where applicable—the worker's `ACTIVE` state. Late results become stale completions instead of overwriting recovered, cancelled, or reassigned work.

### Retry scheduling

Failure calculates capped exponential backoff from the completed attempt and moves retryable work to `RETRYING`. Scheduler instances use `FOR UPDATE SKIP LOCKED` when selecting ready rows, allowing multiple processes without selecting the same retry simultaneously.

### Heartbeat and recovery lifecycle

Workers update only their own `ACTIVE` row. If a monitor marks that row `OFFLINE`, the heartbeat loop treats the lost lifecycle as terminal and stops accepting work rather than reactivating the record. Recovery instances lock abandoned tasks, close attempt history as `ABANDONED`, clear current ownership, and choose `RETRYING` or final `FAILED` state.

### Cooperative cancellation

Queued cancellation is an immediate database transition. Running cancellation persists a request that the owning worker polls for, then atomically closes both task and attempt as `CANCELLED`. This coordinates TaskFlow state but cannot reverse external effects already performed by task code.

### Polling-based dashboard

TanStack Query provides bounded polling, request cancellation signals, retained background data, retry limits, and targeted invalidation after mutations. Polling keeps the local architecture simple; the UI labels stale and disconnected states rather than pretending the data is current.

## Current limitations

- Redis `BLPOP` consumption has no acknowledgement or redelivery mechanism if a worker crashes after receiving an ID.
- PostgreSQL insertion and Redis enqueue are not transactional. A queue push failure can leave a `PENDING` task without queued work.
- The retry scheduler moves a row to `PENDING` before pushing to Redis; a failed push also requires operator reconciliation.
- Execution is at-least-once at the side-effect boundary. TaskFlow prevents duplicate claims but does not provide strict exactly-once effects.
- Cancellation and timeout are cooperative and cannot undo already-completed external side effects.
- Only the built-in demonstration executors are available; there is no plugin or arbitrary-code execution system.
- There is no authentication, authorization, multi-tenant isolation, rate limiting, or audit log.
- There are no cron, recurring, or future-scheduled tasks.
- The dashboard has no worker stop/restart/drain controls or historical worker-activity endpoint.
- Dashboard updates use polling rather than WebSocket or SSE.
- Docker Compose is intended for local development, not hardened production deployment.
- SQL migrations run automatically only when PostgreSQL initializes a new named volume; there is no runtime migration runner for existing deployments.

## Future improvements

- Authentication, RBAC, tenant isolation, rate limiting, and audit events
- Transactional outbox or queue reconciliation and acknowledged delivery
- Recurring scheduling, dead-letter tooling, and administrative worker controls
- OpenTelemetry traces, metrics export, alerting, and historical performance views
- WebSocket or SSE dashboard updates
- Production orchestration, secret management, migration automation, and deployment pipelines
