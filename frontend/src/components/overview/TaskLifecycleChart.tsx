import { motion, useReducedMotion } from 'framer-motion'

import { safePercentage } from '../../lib/format'
import type { SystemStatsResponse, TaskStatus } from '../../types/api'
import { Badge } from '../ui/Badge'
import { Card } from '../ui/Card'

const states: Array<{ status: TaskStatus; key: keyof SystemStatsResponse['tasks']; color: string }> = [
  { status: 'PENDING', key: 'pending', color: '#64748b' },
  { status: 'RUNNING', key: 'running', color: '#60a5fa' },
  { status: 'RETRYING', key: 'retrying', color: '#f3ba63' },
  { status: 'SUCCEEDED', key: 'succeeded', color: '#46d59a' },
  { status: 'FAILED', key: 'failed', color: '#fb7185' },
  { status: 'CANCELLED', key: 'cancelled', color: '#a78bfa' },
]

export function TaskLifecycleChart({ tasks }: { tasks: SystemStatsResponse['tasks'] }) {
  const reduced = useReducedMotion()
  const populatedStates = states.filter(({ key }) => tasks[key] > 0)
  const summary = states.map(({ status, key }) => `${status.toLowerCase()} ${tasks[key]}`).join(', ')

  return (
    <Card className="min-w-0" whileHover={undefined}>
      <div className="flex flex-col justify-between gap-2 sm:flex-row sm:items-end">
        <div>
          <h3 className="font-medium">Task lifecycle</h3>
          <p className="mt-1 text-xs text-[var(--text-muted)]">Current distribution across persisted states</p>
        </div>
        <span className="font-mono text-xs text-[var(--text-muted)]">{tasks.total} total</span>
      </div>

      <div className="mt-6" role="img" aria-label={`Task lifecycle distribution: ${summary}`}>
        {populatedStates.length ? (
          <div className="flex h-3 overflow-hidden rounded-full bg-white/5">
            {populatedStates.map(({ status, key, color }) => (
              <motion.span
                key={status}
                title={`${status}: ${tasks[key]}`}
                initial={reduced ? false : { width: 0 }}
                animate={{ width: `${safePercentage(tasks[key], tasks.total)}%` }}
                transition={{ duration: reduced ? 0 : 0.35, ease: 'easeOut' }}
                style={{ backgroundColor: color }}
              />
            ))}
          </div>
        ) : (
          <div className="grid h-3 place-items-center rounded-full bg-white/5">
            <span className="h-1 w-16 rounded-full bg-white/10" />
          </div>
        )}
      </div>

      <div className="mt-6 grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {states.map(({ status, key }) => (
          <div key={status} className="flex items-center justify-between rounded-lg border border-[var(--border)] bg-white/[.018] px-3 py-3">
            <Badge status={status} />
            <span className="font-mono text-sm font-semibold tabular-nums">{tasks[key]}</span>
          </div>
        ))}
      </div>
    </Card>
  )
}
