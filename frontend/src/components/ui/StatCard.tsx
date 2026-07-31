import type { LucideIcon } from 'lucide-react'
import { motion, useReducedMotion } from 'framer-motion'
import { Card } from './Card'
import { Skeleton } from './Skeleton'
export function StatCard({ title, value, description, icon: Icon, loading, active }: { title: string; value: string | number; description: string; icon: LucideIcon; loading?: boolean; active?: boolean }) {
  const reduced = useReducedMotion()
  return <Card className={active ? 'shadow-[var(--glow)]' : ''}><div className="flex items-start justify-between"><div><p className="text-sm text-[var(--text-muted)]">{title}</p>{loading ? <Skeleton className="mt-3 h-8 w-20" /> : <motion.p key={value} initial={reduced ? false : { opacity: .4, y: 3 }} animate={{ opacity: 1, y: 0 }} className="mt-2 text-3xl font-semibold tracking-tight">{value}</motion.p>}</div><span className="rounded-lg border border-[var(--border)] bg-[var(--panel-elevated)] p-2 text-[var(--accent)]"><Icon className="size-4" aria-hidden /></span></div><p className="mt-3 text-xs text-[var(--text-muted)]">{description}</p></Card>
}
