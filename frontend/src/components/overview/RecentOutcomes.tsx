import { CheckCircle2, Clock3, XCircle } from 'lucide-react'

import { safePercentage } from '../../lib/format'
import type { SystemStatsResponse } from '../../types/api'
import { Card } from '../ui/Card'

export function RecentOutcomes({ recent }: { recent: SystemStatsResponse['recent'] }) {
  const total = recent.succeeded_last_24h + recent.failed_last_24h
  const successPercentage = safePercentage(recent.succeeded_last_24h, total)

  return (
    <Card whileHover={undefined}>
      <div className="flex items-start gap-3">
        <span className="rounded-lg bg-[var(--accent-soft)] p-2 text-[var(--accent)]"><Clock3 className="size-4" aria-hidden /></span>
        <div>
          <h3 className="font-medium">Last 24 hours</h3>
          <p className="text-xs text-[var(--text-muted)]">Terminal outcomes only</p>
        </div>
      </div>
      <div className="mt-5 grid gap-3 sm:grid-cols-2">
        <Outcome icon={CheckCircle2} label="Succeeded" value={recent.succeeded_last_24h} tone="text-emerald-300" />
        <Outcome icon={XCircle} label="Failed" value={recent.failed_last_24h} tone="text-red-300" />
      </div>
      <div className="mt-4">
        <div className="mb-2 flex justify-between text-xs text-[var(--text-muted)]">
          <span>Success balance</span><span>{total ? `${Math.round(successPercentage)}%` : 'No outcomes'}</span>
        </div>
        <div className="h-1.5 overflow-hidden rounded-full bg-red-400/20" aria-label={total ? `${Math.round(successPercentage)} percent of terminal outcomes succeeded` : 'No terminal outcomes in the last 24 hours'}>
          <div className="h-full rounded-full bg-emerald-400 transition-[width] motion-reduce:transition-none" style={{ width: `${successPercentage}%` }} />
        </div>
      </div>
    </Card>
  )
}

function Outcome({ icon: Icon, label, value, tone }: { icon: typeof CheckCircle2; label: string; value: number; tone: string }) {
  return (
    <div className="flex items-center gap-3 rounded-lg border border-[var(--border)] bg-white/[.018] p-4">
      <Icon className={`size-5 ${tone}`} aria-hidden />
      <div><p className="text-2xl font-semibold tabular-nums">{value}</p><p className="text-xs text-[var(--text-muted)]">{label}</p></div>
    </div>
  )
}
