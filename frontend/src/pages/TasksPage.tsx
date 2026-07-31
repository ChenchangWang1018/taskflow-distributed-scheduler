import { ChevronLeft, ChevronRight, FilterX, Plus, RefreshCw } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'

import { useTasks, type SortOrder, type TaskListParams, type TaskSort } from '../api/tasks'
import { Badge } from '../components/ui/Badge'
import { Button } from '../components/ui/Button'
import { ErrorState } from '../components/ui/ErrorState'
import { DashboardInput, DashboardSelect } from '../components/ui/FilterControl'
import { Skeleton } from '../components/ui/Skeleton'
import { formatDuration, formatRelativeTime, formatTaskType } from '../lib/format'
import { pageOffset, shortenUUID, taskStatuses } from '../lib/tasks'
import type { Task, TaskStatus } from '../types/api'

const limits = [10, 20, 50]
const sorts: TaskSort[] = ['created_at', 'updated_at', 'started_at', 'completed_at', 'status', 'type']

export function TasksPage() {
  const [search, setSearch] = useSearchParams()
  const navigate = useNavigate()
  const rawStatus = search.get('status')
  const rawSort = search.get('sort')
  const rawOrder = search.get('order')
  const rawLimit = Number(search.get('limit'))
  const rawPage = Number(search.get('page'))
  const invalid = Boolean((rawStatus && !taskStatuses.includes(rawStatus as TaskStatus)) || (rawSort && !sorts.includes(rawSort as TaskSort)) || (rawOrder && !['asc', 'desc'].includes(rawOrder)) || (search.has('limit') && !limits.includes(rawLimit)) || (search.has('page') && (!Number.isInteger(rawPage) || rawPage < 1)))
  const status = taskStatuses.includes(rawStatus as TaskStatus) ? rawStatus as TaskStatus : undefined
  const sort = sorts.includes(rawSort as TaskSort) ? rawSort as TaskSort : 'created_at'
  const order: SortOrder = rawOrder === 'asc' ? 'asc' : 'desc'
  const limit = limits.includes(rawLimit) ? rawLimit : 20
  const page = Number.isInteger(rawPage) && rawPage > 0 ? rawPage : 1
  const type = search.get('type')?.trim() || ''
  const [typeInput, setTypeInput] = useState(type)
  useEffect(() => setTypeInput(type), [type])
  useEffect(() => {
    if (typeInput.trim() === type) return
    const timer = window.setTimeout(() => update({ type: typeInput.trim() || null, page: null }), 350)
    return () => window.clearTimeout(timer)
    // URL-derived type intentionally controls debounce comparison.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [typeInput, type])

  const params = useMemo<TaskListParams>(() => ({ status, type: type || undefined, limit, offset: pageOffset(page, limit), sort, order }), [status, type, limit, page, sort, order])
  const query = useTasks(params)
  const data = query.data
  const total = data?.pagination.total ?? 0
  const pages = Math.max(1, Math.ceil(total / limit))
  const filtered = Boolean(status || type)

  function update(values: Record<string, string | null>) {
    setSearch((current) => {
      const next = new URLSearchParams(current)
      for (const [key, value] of Object.entries(values)) {
        if (value) next.set(key, value)
        else next.delete(key)
      }
      return next
    }, { replace: false })
  }
  const reset = () => { setTypeInput(''); setSearch({}) }

  if (query.isError && !data) return <ErrorState error={query.error} retry={() => void query.refetch()} />
  return <div className="space-y-6">
    <header className="flex flex-col justify-between gap-4 sm:flex-row sm:items-end"><div><p className="text-xs font-semibold uppercase tracking-[.18em] text-[var(--accent)]">Task explorer</p><h2 className="mt-2 text-2xl font-semibold tracking-tight sm:text-3xl">Tasks</h2><p className="mt-2 text-sm text-[var(--text-muted)]">Browse persisted work, execution state, and retry usage.</p></div><div className="flex flex-wrap items-center gap-3"><span className="flex items-center gap-2 text-xs text-[var(--text-muted)]"><RefreshCw className={`size-3 ${query.isFetching ? 'animate-spin motion-reduce:animate-none' : ''}`} aria-hidden /><span aria-live="polite">{query.isFetching ? 'Refreshing' : `${total} results`}</span></span><Link to="/tasks/new" className="inline-flex items-center justify-center gap-2 rounded-lg border border-[var(--accent)]/50 bg-[var(--accent)]/15 px-3 py-2 text-sm font-medium text-white shadow-[var(--glow)] transition hover:bg-[var(--accent)]/25"><Plus className="size-4" aria-hidden />Create Task</Link></div></header>
    {invalid && <p role="status" className="rounded-lg border border-amber-400/20 bg-amber-400/[.06] px-4 py-3 text-xs text-amber-100">Some URL filters were invalid and safe defaults are being used.</p>}
    {query.isError && data && <p role="status" className="rounded-lg border border-amber-400/20 bg-amber-400/[.06] px-4 py-3 text-xs text-amber-100">The latest refresh failed. Existing task rows are retained while polling reconnects.</p>}
    <section aria-label="Task filters" className="grid gap-3 rounded-xl border border-[var(--border)] bg-[var(--panel)] p-4 sm:grid-cols-2 xl:grid-cols-[1fr_1.2fr_1fr_.8fr_.7fr_auto]">
      <Field label="Status"><DashboardSelect value={status ?? ''} onChange={(e) => update({ status: e.target.value || null, page: null })}><option value="">All statuses</option>{taskStatuses.map((value) => <option key={value}>{value}</option>)}</DashboardSelect></Field>
      <Field label="Task type"><DashboardInput value={typeInput} onChange={(e) => setTypeInput(e.target.value)} placeholder="e.g. sleep" /></Field>
      <Field label="Sort by"><DashboardSelect value={sort} onChange={(e) => update({ sort: e.target.value === 'created_at' ? null : e.target.value, page: null })}>{sorts.map((value) => <option key={value} value={value}>{value.replaceAll('_', ' ')}</option>)}</DashboardSelect></Field>
      <Field label="Order"><DashboardSelect value={order} onChange={(e) => update({ order: e.target.value === 'desc' ? null : e.target.value, page: null })}><option value="desc">Descending</option><option value="asc">Ascending</option></DashboardSelect></Field>
      <Field label="Page size"><DashboardSelect value={limit} onChange={(e) => update({ limit: e.target.value === '20' ? null : e.target.value, page: null })}>{limits.map((value) => <option key={value}>{value}</option>)}</DashboardSelect></Field>
      <Button onClick={reset} className="h-10 self-end border-white/[.09] bg-[var(--panel-raised)] shadow-[inset_0_1px_0_rgb(255_255_255/.035),0_1px_2px_rgb(0_0_0/.2)] hover:border-[var(--accent)]/60 hover:bg-[#191c27]"><FilterX className="size-4 text-[var(--accent)]" aria-hidden />Reset</Button>
    </section>
    {query.isPending ? <TaskListSkeleton /> : data && data.items.length ? <><div className="hidden overflow-hidden rounded-xl border border-[var(--border)] bg-[var(--panel)] md:block"><table className="w-full border-collapse text-left"><thead className="border-b border-[var(--border)] bg-white/[.018] text-xs uppercase tracking-wide text-[var(--text-muted)]"><tr>{['Task', 'Type', 'Status', 'Attempts', 'Worker', 'Created', 'Duration'].map((h) => <th key={h} className="px-4 py-3 font-medium">{h}</th>)}</tr></thead><tbody>{data.items.map((task) => <TaskRow key={task.id} task={task} onOpen={() => navigate(`/tasks/${task.id}`, { state: { from: `/tasks?${search}` } })} />)}</tbody></table></div><div className="space-y-3 md:hidden">{data.items.map((task) => <TaskCard key={task.id} task={task} from={`/tasks?${search}`} />)}</div></> : <div className="grid min-h-56 place-items-center rounded-xl border border-dashed border-[var(--border)] bg-[var(--panel)] text-center"><div><h3 className="font-medium">{filtered ? 'No tasks match these filters' : 'No tasks yet'}</h3><p className="mt-1 text-sm text-[var(--text-muted)]">{filtered ? 'Adjust or reset the filters to broaden the results.' : 'Submitted tasks will appear here.'}</p>{filtered && <Button onClick={reset} className="mt-4">Reset filters</Button>}</div></div>}
    <nav aria-label="Task pagination" className="flex flex-col items-center justify-between gap-3 border-t border-[var(--border)] pt-4 sm:flex-row"><p className="text-xs text-[var(--text-muted)]">{total ? `${params.offset + 1}–${Math.min(params.offset + limit, total)} of ${total}` : '0 results'} · Page {Math.min(page, pages)} of {pages}</p><div className="flex gap-2"><Button disabled={page <= 1} onClick={() => update({ page: page - 1 === 1 ? null : String(page - 1) })}><ChevronLeft className="size-4" aria-hidden />Previous</Button><Button disabled={page >= pages} onClick={() => update({ page: String(page + 1) })}>Next<ChevronRight className="size-4" aria-hidden /></Button></div></nav>
  </div>
}

function Field({ label, children }: { label: string; children: React.ReactNode }) { return <label className="flex min-w-0 flex-col gap-1.5 text-xs font-medium text-[var(--text-muted)]">{label}{children}</label> }
function TaskRow({ task, onOpen }: { task: Task; onOpen: () => void }) { return <tr tabIndex={0} aria-label={`Open ${task.type} task ${task.id}`} onClick={onOpen} onKeyDown={(e) => { if (e.key === 'Enter') onOpen() }} className="cursor-pointer border-b border-[var(--border)] text-sm transition last:border-0 hover:bg-white/[.03] focus:bg-white/[.04] focus:outline-none"><td className="px-4 py-4 font-mono text-xs" title={task.id}>{shortenUUID(task.id)}</td><td className="px-4 py-4">{formatTaskType(task.type)}</td><td className="px-4 py-4"><Badge status={task.status} /></td><td className="px-4 py-4 tabular-nums">{task.attempt_count}/{task.max_retries + 1}</td><td className="px-4 py-4 font-mono text-xs text-[var(--text-muted)]">{shortenUUID(task.worker_id)}</td><td className="px-4 py-4 text-xs text-[var(--text-muted)]">{formatRelativeTime(task.created_at)}</td><td className="px-4 py-4 text-xs text-[var(--text-muted)]">{formatDuration(task.started_at, task.completed_at)}</td></tr> }
function TaskCard({ task, from }: { task: Task; from: string }) { return <Link to={`/tasks/${task.id}`} state={{ from }} className="block rounded-xl border border-[var(--border)] bg-[var(--panel)] p-4 transition hover:border-[var(--border-strong)]"><div className="flex items-start justify-between gap-3"><div><p className="font-medium">{formatTaskType(task.type)}</p><p className="mt-1 font-mono text-xs text-[var(--text-muted)]" title={task.id}>{shortenUUID(task.id)}</p></div><Badge status={task.status} /></div><dl className="mt-4 grid grid-cols-2 gap-3 text-xs"><Meta label="Attempts" value={`${task.attempt_count}/${task.max_retries + 1}`} /><Meta label="Created" value={formatRelativeTime(task.created_at)} /><Meta label="Worker" value={shortenUUID(task.worker_id)} /><Meta label="Duration" value={formatDuration(task.started_at, task.completed_at)} /></dl></Link> }
function Meta({ label, value }: { label: string; value: string }) { return <div><dt className="text-[var(--text-muted)]">{label}</dt><dd className="mt-1 truncate">{value}</dd></div> }
function TaskListSkeleton() { return <div aria-label="Loading tasks" className="space-y-2">{Array.from({ length: 6 }, (_, i) => <Skeleton key={i} className="h-16" />)}</div> }
