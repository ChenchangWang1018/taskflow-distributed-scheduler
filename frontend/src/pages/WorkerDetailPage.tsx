import { ArrowLeft, Clipboard, RefreshCw, Server, Workflow } from 'lucide-react'
import { useCallback, useState } from 'react'
import { Link, useLocation, useParams } from 'react-router-dom'

import { useWorker, useWorkerWorkload } from '../api/workers'
import { Badge } from '../components/ui/Badge'
import { Card } from '../components/ui/Card'
import { ErrorState } from '../components/ui/ErrorState'
import { Skeleton } from '../components/ui/Skeleton'
import { Toast, type ToastMessage } from '../components/ui/Toast'
import { cn } from '../lib/cn'
import { formatDateTime, formatDuration, formatRelativeTime, formatTaskType } from '../lib/format'
import { shortenUUID } from '../lib/tasks'
import { formatWorkerRuntime, getWorkerHealth } from '../lib/workers'

export function WorkerDetailPage() {
  const { workerId = '' } = useParams()
  const location = useLocation()
  const backTo = (location.state as { from?: string } | null)?.from ?? '/workers'
  const backLabel = backTo.startsWith('/tasks/') ? 'Back to task' : 'Back to workers'
  const query = useWorker(workerId)
  const worker = query.data
  const active = worker?.status === 'ACTIVE'
  const workload = useWorkerWorkload(workerId, active)
  const [toast, setToast] = useState<ToastMessage | null>(null)
  const closeToast = useCallback(() => setToast(null), [])
  const copy = async () => { try { await navigator.clipboard.writeText(workerId); setToast({ tone: 'success', text: 'Worker ID copied.' }) } catch { setToast({ tone: 'error', text: 'Unable to copy Worker ID.' }) } }
  if ((query.isPending || workload.isPending) && !worker) return <DetailSkeleton />
  if (!worker) return <ErrorState error={query.error ?? new Error('Worker unavailable')} retry={() => void query.refetch()} />
  const health = getWorkerHealth(worker)
  const tasks = workload.data?.items ?? []
  const refreshing = query.isFetching || workload.isFetching
  return <div className="space-y-6">
    <header className="flex flex-col justify-between gap-4 lg:flex-row lg:items-end"><div className="min-w-0"><Link to={backTo} className="inline-flex items-center gap-1.5 rounded text-xs text-[var(--text-muted)] hover:text-white focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-[var(--accent)]"><ArrowLeft className="size-3.5" aria-hidden />{backLabel}</Link><div className="mt-4 flex flex-wrap items-center gap-3"><h2 className="break-all text-2xl font-semibold tracking-tight sm:text-3xl">{worker.hostname}</h2><Badge status={worker.status} /></div><div className="mt-2 flex items-center gap-2"><span className="font-mono text-xs text-[var(--text-muted)]" title={worker.id}>{shortenUUID(worker.id)}</span><button onClick={() => void copy()} aria-label="Copy full Worker ID" className="rounded p-1 text-[var(--text-muted)] hover:text-white focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--accent)]"><Clipboard className="size-3.5" aria-hidden /></button></div></div><span className="flex items-center gap-1.5 text-xs text-[var(--text-muted)]" aria-live="polite"><RefreshCw className={`size-3 ${refreshing ? 'animate-spin motion-reduce:animate-none' : ''}`} aria-hidden />{refreshing ? 'Refreshing' : active ? 'Live polling active' : 'Lifecycle state is terminal'}</span></header>
    {(query.isError || workload.isError) && (query.data || workload.data) && <p role="status" className="rounded-lg border border-amber-400/20 bg-amber-400/[.06] px-4 py-3 text-xs text-amber-100">The latest refresh failed. Existing Worker data is retained while polling reconnects.</p>}
    <section aria-label="Worker health" className={cn('flex items-start gap-3 rounded-xl border p-4', health.tone === 'success' && 'border-emerald-400/20 bg-emerald-400/[.06] text-emerald-100', health.tone === 'warning' && 'border-amber-400/20 bg-amber-400/[.06] text-amber-100', health.tone === 'neutral' && 'border-slate-400/20 bg-slate-400/[.05] text-slate-200')}><Server className="mt-0.5 size-5 shrink-0" aria-hidden /><div><h3 className="text-sm font-medium">{health.title}</h3><p className="mt-1 text-xs opacity-75">{health.message}</p></div></section>
    <Card whileHover={undefined}><h3 className="font-medium">Worker metadata</h3><dl className="mt-5 grid gap-x-6 gap-y-5 sm:grid-cols-2 lg:grid-cols-4"><Meta label="Status" value={worker.status} /><Meta label="Running tasks" value={String(worker.running_task_count)} /><Meta label="Last heartbeat" value={formatDateTime(worker.last_seen)} /><Meta label="Heartbeat freshness" value={`Seen ${formatRelativeTime(worker.last_seen)}`} /><Meta label="Started" value={formatDateTime(worker.started_at)} /><Meta label="Registered" value={formatDateTime(worker.created_at)} /><Meta label={active ? 'Current uptime' : 'Observed runtime'} value={formatWorkerRuntime(worker.started_at, active ? null : worker.last_seen)} /></dl></Card>
    <Card whileHover={undefined}><div><h3 className="font-medium">Current workload</h3><p className="mt-1 text-xs text-[var(--text-muted)]">Tasks currently owned by this Worker in RUNNING state</p></div>{workload.isError && !workload.data ? <div className="mt-5"><ErrorState error={workload.error} retry={() => void workload.refetch()} /></div> : tasks.length ? <div className="mt-5 space-y-2">{tasks.map((task) => <Link key={task.id} to={`/tasks/${task.id}`} state={{ from: `/workers/${worker.id}` }} className="grid gap-3 rounded-lg border border-[var(--border)] bg-white/[.018] p-4 transition hover:border-[var(--border-strong)] hover:bg-white/[.035] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--accent)] sm:grid-cols-[minmax(0,1fr)_auto_auto] sm:items-center"><div className="min-w-0"><p className="text-sm font-medium">{formatTaskType(task.type)}</p><p className="mt-1 font-mono text-xs text-[var(--text-muted)]" title={task.id}>{shortenUUID(task.id)}</p></div><div className="text-xs text-[var(--text-muted)]"><p>Attempt {task.attempt_count}/{task.max_retries + 1}</p><p className="mt-1">Started {formatRelativeTime(task.started_at)}</p></div><div className="flex items-center gap-3"><Badge status={task.status} /><span className="text-xs text-[var(--text-muted)]">{formatDuration(task.started_at, null)}</span></div></Link>)}</div> : <div className="mt-5 grid min-h-40 place-items-center rounded-lg border border-dashed border-[var(--border)] text-center"><div><Workflow className="mx-auto size-6 text-[var(--text-muted)]" aria-hidden /><p className="mt-3 text-sm font-medium">{active ? 'Worker is idle' : 'No current workload'}</p><p className="mt-1 text-xs text-[var(--text-muted)]">{active ? 'No RUNNING tasks are currently assigned.' : 'Terminal Worker states do not accept new tasks.'}</p></div></div>}</Card>
    <p className="text-xs text-[var(--text-muted)]">Historical Worker assignment activity is not available from the current API.</p>
    <Toast message={toast} onClose={closeToast} />
  </div>
}
function Meta({ label, value }: { label: string; value: string }) { return <div className="min-w-0"><dt className="text-xs text-[var(--text-muted)]">{label}</dt><dd className="mt-1 break-words text-sm">{value}</dd></div> }
function DetailSkeleton() { return <div aria-label="Loading Worker detail" className="space-y-6"><Skeleton className="h-24" /><Skeleton className="h-20" /><Skeleton className="h-64" /><Skeleton className="h-56" /></div> }
