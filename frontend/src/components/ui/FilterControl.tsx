import { ChevronsUpDown } from 'lucide-react'
import type { InputHTMLAttributes, SelectHTMLAttributes } from 'react'

import { cn } from '../../lib/cn'

const controlStyles = 'dashboard-filter-control h-10 w-full rounded-lg border border-white/[.09] bg-[var(--panel-raised)] px-3 text-sm text-[var(--text)] shadow-[inset_0_1px_0_rgb(255_255_255/.035),0_1px_2px_rgb(0_0_0/.2)] outline-none transition-[border-color,background-color,box-shadow] placeholder:text-slate-500 hover:border-white/[.16] hover:bg-[#191c27] focus:border-[var(--accent)] focus:bg-[#181b27] focus:shadow-[0_0_0_3px_var(--accent-soft),inset_0_1px_0_rgb(255_255_255/.04)]'

export function DashboardInput({ className, ...props }: InputHTMLAttributes<HTMLInputElement>) {
  return <input className={cn(controlStyles, className)} {...props} />
}

export function DashboardSelect({ className, children, ...props }: SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <span className="relative block min-w-0">
      <select className={cn(controlStyles, 'dashboard-filter-select cursor-pointer appearance-none pr-10', className)} {...props}>
        {children}
      </select>
      <ChevronsUpDown className="pointer-events-none absolute right-3 top-1/2 size-3.5 -translate-y-1/2 text-[var(--accent)]/80" aria-hidden />
    </span>
  )
}
