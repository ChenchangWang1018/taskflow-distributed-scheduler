import { Activity, ChevronLeft, ChevronRight, FilterX, RefreshCw, Server, ServerOff, Square, Workflow } from 'lucide-react'
import { useMemo } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'

import { useSystemStats } from '../api/stats'
import { useWorkers, useWorkersSummary, type WorkerListParams, type WorkerOrder, type WorkerSort } from '../api/workers'
import { Badge } from '../components/ui/Badge'
import { Button } from '../components/ui/Button'
import { ErrorState } from '../components/ui/ErrorState'
import { DashboardSelect } from '../components/ui/FilterControl'
import { Skeleton } from '../components/ui/Skeleton'
import { StatCard } from '../components/ui/StatCard'
import { formatDateTime, formatRelativeTime } from '../lib/format'
import { pageOffset, shortenUUID } from '../lib/tasks'
import { formatWorkerRuntime, workerStatuses } from '../lib/workers'
import type { Worker, WorkerStatus } from '../types/api'

const limits = [10, 20, 50]
const sorts: WorkerSort[] = ['last_seen', 'started_at', 'created_at', 'hostname', 'status']

export function WorkersPage() {
  const [search, setSearch] = useSearchParams()
  const navigate = useNavigate()
  const rawStatus = search.get('status'), rawSort = search.get('sort'), rawOrder = search.get('order')
  const rawLimit = Number(search.get('limit')), rawPage = Number(search.get('page'))
  const invalid = Boolean((rawStatus && !workerStatuses.includes(rawStatus as WorkerStatus)) || (rawSort && !sorts.includes(rawSort as WorkerSort)) || (rawOrder && !['asc', 'desc'].includes(rawOrder)) || (search.has('limit') && !limits.includes(rawLimit)) || (search.has('page') && (!Number.isInteger(rawPage) || rawPage < 1)))
  const status = workerStatuses.includes(rawStatus as WorkerStatus) ? rawStatus as WorkerStatus : undefined
  const sort = sorts.includes(rawSort as WorkerSort) ? rawSort as WorkerSort : 'last_seen'
  const order: WorkerOrder = rawOrder === 'asc' ? 'asc' : 'desc'
  const limit = limits.includes(rawLimit) ? rawLimit : 20
  const page = Number.isInteger(rawPage) && rawPage > 0 ? rawPage : 1
  const params = useMemo<WorkerListParams>(() => ({ status, limit, offset: pageOffset(page, limit), sort, order }), [status, limit, page, sort, order])
  const query = useWorkers(params), summary = useWorkersSummary(), stats = useSystemStats()
  const data = query.data, total = data?.pagination.total ?? 0, pages = Math.max(1, Math.ceil(total / limit))
  const fleet = summary.data?.items ?? []
  const counts = stats.data?.workers ?? { total: summary.data?.pagination.total ?? 0, active: fleet.filter((w) => w.status === 'ACTIVE').length, stopped: fleet.filter((w) => w.status === 'STOPPED').length, offline: fleet.filter((w) => w.status === 'OFFLINE').length }
  const running = fleet.reduce((sum, worker) => sum + worker.running_task_count, 0)
  function update(values: Record<string, string | null>) { setSearch((current) => { const next = new URLSearchParams(current); for (const [key, value] of Object.entries(values)) { if (value) next.set(key, value); else next.delete(key) } return next }) }
  const reset = () => setSearch({})
  if (query.isError && !data) return <ErrorState error={query.error} retry={() => void query.refetch()} />
  return <div className="space-y-6">
    <header className="flex flex-col justify-between gap-3 sm:flex-row sm:items-end"><div><p className="text-xs font-semibold uppercase tracking-[.18em] text-[var(--accent)]">Fleet operations</p><h2 className="mt-2 text-2xl font-semibold tracking-tight sm:text-3xl">Workers</h2><p className="mt-2 text-sm text-[var(--text-muted)]">Inspect registration state, heartbeat freshness, and current execution load.</p></div><div className="flex items-center gap-2 text-xs text-[var(--text-muted)]"><RefreshCw className={`size-3 ${query.isFetching ? 'animate-spin motion-reduce:animate-none' : ''}`} aria-hidden /><span aria-live="polite">{query.isFetching ? 'Refreshing fleet' : `${counts.total} registered`}</span></div></header>
    <section aria-label="Fleet summary" className="grid gap-4 sm:grid-cols-2 xl:grid-cols-5"><StatCard title="Total workers" value={counts.total} description="Registered identities" icon={Server} /><StatCard title="Active" value={counts.active} description="Reporting workers" icon={Activity} active={counts.active > 0} /><StatCard title="Stopped" value={counts.stopped} description="Graceful shutdowns" icon={Square} /><StatCard title="Offline" value={counts.offline} description="Monitor-marked stale" icon={ServerOff} /><StatCard title="Running tasks" value={running} description="Across listed fleet" icon={Workflow} active={running > 0} /></section>
    {invalid && <p role="status" className="rounded-lg border border-amber-400/20 bg-amber-400/[.06] px-4 py-3 text-xs text-amber-100">Some URL filters were invalid and safe defaults are being used.</p>}
    {query.isError && data && <p role="status" className="rounded-lg border border-amber-400/20 bg-amber-400/[.06] px-4 py-3 text-xs text-amber-100">The latest refresh failed. Existing worker rows are retained while polling reconnects.</p>}
    <section aria-label="Worker filters" className="grid gap-3 rounded-xl border border-[var(--border)] bg-[var(--panel)] p-4 sm:grid-cols-2 xl:grid-cols-[1.2fr_1.2fr_1fr_.8fr_auto]">
      <Field label="Status"><DashboardSelect value={status ?? ''} onChange={(e) => update({ status: e.target.value || null, page: null })}><option value="">All statuses</option>{workerStatuses.map((value) => <option key={value}>{value}</option>)}</DashboardSelect></Field>
      <Field label="Sort by"><DashboardSelect value={sort} onChange={(e) => update({ sort: e.target.value === 'last_seen' ? null : e.target.value, page: null })}>{sorts.map((value) => <option key={value} value={value}>{value.replaceAll('_', ' ')}</option>)}</DashboardSelect></Field>
      <Field label="Order"><DashboardSelect value={order} onChange={(e) => update({ order: e.target.value === 'desc' ? null : e.target.value, page: null })}><option value="desc">Descending</option><option value="asc">Ascending</option></DashboardSelect></Field>
      <Field label="Page size"><DashboardSelect value={limit} onChange={(e) => update({ limit: e.target.value === '20' ? null : e.target.value, page: null })}>{limits.map((value) => <option key={value}>{value}</option>)}</DashboardSelect></Field>
      <Button onClick={reset} className="h-10 self-end"><FilterX className="size-4 text-[var(--accent)]" aria-hidden />Reset</Button>
    </section>
    {query.isPending ? <WorkerSkeleton /> : data && data.items.length ? <><div className="hidden overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--panel)] md:block"><table className="w-full text-left"><thead className="border-b border-[var(--border)] bg-white/[.018] text-xs uppercase tracking-wide text-[var(--text-muted)]"><tr>{['Worker', 'Status', 'Running tasks', 'Last seen', 'Started', 'Observed runtime'].map((value) => <th key={value} className="px-4 py-3 font-medium">{value}</th>)}</tr></thead><tbody>{data.items.map((worker) => <WorkerRow key={worker.id} worker={worker} onOpen={() => navigate(`/workers/${worker.id}`, { state: { from: `/workers?${search}` } })} />)}</tbody></table></div><div className="space-y-3 md:hidden">{data.items.map((worker) => <WorkerCard key={worker.id} worker={worker} from={`/workers?${search}`} />)}</div></> : <div className="grid min-h-56 place-items-center rounded-xl border border-dashed border-[var(--border)] bg-[var(--panel)] text-center"><div><Server className="mx-auto size-6 text-[var(--text-muted)]" aria-hidden /><h3 className="mt-3 font-medium">{status ? 'No workers match this filter' : 'No workers registered'}</h3><p className="mt-1 text-sm text-[var(--text-muted)]">{status ? 'Reset the filter to view the complete fleet.' : 'Workers will appear here when they register.'}</p>{status && <Button onClick={reset} className="mt-4">Reset filter</Button>}</div></div>}
    <nav aria-label="Worker pagination" className="flex flex-col items-center justify-between gap-3 border-t border-[var(--border)] pt-4 sm:flex-row"><p className="text-xs text-[var(--text-muted)]">{total ? `${params.offset + 1}–${Math.min(params.offset + limit, total)} of ${total}` : '0 results'} · Page {Math.min(page, pages)} of {pages}</p><div className="flex gap-2"><Button disabled={page <= 1} onClick={() => update({ page: page - 1 === 1 ? null : String(page - 1) })}><ChevronLeft className="size-4" aria-hidden />Previous</Button><Button disabled={page >= pages} onClick={() => update({ page: String(page + 1) })}>Next<ChevronRight className="size-4" aria-hidden /></Button></div></nav>
  </div>
}
function Field({ label, children }: { label: string; children: React.ReactNode }) { return <label className="flex min-w-0 flex-col gap-1.5 text-xs font-medium text-[var(--text-muted)]">{label}{children}</label> }
function WorkerRow({ worker, onOpen }: { worker: Worker; onOpen: () => void }) { return <tr tabIndex={0} aria-label={`Open worker ${worker.hostname}`} onClick={onOpen} onKeyDown={(e) => e.key === 'Enter' && onOpen()} className="cursor-pointer border-b border-[var(--border)] text-sm transition last:border-0 hover:bg-white/[.03] focus-visible:bg-white/[.04] focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-[var(--accent)]"><td className="px-4 py-4"><p className="font-medium">{worker.hostname}</p><p className="mt-1 font-mono text-[10px] text-[var(--text-muted)]" title={worker.id}>{shortenUUID(worker.id)}</p></td><td className="px-4 py-4"><Badge status={worker.status} /></td><td className="px-4 py-4 font-mono tabular-nums">{worker.running_task_count}</td><td className="px-4 py-4 text-xs text-[var(--text-muted)]">Seen {formatRelativeTime(worker.last_seen)}</td><td className="px-4 py-4 text-xs text-[var(--text-muted)]">{formatDateTime(worker.started_at)}</td><td className="px-4 py-4 text-xs text-[var(--text-muted)]">{formatWorkerRuntime(worker.started_at, worker.status === 'ACTIVE' ? null : worker.last_seen)}</td></tr> }
function WorkerCard({ worker, from }: { worker: Worker; from: string }) { return <Link to={`/workers/${worker.id}`} state={{ from }} className="block rounded-xl border border-[var(--border)] bg-[var(--panel)] p-4 transition hover:border-[var(--border-strong)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--accent)]"><div className="flex items-start justify-between gap-3"><div className="min-w-0"><p className="truncate font-medium">{worker.hostname}</p><p className="mt-1 font-mono text-xs text-[var(--text-muted)]">{shortenUUID(worker.id)}</p></div><Badge status={worker.status} /></div><dl className="mt-4 grid grid-cols-2 gap-3 text-xs"><Meta label="Running tasks" value={String(worker.running_task_count)} /><Meta label="Last seen" value={formatRelativeTime(worker.last_seen)} /><Meta label="Started" value={formatDateTime(worker.started_at)} /><Meta label="Observed runtime" value={formatWorkerRuntime(worker.started_at, worker.status === 'ACTIVE' ? null : worker.last_seen)} /></dl></Link> }
function Meta({ label, value }: { label: string; value: string }) { return <div><dt className="text-[var(--text-muted)]">{label}</dt><dd className="mt-1 truncate">{value}</dd></div> }
function WorkerSkeleton() { return <div aria-label="Loading workers" className="space-y-2">{Array.from({ length: 6 }, (_, index) => <Skeleton key={index} className="h-18" />)}</div> }
