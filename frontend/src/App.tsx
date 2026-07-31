import { lazy, Suspense } from 'react'
import { Route, Routes } from 'react-router-dom'

import { AppShell } from './components/layout/AppShell'
import { NotFoundPage } from './pages/NotFoundPage'
import { OverviewPage } from './pages/OverviewPage'
import { TaskDetailPage } from './pages/TaskDetailPage'
import { TasksPage } from './pages/TasksPage'
import { WorkersPage } from './pages/WorkersPage'
import { WorkerDetailPage } from './pages/WorkerDetailPage'

const CreateTaskPage = lazy(() => import('./pages/CreateTaskPage'))

export function App() {
  return (
    <Routes>
      <Route element={<AppShell />}>
        <Route index element={<OverviewPage />} />
        <Route path="tasks" element={<TasksPage />} />
        <Route path="tasks/new" element={<Suspense fallback={<div aria-label="Loading task creation" className="min-h-80 animate-pulse rounded-xl border border-[var(--border)] bg-[var(--panel)] motion-reduce:animate-none" />}><CreateTaskPage /></Suspense>} />
        <Route path="tasks/:taskId" element={<TaskDetailPage />} />
        <Route path="workers" element={<WorkersPage />} />
        <Route path="workers/:workerId" element={<WorkerDetailPage />} />
        <Route path="*" element={<NotFoundPage />} />
      </Route>
    </Routes>
  )
}
