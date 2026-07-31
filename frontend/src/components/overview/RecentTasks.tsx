import { ArrowUpRight, ListChecks } from 'lucide-react'
import { AnimatePresence, motion, useReducedMotion } from 'framer-motion'
import { Link } from 'react-router-dom'

import { formatDuration, formatRelativeTime, formatTaskType } from '../../lib/format'
import type { Task } from '../../types/api'
import { Badge } from '../ui/Badge'
import { Card } from '../ui/Card'

export function RecentTasks({ tasks, workerNames }: { tasks: Task[]; workerNames: Map<string, string> }) {
  const reduced = useReducedMotion()

  return (
    <Card whileHover={undefined}>
      <div className="flex items-start justify-between gap-4">
        <div>
          <h3 className="font-medium">Recent task activity</h3>
          <p className="mt-1 text-xs text-[var(--text-muted)]">Latest persisted tasks by creation time</p>
        </div>
        <Link to="/tasks" className="flex items-center gap-1 text-xs font-medium text-[var(--accent)] hover:text-white">
          View tasks <ArrowUpRight className="size-3.5" aria-hidden />
        </Link>
      </div>

      {tasks.length ? (
        <div className="mt-5 space-y-2">
          <AnimatePresence initial={false}>
            {tasks.map((task) => (
              <motion.div key={task.id} layout={!reduced} initial={reduced ? false : { opacity: 0, y: -4 }} animate={{ opacity: 1, y: 0 }}>
                <Link
                  to={`/tasks/${task.id}`}
                  state={{ from: '/' }}
                  aria-label={`View ${task.type} task ${task.id}`}
                  className="grid gap-3 rounded-lg border border-[var(--border)] bg-white/[.018] p-3 transition hover:border-[var(--border-strong)] hover:bg-white/[.035] sm:grid-cols-[minmax(0,1.2fr)_auto_minmax(7rem,.7fr)_auto] sm:items-center"
                >
                  <div className="min-w-0">
                    <p className="truncate text-sm font-medium">{formatTaskType(task.type)}</p>
                    <p className="mt-1 truncate font-mono text-[11px] text-[var(--text-muted)]">{task.id}</p>
                  </div>
                  <Badge status={task.status} />
                  <div className="text-xs text-[var(--text-muted)]">
                    <p>{formatRelativeTime(task.created_at)}</p>
                    <p className="mt-1">{task.started_at ? formatDuration(task.started_at, task.completed_at) : 'Awaiting execution'}</p>
                  </div>
                  <div className="text-left text-xs sm:text-right">
                    <p className="text-[var(--text)]">Attempt {task.attempt_count}/{task.max_retries + 1}</p>
                    {task.worker_id && workerNames.get(task.worker_id) && <p className="mt-1 max-w-28 truncate text-[var(--text-muted)]">{workerNames.get(task.worker_id)}</p>}
                  </div>
                </Link>
              </motion.div>
            ))}
          </AnimatePresence>
        </div>
      ) : (
        <div className="mt-5 grid min-h-40 place-items-center rounded-lg border border-dashed border-[var(--border)] bg-white/[.012] text-center">
          <div>
            <ListChecks className="mx-auto size-6 text-[var(--text-muted)]" aria-hidden />
            <p className="mt-3 text-sm font-medium">No task activity yet</p>
            <p className="mt-1 text-xs text-[var(--text-muted)]">New tasks will appear here as they are submitted.</p>
          </div>
        </div>
      )}
    </Card>
  )
}
