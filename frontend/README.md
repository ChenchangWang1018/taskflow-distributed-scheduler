# TaskFlow dashboard

Phase 4D-3 adds the complete task exploration workflow while preserving the responsive shell and live Overview. Users can filter and paginate tasks, inspect task metadata and payloads, review persisted attempt timelines, and cancel individual pending, retrying, or running tasks. Workers remains an intentional placeholder for a later phase.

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
- `/workers` — placeholder
- any other path — not-found page

The Overview requests `GET /api/stats` and recent tasks every three seconds, and the latest 100 workers every five seconds. The Tasks page polls every three seconds. Active task detail and attempt history poll every 1.5 seconds; terminal task polling stops. Prior values remain visible during background refresh.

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

Implemented: application shell, enhanced Overview, full Tasks page, URL-backed filtering/sorting/pagination, responsive task rows, Task Detail metadata, safe payload inspection, attempt timeline, copy feedback, and individual task cancellation.

Cancellation is immediate for `PENDING` and `RETRYING` tasks and cooperative for `RUNNING` tasks. It cannot guarantee reversal of external side effects already produced by an attempt.

Not implemented: task creation UI, the full worker page, bulk actions, WebSocket/SSE, authentication, or production deployment hardening.
