import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it } from 'vitest'

import type { SystemStatsResponse, Task } from '../../types/api'
import { RecentTasks } from './RecentTasks'
import { TaskLifecycleChart } from './TaskLifecycleChart'

const zeroTasks: SystemStatsResponse['tasks'] = { total: 0, pending: 0, running: 0, retrying: 0, succeeded: 0, failed: 0, cancelled: 0 }

describe('overview components', () => {
  it('renders a textual zero-value lifecycle summary', () => {
    render(<TaskLifecycleChart tasks={zeroTasks} />)
    expect(screen.getByRole('img')).toHaveAccessibleName(/pending 0.*cancelled 0/i)
    expect(screen.getByText('0 total')).toBeInTheDocument()
  })

  it('renders API-shaped recent tasks with detail links', () => {
    const task: Task = {
      id: '11111111-1111-4111-8111-111111111111', type: 'always_fail', payload: {}, status: 'FAILED',
      error_message: 'failed', created_at: '2026-01-01T12:00:00Z', updated_at: '2026-01-01T12:00:02Z',
      started_at: '2026-01-01T12:00:01Z', completed_at: '2026-01-01T12:00:02Z', attempt_count: 2,
      max_retries: 1, next_attempt_at: null, worker_id: 'worker-id', timeout_seconds: 60,
      cancellation_requested_at: null,
    }
    render(<MemoryRouter><RecentTasks tasks={[task]} workerNames={new Map([['worker-id', 'worker-alpha']])} /></MemoryRouter>)
    expect(screen.getByText('Always Fail')).toBeInTheDocument()
    expect(screen.getByText('worker-alpha')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /view always_fail task/i })).toHaveAttribute('href', `/tasks/${task.id}`)
  })
})
