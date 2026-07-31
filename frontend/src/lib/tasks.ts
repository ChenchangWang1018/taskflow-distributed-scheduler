import type { TaskStatus } from '../types/api'

export const taskStatuses: TaskStatus[] = ['PENDING', 'RUNNING', 'RETRYING', 'SUCCEEDED', 'FAILED', 'CANCELLED']
export const cancellableStatuses: TaskStatus[] = ['PENDING', 'RUNNING', 'RETRYING']
export const isTaskCancellable = (status: TaskStatus) => cancellableStatuses.includes(status)
export const shortenUUID = (value?: string | null) => value ? `${value.slice(0, 8)}…${value.slice(-4)}` : '—'
export const pageOffset = (page: number, limit: number) => Math.max(0, page - 1) * limit

export function formatAttemptDuration(durationMS: number | null, startedAt?: string | null, completedAt?: string | null): string {
  let value = durationMS
  if (value === null && startedAt && completedAt) {
    const derived = new Date(completedAt).getTime() - new Date(startedAt).getTime()
    value = Number.isFinite(derived) ? derived : null
  }
  if (value === null) return completedAt ? 'Unknown' : 'In progress'
  value = Math.max(0, value)
  if (value < 1_000) return `${Math.round(value)} ms`
  if (value < 60_000) return `${(value / 1_000).toFixed(value < 10_000 ? 1 : 0)} s`
  const seconds = Math.floor(value / 1_000)
  return `${Math.floor(seconds / 60)}m ${String(seconds % 60).padStart(2, '0')}s`
}
