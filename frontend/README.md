# TaskFlow dashboard

Phase 4D-4 completes the fleet-observability workflow while preserving the live Overview and task operations. Users can filter and paginate Workers, inspect heartbeat freshness and lifecycle metadata, and navigate from a Worker's current RUNNING tasks to Task Detail.

## Development

Requirements: Node.js 20 or newer and the TaskFlow backend.

```bash
npm install
cp .env.example .env
npm run dev
```

The optional local `.env` should contain:

```text
VITE_API_BASE_URL=http://localhost:8080
```

The default is already `http://localhost:8080`, so no `.env` is required for the standard Docker Compose backend. Vite serves the dashboard at `http://localhost:5173`.

Available routes:

- `/` — live system Overview
- `/tasks` — live task explorer with URL-synchronized filters, sorting, and pagination
- `/tasks/:taskId` — task metadata, payload, attempt timeline, and cancellation
- `/workers` — live fleet explorer with URL-synchronized filtering, sorting, and pagination
- `/workers/:workerId` — Worker health, metadata, and current workload
- any other path — not-found page

The Overview requests `GET /api/stats` and recent tasks every three seconds, and the latest 100 workers every five seconds. The Tasks page polls every three seconds. Active task detail and attempt history poll every 1.5 seconds. The Workers list polls every five seconds; ACTIVE Worker metadata and current workload poll every 2.5 seconds. Terminal task and Worker detail polling stops. Prior values remain visible during background refresh.

## Commands

```bash
npm run dev
npm run build
npm run preview
npm run lint
npm test
```

The stack is React, TypeScript, Vite, Tailwind CSS, React Router, TanStack Query, Framer Motion, and Lucide React.

## Current scope

Implemented: application shell, enhanced Overview, full Tasks and Workers explorers, URL-backed filtering/sorting/pagination, Task and Worker Detail, payload inspection, attempt timeline, heartbeat freshness, Worker health summaries, current Worker workload, copy feedback, cross-navigation, and individual task cancellation.

Cancellation is immediate for `PENDING` and `RETRYING` tasks and cooperative for `RUNNING` tasks. It cannot guarantee reversal of external side effects already produced by an attempt.

Worker views are observational only. Restart, stop, drain, delete, and historical Worker activity are not exposed.

Not implemented: task creation UI, bulk actions, WebSocket/SSE, authentication, or production deployment hardening.
