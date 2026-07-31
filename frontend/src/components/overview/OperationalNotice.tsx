import { AlertTriangle, CircleCheck, CirclePause, OctagonAlert } from 'lucide-react'

import { cn } from '../../lib/cn'
import { getOperationalNotice } from '../../lib/health'
import type { SystemStatsResponse } from '../../types/api'

const appearances = {
  danger: { icon: OctagonAlert, className: 'border-red-400/20 bg-red-400/[.07] text-red-200' },
  warning: { icon: AlertTriangle, className: 'border-amber-400/20 bg-amber-400/[.07] text-amber-100' },
  neutral: { icon: CirclePause, className: 'border-slate-400/15 bg-slate-400/[.05] text-slate-200' },
  success: { icon: CircleCheck, className: 'border-emerald-400/20 bg-emerald-400/[.06] text-emerald-100' },
}

export function OperationalNotice({ stats }: { stats: SystemStatsResponse }) {
  const notice = getOperationalNotice(stats)
  const appearance = appearances[notice.tone]
  const Icon = appearance.icon

  return (
    <section aria-label="Operational notice" className={cn('flex items-start gap-3 rounded-xl border px-4 py-3', appearance.className)}>
      <Icon className="mt-0.5 size-4 shrink-0" aria-hidden />
      <div>
        <h3 className="text-sm font-medium">{notice.title}</h3>
        <p className="mt-0.5 text-xs opacity-75">{notice.message}</p>
      </div>
    </section>
  )
}
