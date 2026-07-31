import { describe, expect, it } from 'vitest'

import type { Worker } from '../types/api'
import { formatWorkerRuntime, getWorkerHealth, workerStatuses } from './workers'

const worker = (status: Worker['status']): Worker => ({ id: 'worker', hostname: 'worker-one', status, started_at: '2026-01-01T00:00:00Z', last_seen: '2026-01-01T01:00:00Z', created_at: '2026-01-01T00:00:00Z', running_task_count: 0 })
describe('worker utilities', () => {
  it('maps all backend statuses', () => expect(workerStatuses).toEqual(['ACTIVE', 'STOPPED', 'OFFLINE']))
  it('prioritizes authoritative Worker status in health summaries', () => {
    expect(getWorkerHealth(worker('ACTIVE')).title).toBe('Worker is active')
    expect(getWorkerHealth(worker('STOPPED')).title).toBe('Worker stopped normally')
    expect(getWorkerHealth(worker('OFFLINE')).title).toBe('Worker is offline')
  })
  it('formats runtime safely', () => {
    expect(formatWorkerRuntime(null)).toBe('Not available')
    expect(formatWorkerRuntime('bad')).toBe('Unknown')
    expect(formatWorkerRuntime('2026-01-01T01:00:00Z', null, Date.parse('2026-01-01T00:00:00Z'))).toBe('Less than a minute')
    expect(formatWorkerRuntime('2026-01-01T00:00:00Z', '2026-01-02T02:00:00Z')).toBe('1d 2h')
  })
})
