import { ArrowLeft, Clipboard, LoaderCircle, RefreshCw, XCircle } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom'

import { ApiError } from '../api/client'
import { useCancelTask, useTask, useTaskAttempts } from '../api/tasks'
import { AttemptTimeline } from '../components/tasks/AttemptTimeline'
import { Badge } from '../components/ui/Badge'
import { Button } from '../components/ui/Button'
import { Card } from '../components/ui/Card'
import { Dialog } from '../components/ui/Dialog'
import { ErrorState } from '../components/ui/ErrorState'
import { Skeleton } from '../components/ui/Skeleton'
import { Toast, type ToastMessage } from '../components/ui/Toast'
import { formatDateTime, formatDuration, formatTaskType } from '../lib/format'
import { isTaskCancellable, shortenUUID } from '../lib/tasks'

export function TaskDetailPage() {
  const { taskId = '' } = useParams()
  const location = useLocation()
  const navigate = useNavigate()
  const navigationState = location.state as { from?: string; toast?: string } | null
  const backTo = navigationState?.from ?? '/tasks'
  const backLabel = backTo.startsWith('/workers/') ? 'Back to worker' : 'Back to tasks'
  const taskQuery = useTask(taskId)
  const task = taskQuery.data
  const active = Boolean(task && isTaskCancellable(task.status))
  const attemptsQuery = useTaskAttempts(taskId, active)
  const cancel = useCancelTask(taskId)
  const [dialog, setDialog] = useState(false)
  const [toast, setToast] = useState<ToastMessage | null>(navigationState?.toast ? { tone: 'success', text: navigationState.toast } : null)
  const closeToast = useCallback(() => setToast(null), [])

  useEffect(() => {
    if (!navigationState?.toast) return
    navigate(location.pathname, { replace: true, state: { from: navigationState.from } })
  }, [location.pathname, navigate, navigationState?.from, navigationState?.toast])

  const copy = async (value: string, label: string) => {
    try { await navigator.clipboard.writeText(value); setToast({ tone: 'success', text: `${label} copied.` }) }
    catch { setToast({ tone: 'error', text: `Unable to copy ${label.toLowerCase()}.` }) }
  }
  const confirmCancel = async () => {
    try {
      const result = await cancel.mutateAsync()
      setDialog(false)
      setToast({ tone: result.accepted ? 'info' : 'success', text: result.accepted ? 'Cancellation requested. Waiting for worker acknowledgement.' : 'Task cancelled before execution.' })
    } catch (error) {
      setDialog(false)
      if (error instanceof ApiError && error.status === 409) { void taskQuery.refetch(); setToast({ tone: 'error', text: error.message }) }
      else setToast({ tone: 'error', text: error instanceof ApiError ? error.message : 'Cancellation request failed.' })
    }
  }

  if ((taskQuery.isPending || attemptsQuery.isPending) && !task) return <DetailSkeleton />
  if (taskQuery.isError || !task) return <ErrorState error={taskQuery.error ?? new Error('Task unavailable')} retry={() => void taskQuery.refetch()} />
  const attempts = attemptsQuery.data?.items ?? []
  return <div className="space-y-6">
    <header className="flex flex-col justify-between gap-4 lg:flex-row lg:items-end"><div><Link to={backTo} className="inline-flex items-center gap-1.5 text-xs text-[var(--text-muted)] hover:text-white"><ArrowLeft className="size-3.5" aria-hidden />{backLabel}</Link><div className="mt-4 flex flex-wrap items-center gap-3"><h2 className="text-2xl font-semibold tracking-tight sm:text-3xl">{formatTaskType(task.type)}</h2><Badge status={task.status} /></div><div className="mt-2 flex items-center gap-2"><span className="font-mono text-xs text-[var(--text-muted)]" title={task.id}>{shortenUUID(task.id)}</span><button onClick={() => void copy(task.id, 'Task ID')} aria-label="Copy full task ID" className="rounded p-1 text-[var(--text-muted)] hover:text-white"><Clipboard className="size-3.5" aria-hidden /></button></div></div><div className="flex flex-col items-start gap-3 lg:items-end"><span className="flex items-center gap-1.5 text-xs text-[var(--text-muted)]" aria-live="polite"><RefreshCw className={`size-3 ${taskQuery.isFetching || attemptsQuery.isFetching ? 'animate-spin motion-reduce:animate-none' : ''}`} aria-hidden />{taskQuery.isFetching || attemptsQuery.isFetching ? 'Refreshing' : active ? 'Live polling active' : 'Terminal state'}</span><Button disabled={!isTaskCancellable(task.status)} onClick={() => setDialog(true)} className={isTaskCancellable(task.status) ? 'border-red-400/30 bg-red-400/10 text-red-200 hover:border-red-300' : ''}><XCircle className="size-4" aria-hidden />{isTaskCancellable(task.status) ? 'Cancel task' : 'Cancellation unavailable'}</Button></div></header>
    {task.cancellation_requested_at && task.status !== 'CANCELLED' && <p role="status" className="rounded-lg border border-amber-400/20 bg-amber-400/[.06] px-4 py-3 text-sm text-amber-100">Cancellation requested at {formatDateTime(task.cancellation_requested_at)}. Waiting for worker acknowledgement.</p>}
    <Card whileHover={undefined}><h3 className="font-medium">Task information</h3><dl className="mt-5 grid gap-x-6 gap-y-5 sm:grid-cols-2 lg:grid-cols-4"><Meta label="Status" value={task.status} /><Meta label="Attempts" value={`${task.attempt_count} used · ${task.max_retries} retries allowed`} /><Meta label="Timeout" value={`${task.timeout_seconds} seconds`} /><WorkerMeta workerId={task.worker_id} from={location.pathname} /><Meta label="Created" value={formatDateTime(task.created_at)} /><Meta label="Started" value={formatDateTime(task.started_at)} /><Meta label="Completed" value={formatDateTime(task.completed_at)} /><Meta label="Duration" value={formatDuration(task.started_at, task.completed_at)} /><Meta label="Next attempt" value={formatDateTime(task.next_attempt_at)} /><Meta label="Cancellation requested" value={formatDateTime(task.cancellation_requested_at)} /><Meta label="Last updated" value={formatDateTime(task.updated_at)} /></dl>{task.error_message && <div className="mt-5 rounded-lg border border-red-400/15 bg-red-400/[.05] p-4"><p className="text-xs font-medium text-red-200">Current or final error</p><p className="mt-2 break-words text-sm text-red-100">{task.error_message}</p></div>}</Card>
    <Card whileHover={undefined}><div className="flex items-center justify-between gap-3"><div><h3 className="font-medium">Payload</h3><p className="mt-1 text-xs text-[var(--text-muted)]">Original task input</p></div><Button onClick={() => void copy(JSON.stringify(task.payload, null, 2), 'Payload')}><Clipboard className="size-4" aria-hidden />Copy</Button></div><pre className="mt-4 max-h-96 overflow-auto rounded-lg border border-[var(--border)] bg-black/25 p-4 text-xs leading-6 text-slate-300"><code>{JSON.stringify(task.payload, null, 2)}</code></pre></Card>
    {attemptsQuery.isError ? <ErrorState error={attemptsQuery.error} retry={() => void attemptsQuery.refetch()} /> : <AttemptTimeline attempts={attempts} attemptCount={task.attempt_count} />}
    <Dialog open={dialog} onClose={() => !cancel.isPending && setDialog(false)} title="Cancel this task?" description={`${formatTaskType(task.type)} · ${shortenUUID(task.id)} · ${task.status}`}><p className="text-sm text-[var(--text-muted)]">{task.status === 'RUNNING' ? 'Running-task cancellation is cooperative and may take a short time for the worker to acknowledge.' : 'Pending and retrying tasks are cancelled immediately.'}</p><p className="mt-3 text-sm text-amber-100">External side effects already produced by this task may not be reversible.</p><div className="mt-6 flex justify-end gap-3"><Button disabled={cancel.isPending} onClick={() => setDialog(false)}>Keep task</Button><Button disabled={cancel.isPending} onClick={() => void confirmCancel()} className="border-red-400/30 bg-red-500/15 text-red-100 hover:border-red-300">{cancel.isPending && <LoaderCircle className="size-4 animate-spin" aria-hidden />}Cancel task</Button></div></Dialog>
    <Toast message={toast} onClose={closeToast} />
  </div>
}
function Meta({ label, value }: { label: string; value: string }) { return <div className="min-w-0"><dt className="text-xs text-[var(--text-muted)]">{label}</dt><dd className="mt-1 break-words text-sm">{value}</dd></div> }
function WorkerMeta({ workerId, from }: { workerId: string | null; from: string }) { return <div className="min-w-0"><dt className="text-xs text-[var(--text-muted)]">Current worker</dt><dd className="mt-1 break-words text-sm">{workerId ? <Link to={`/workers/${workerId}`} state={{ from }} className="rounded font-mono text-[var(--accent)] hover:text-white focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--accent)]">{shortenUUID(workerId)}</Link> : '—'}</dd></div> }
function DetailSkeleton() { return <div aria-label="Loading task detail" className="space-y-6"><Skeleton className="h-24" /><Skeleton className="h-72" /><Skeleton className="h-44" /><Skeleton className="h-72" /></div> }
