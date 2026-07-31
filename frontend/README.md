# TaskFlow dashboard

Phase 4D-1 establishes the TaskFlow frontend shell and design system. It includes a responsive navigation layout, typed API access, routing, backend connection state, and a live statistics Overview. Tasks, task detail, and workers are intentionally polished placeholders for later phases.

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

The Overview requests `GET /api/stats` every three seconds. Initial loading, background refresh, safe API errors, retry, empty data, and connection recovery are represented separately.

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

Implemented: application shell, semantic design tokens, responsive navigation, routing, stats-powered Overview, backend connection state, restrained motion, loading/error/empty states, and reduced-motion support.

Not implemented: the full task list, task detail and attempt timeline, cancellation controls, the full worker page, WebSocket/SSE, or authentication.
