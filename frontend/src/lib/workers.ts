import type { Worker, WorkerStatus } from '../types/api'

export const workerStatuses: WorkerStatus[] = ['ACTIVE', 'STOPPED', 'OFFLINE']

export function getWorkerHealth(worker: Worker): { title: string; message: string; tone: 'success' | 'neutral' | 'warning' } {
  if (!worker.last_seen) return { title: 'No heartbeat recorded', message: 'This worker has not reported a heartbeat.', tone: 'warning' }
  if (worker.status === 'OFFLINE') return { title: 'Worker is offline', message: 'The backend marked this worker offline. Investigation may be required.', tone: 'warning' }
  if (worker.status === 'STOPPED') return { title: 'Worker stopped normally', message: 'This worker is no longer accepting or executing tasks.', tone: 'neutral' }
  return { title: 'Worker is active', message: 'This worker is registered and reporting heartbeats.', tone: 'success' }
}

export function formatWorkerRuntime(startedAt?: string | null, endAt?: string | null, now = Date.now()): string {
  if (!startedAt) return 'Not available'
  const start = new Date(startedAt).getTime()
  const end = endAt ? new Date(endAt).getTime() : now
  if (!Number.isFinite(start) || !Number.isFinite(end)) return 'Unknown'
  const milliseconds = Math.max(0, end - start)
  const minutes = Math.floor(milliseconds / 60_000)
  if (minutes < 1) return 'Less than a minute'
  if (minutes < 60) return `${minutes}m`
  const hours = Math.floor(minutes / 60)
  if (hours < 24) return `${hours}h ${minutes % 60}m`
  return `${Math.floor(hours / 24)}d ${hours % 24}h`
}
