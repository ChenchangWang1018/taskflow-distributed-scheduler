import type { SystemStatsResponse } from '../types/api'

export type OperationalTone = 'danger' | 'warning' | 'neutral' | 'success'

export interface OperationalNoticeData {
  title: string
  message: string
  tone: OperationalTone
}

export function getOperationalNotice(stats: SystemStatsResponse): OperationalNoticeData {
  if (stats.workers.active === 0) {
    return {
      title: stats.workers.total === 0 ? 'No workers registered' : 'No active workers',
      message: stats.workers.total === 0 ? 'Register a worker before submitting executable work.' : 'Queued tasks cannot be processed until a worker becomes active.',
      tone: 'danger',
    }
  }
  if (stats.workers.offline > 0) {
    return { title: 'Offline workers detected', message: `${stats.workers.offline} worker${stats.workers.offline === 1 ? '' : 's'} require attention.`, tone: 'warning' }
  }
  if (stats.tasks.retrying > 0) {
    return { title: 'Retry backlog waiting', message: `${stats.tasks.retrying} task${stats.tasks.retrying === 1 ? '' : 's'} scheduled for another attempt.`, tone: 'warning' }
  }
  if (stats.tasks.failed > 0) {
    return { title: 'Failed tasks detected', message: `${stats.tasks.failed} task${stats.tasks.failed === 1 ? '' : 's'} reached a terminal failure.`, tone: 'warning' }
  }
  if (stats.tasks.total === 0 || (stats.tasks.pending === 0 && stats.tasks.running === 0 && stats.tasks.retrying === 0)) {
    return { title: 'System idle', message: 'Workers are available and no tasks are waiting or running.', tone: 'neutral' }
  }
  return { title: 'All systems operational', message: 'Workers are active and no operational warnings are present.', tone: 'success' }
}
