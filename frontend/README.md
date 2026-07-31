# TaskFlow dashboard

Phase 4D-2 deepens the TaskFlow Overview while preserving the responsive shell and design system established in Phase 4D-1. It includes typed API access, routing, backend connection state, and a live operations Overview powered by system statistics, recent tasks, and worker data. Tasks, task detail, and workers remain intentionally polished placeholders for later phases.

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
- `/tasks` — placeholder
- `/tasks/:taskId` — placeholder
- `/workers` — placeholder
- any other path — not-found page

The Overview requests `GET /api/stats` and recent tasks every three seconds, and the latest 100 workers every five seconds. Prior values remain visible during background refresh. If a refresh fails, retained data is explicitly marked stale while polling attempts to reconnect.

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

Implemented: application shell, semantic design tokens, responsive navigation, routing, enhanced Overview, task lifecycle visualization, compact worker fleet summary, recent task activity, 24-hour outcomes, deterministic operational notices, backend connection and refresh state, restrained motion, loading/error/empty states, and reduced-motion support.

Not implemented: the full task list, task detail and attempt timeline, cancellation controls, the full worker page, WebSocket/SSE, or authentication.
