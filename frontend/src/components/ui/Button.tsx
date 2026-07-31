import type { ButtonHTMLAttributes } from 'react'
import { cn } from '../../lib/cn'
export function Button({ className, ...props }: ButtonHTMLAttributes<HTMLButtonElement>) { return <button className={cn('inline-flex items-center justify-center gap-2 rounded-lg border border-[var(--border)] bg-[var(--panel-raised)] px-3 py-2 text-sm font-medium text-[var(--text)] transition hover:border-[var(--accent)] hover:bg-[var(--panel)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--accent)] disabled:cursor-not-allowed disabled:opacity-50', className)} {...props} /> }
