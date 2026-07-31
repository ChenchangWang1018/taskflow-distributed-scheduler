import { describe, expect, it } from 'vitest'

import type { SystemStatsResponse } from '../types/api'
import { getOperationalNotice } from './health'

const base: SystemStatsResponse = {
  tasks: { total: 1, pending: 0, running: 1, retrying: 0, succeeded: 0, failed: 0, cancelled: 0 },
  workers: { total: 1, active: 1, stopped: 0, offline: 0 },
  recent: { succeeded_last_24h: 0, failed_last_24h: 0 },
  generated_at: '2026-01-01T12:00:00Z',
}

describe('operational notice priority', () => {
  it('prioritizes no active workers over other warnings', () => {
    const stats = { ...base, tasks: { ...base.tasks, retrying: 2, failed: 4 }, workers: { total: 2, active: 0, stopped: 1, offline: 1 } }
    expect(getOperationalNotice(stats).title).toBe('No active workers')
  })

  it('prioritizes offline workers over retry and failure counts', () => {
    const stats = { ...base, tasks: { ...base.tasks, retrying: 2, failed: 4 }, workers: { total: 2, active: 1, stopped: 0, offline: 1 } }
    expect(getOperationalNotice(stats).title).toBe('Offline workers detected')
  })

  it('reports operational state without warnings', () => expect(getOperationalNotice(base).title).toBe('All systems operational'))
})
