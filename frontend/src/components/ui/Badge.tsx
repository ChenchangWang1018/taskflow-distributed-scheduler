import { cva } from 'class-variance-authority'
import { cn } from '../../lib/cn'
import type { Status } from '../../types/api'

const styles = cva('inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-semibold', { variants: { tone: {
  blue: 'border-blue-400/20 bg-blue-400/10 text-blue-300', green: 'border-emerald-400/20 bg-emerald-400/10 text-emerald-300', amber: 'border-amber-400/20 bg-amber-400/10 text-amber-300', red: 'border-red-400/20 bg-red-400/10 text-red-300', violet: 'border-violet-400/20 bg-violet-400/10 text-violet-300', gray: 'border-slate-400/20 bg-slate-400/10 text-slate-300', orange: 'border-orange-400/20 bg-orange-400/10 text-orange-300' } } })
type Tone = 'blue' | 'green' | 'amber' | 'red' | 'violet' | 'gray' | 'orange'
const tones: Record<Status, Tone> = { PENDING: 'blue', RUNNING: 'blue', RETRYING: 'amber', SUCCEEDED: 'green', FAILED: 'red', CANCELLED: 'violet', ACTIVE: 'green', STOPPED: 'gray', OFFLINE: 'red', TIMED_OUT: 'orange', ABANDONED: 'violet' }
export function Badge({ status }: { status: Status }) { const pulse = status === 'RUNNING' || status === 'ACTIVE'; return <span className={styles({ tone: tones[status] })}><span aria-hidden className={cn('size-1.5 rounded-full bg-current', pulse && 'animate-pulse')} />{status}</span> }
