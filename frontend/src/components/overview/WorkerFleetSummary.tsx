import { ArrowUpRight, Server } from 'lucide-react'
import { motion, useReducedMotion } from 'framer-motion'
import { Link } from 'react-router-dom'

import { formatRelativeTime } from '../../lib/format'
import type { SystemStatsResponse, Worker } from '../../types/api'
import { Badge } from '../ui/Badge'
import { Card } from '../ui/Card'

export function WorkerFleetSummary({ workers, stats }: { workers: Worker[]; stats: SystemStatsResponse['workers'] }) {
  const reduced = useReducedMotion()
  const visible = workers.slice(0, 5)
  const runningTasks = workers.reduce((total, worker) => total + worker.running_task_count, 0)

  return (
    <Card className="min-w-0" whileHover={undefined}>
      <div className="flex items-start justify-between gap-4">
        <div>
          <h3 className="font-medium">Worker fleet</h3>
          <p className="mt-1 text-xs text-[var(--text-muted)]">{stats.total} registered · {runningTasks} running tasks</p>
        </div>
        <Link to="/workers" className="flex items-center gap-1 text-xs font-medium text-[var(--accent)] hover:text-white">
          View fleet <ArrowUpRight className="size-3.5" aria-hidden />
        </Link>
      </div>

      {visible.length ? (
        <div className="mt-5 space-y-2">
          {visible.map((worker) => (
            <motion.div
              layout={!reduced}
              key={worker.id}
              className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-3 rounded-lg border border-[var(--border)] bg-white/[.018] px-3 py-3"
            >
              <div className="min-w-0">
                <div className="flex items-center gap-2">
                  <span className="truncate text-sm font-medium">{worker.hostname}</span>
                  <Badge status={worker.status} />
                </div>
                <p className="mt-1 text-xs text-[var(--text-muted)]">Seen {formatRelativeTime(worker.last_seen)}</p>
              </div>
              <div className="text-right">
                <p className="font-mono text-sm font-semibold tabular-nums">{worker.running_task_count}</p>
                <p className="text-[10px] uppercase tracking-wide text-[var(--text-muted)]">running</p>
              </div>
            </motion.div>
          ))}
        </div>
      ) : (
        <div className="mt-5 grid min-h-44 place-items-center rounded-lg border border-dashed border-[var(--border)] bg-white/[.012] text-center">
          <div>
            <Server className="mx-auto size-6 text-[var(--text-muted)]" aria-hidden />
            <p className="mt-3 text-sm font-medium">No workers registered</p>
            <p className="mt-1 text-xs text-[var(--text-muted)]">Start a worker to build the execution fleet.</p>
          </div>
        </div>
      )}
    </Card>
  )
}
