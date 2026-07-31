import { Activity, Layers3, Plus, RefreshCw, Server, ShieldCheck } from 'lucide-react'
import { motion, useReducedMotion } from 'framer-motion'
import { useMemo } from 'react'
import { Link } from 'react-router-dom'

import { useRecentTasks } from '../api/tasks'
import { useSystemStats } from '../api/stats'
import { useWorkersSummary } from '../api/workers'
import { OperationalNotice } from '../components/overview/OperationalNotice'
import { OverviewSkeleton } from '../components/overview/OverviewSkeleton'
import { RecentOutcomes } from '../components/overview/RecentOutcomes'
import { RecentTasks } from '../components/overview/RecentTasks'
import { TaskLifecycleChart } from '../components/overview/TaskLifecycleChart'
import { WorkerFleetSummary } from '../components/overview/WorkerFleetSummary'
import { ErrorState } from '../components/ui/ErrorState'
import { StatCard } from '../components/ui/StatCard'
import { calculateSuccessRate, formatDateTime } from '../lib/format'
import { getOperationalNotice } from '../lib/health'

export function OverviewPage() {
  const statsQuery = useSystemStats()
  const tasksQuery = useRecentTasks()
  const workersQuery = useWorkersSummary()
  const reduced = useReducedMotion()

  const initialLoading = !statsQuery.data && (statsQuery.isPending || tasksQuery.isPending || workersQuery.isPending)
  const unavailable = (!statsQuery.data && statsQuery.isError) || (!tasksQuery.data && tasksQuery.isError) || (!workersQuery.data && workersQuery.isError)
  const fetching = statsQuery.isFetching || tasksQuery.isFetching || workersQuery.isFetching
  const stale = statsQuery.isError || tasksQuery.isError || workersQuery.isError
  const stats = statsQuery.data
  const recentTasks = tasksQuery.data?.items ?? []
  const workers = useMemo(() => workersQuery.data?.items ?? [], [workersQuery.data?.items])
  const workerNames = useMemo(() => new Map(workers.map((worker) => [worker.id, worker.hostname])), [workers])

  const retry = () => {
    void Promise.all([statsQuery.refetch(), tasksQuery.refetch(), workersQuery.refetch()])
  }

  if (unavailable) {
    return <ErrorState error={statsQuery.error ?? tasksQuery.error ?? workersQuery.error ?? new Error('API unavailable')} retry={retry} />
  }

  if (initialLoading || !stats) {
    return <OverviewSkeleton />
  }

  const successRate = calculateSuccessRate(stats.tasks.succeeded, stats.tasks.failed, stats.tasks.cancelled)
  const health = getOperationalNotice(stats)

  return (
    <motion.div initial={reduced ? false : { opacity: 0 }} animate={{ opacity: 1 }} className="space-y-6">
      <section className="flex flex-col justify-between gap-4 lg:flex-row lg:items-end">
        <div>
          <div className="mb-2 flex flex-wrap items-center gap-3">
            <p className="text-xs font-semibold uppercase tracking-[.18em] text-[var(--accent)]">System pulse</p>
            <span className="flex items-center gap-1.5 text-xs text-[var(--text-muted)]" aria-live="polite">
              <RefreshCw className={`size-3 ${fetching ? 'animate-spin motion-reduce:animate-none' : ''}`} aria-hidden />
              {stale ? 'Showing stale data' : fetching ? 'Refreshing live data' : 'Live polling active'}
            </span>
          </div>
          <h2 className="text-2xl font-semibold tracking-tight sm:text-3xl">Distributed operations, at a glance.</h2>
          <p className="mt-2 max-w-2xl text-sm text-[var(--text-muted)]">Current task load, lifecycle state, and worker capacity from TaskFlow’s source of truth.</p>
        </div>
        <div className="flex flex-wrap items-center gap-4 lg:flex-col lg:items-end lg:text-right">
          <Link to="/tasks/new" className="inline-flex items-center gap-2 rounded-lg border border-[var(--accent)]/35 bg-[var(--accent-soft)] px-3 py-2 text-xs font-medium text-[var(--text)] transition hover:border-[var(--accent)]"><Plus className="size-3.5" aria-hidden />Create Task</Link>
          <div>
          <p className="text-sm font-medium">{health.title}</p>
          <p className="mt-1 text-xs text-[var(--text-muted)]" title={formatDateTime(stats.generated_at)}>Generated {formatDateTime(stats.generated_at)}</p>
          </div>
        </div>
      </section>

      {stale && (
        <div role="status" className="rounded-lg border border-amber-400/20 bg-amber-400/[.06] px-4 py-3 text-xs text-amber-100">
          Some requests failed. Existing values are retained and clearly marked stale while automatic polling reconnects.
        </div>
      )}

      <OperationalNotice stats={stats} />

      <section aria-label="Primary statistics" className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard title="Total tasks" value={stats.tasks.total} description={`${stats.tasks.pending} pending · ${stats.tasks.retrying} retrying`} icon={Layers3} />
        <StatCard title="Running" value={stats.tasks.running} description={`${recentTasks.filter((task) => task.status === 'RUNNING').length} among recent tasks`} icon={Activity} active={stats.tasks.running > 0} />
        <StatCard title="Success rate" value={`${successRate}%`} description="Succeeded ÷ terminal outcomes" icon={ShieldCheck} />
        <StatCard title="Active workers" value={stats.workers.active} description={`${stats.workers.total} registered · ${workers.reduce((sum, worker) => sum + worker.running_task_count, 0)} tasks running`} icon={Server} active={stats.workers.active > 0} />
      </section>

      <div className="grid min-w-0 gap-6 xl:grid-cols-[1.35fr_.85fr]">
        <TaskLifecycleChart tasks={stats.tasks} />
        <WorkerFleetSummary workers={workers} stats={stats.workers} />
      </div>

      <RecentTasks tasks={recentTasks} workerNames={workerNames} />
      <RecentOutcomes recent={stats.recent} />
    </motion.div>
  )
}
