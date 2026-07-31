# TaskFlow dashboard

The TaskFlow dashboard is a responsive operations console for the distributed scheduler. It provides live system health, task creation and exploration, persisted attempt timelines, cancellation controls, worker fleet visibility, and task/worker cross-navigation.

See the [root README](../README.md) for backend architecture, lifecycle semantics, Docker Compose startup, environment variables, API endpoints, and system limitations.

## Stack

- React 19 and TypeScript
- Vite 7
- Tailwind CSS 4
- React Router
- TanStack Query
- Framer Motion
- Lucide React
- Vitest and React Testing Library

## Development

Requirements: Node.js 20 or newer, npm, and a running TaskFlow API.

From the repository root, start the backend first:

```bash
docker compose up -d --build --scale worker=2 --scale recovery=2
```

Then start the frontend:

```bash
cd frontend
npm install
cp .env.example .env
npm run dev
```

Open `http://localhost:5173`.

The `.env` file is optional for the standard local stack. Its only setting is:

```text
VITE_API_BASE_URL=http://localhost:8080
```

`VITE_API_BASE_URL` is read at build time and has trailing slashes removed by the API client.

## Routes

| Route | View |
| --- | --- |
| `/` | Overview statistics, task lifecycle, worker fleet, recent tasks, outcomes, and operational notices |
| `/tasks` | URL-synchronized task filters, sorting, offset pagination, and responsive task rows/cards |
| `/tasks/new` | Lazy-loaded creation form with five presets, JSON editing, validation, and submission |
| `/tasks/:taskId` | Task metadata, payload, attempt history, ownership, copy actions, and cancellation |
| `/workers` | URL-synchronized worker filters, sorting, pagination, heartbeat freshness, and running counts |
| `/workers/:workerId` | Worker health, metadata, current workload, and Task Detail navigation |
| any unmatched path | Not-found view |

The Tasks sidebar item remains active for list, creation, and detail routes. The Workers item remains active for list and detail routes.

## Data fetching and polling

TanStack Query keys are grouped by resource and include normalized filter objects or stable entity IDs. Requests receive `AbortSignal` where the query API supports it, and query retries are deliberately bounded.

| Data | Refresh behavior |
| --- | --- |
| Global connection statistics | 3 seconds |
| Overview statistics and recent tasks | 3 seconds |
| Overview worker summary | 5 seconds |
| Tasks list | 3 seconds; previous page retained during background refresh |
| Active Task Detail and attempts | 1.5 seconds |
| Terminal Task Detail and attempts | Polling stops |
| Workers list and summary | 5 seconds; previous page retained during background refresh |
| Active Worker Detail and workload | 2.5 seconds |
| `STOPPED` or `OFFLINE` Worker Detail | Polling stops after initial load |

The top bar derives `Connected`, `Refreshing`, or `Disconnected` state from the statistics query. Pages retain and label stale data after a background failure instead of flashing back to a full-page loader.

Task creation caches the actual HTTP 201 response and invalidates task lists, recent tasks, and system statistics. Cancellation invalidates Task Detail, attempts, collections, recent tasks, and statistics.

## Task creation

The creation page restricts task types to the three backend executors: `sleep`, `flaky`, and `always_fail`. Presets populate the form but never submit automatically:

- Quick success
- Long-running
- Always fail
- Retry then succeed
- Timeout demo

The payload editor accepts a JSON object, preserves additional fields, provides format/reset/copy actions, and performs the same known field/range checks as the backend. Numeric fields enforce retry and per-attempt timeout limits. Invalid submission focuses the first affected field; network and backend errors preserve all entered content.

Successful creation navigates to `/tasks/:taskId` with accessible toast feedback. Task Detail immediately begins active-state polling using the real backend-generated UUID.

## Connection and CORS behavior

Browser requests use the configured API origin and never use wildcard credentials. The standard Compose environment permits these exact frontend origins:

- `http://localhost:5173` for Vite development
- `http://localhost:4173` for Vite preview
- `http://localhost:3000` for an alternate local client

If the frontend runs on another origin, add that exact origin to the backend's `CORS_ALLOWED_ORIGINS` before starting the API.

Network failures are converted to safe `ApiError` values. Structured backend errors retain their code, message, and optional details; legacy string errors from older endpoints remain readable. Raw stack traces and internal database errors are not rendered.

## Commands

```bash
# Development server on http://localhost:5173
npm run dev

# Type-check and create the production build
npm run build

# Serve dist/ on http://localhost:4173
npm run preview

# ESLint
npm run lint

# Vitest and React Testing Library
npm test -- --run
```

The Task Creation route is code-split into its own production bundle. `dist/`, `node_modules/`, local environment files, and TypeScript build metadata are ignored.

## Frontend structure

```text
frontend/src/
├── api/                 # Typed API client, query options, keys, and mutations
├── components/
│   ├── layout/          # App shell, sidebar, and connection top bar
│   ├── overview/        # Lifecycle, fleet, recent activity, and notices
│   ├── tasks/           # Attempt timeline
│   └── ui/              # Shared controls, cards, badges, dialogs, states, and toast
├── lib/                 # Formatting, health, task/worker, and creation validation helpers
├── pages/               # Overview, Tasks, Task Creation/Detail, and Worker list/detail
├── test/                # Shared test setup
├── types/               # Backend response and request contracts
├── App.tsx              # Route configuration
└── main.tsx             # Query client and browser bootstrap
```

Tests are colocated with API modules, utilities, components, and pages. They cover routing, query invalidation, filtering, pagination, error/loading/empty states, creation validation and presets, cancellation behavior, attempt rendering, worker health, and cross-navigation.

## Frontend constraints

- Updates use polling rather than WebSocket or SSE.
- There is no authentication, RBAC, or tenant-aware UI.
- Worker views are observational; stop, restart, drain, and delete controls are not exposed.
- Worker history is not fabricated because the backend has no worker-activity endpoint.
- Task submission supports only backend-implemented executor types.
- The Vite build and preview configuration is for local verification, not hardened production hosting.
