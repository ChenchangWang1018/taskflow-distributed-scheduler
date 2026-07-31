import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import type { AttemptStatus, TaskAttempt } from '../../types/api'
import { AttemptTimeline } from './AttemptTimeline'

const attempt = (number: number, status: AttemptStatus): TaskAttempt => ({
  id: `attempt-${number}`, task_id: 'task', attempt_number: number, worker_id: '11111111-1111-4111-8111-111111111111',
  worker_hostname: number === 1 ? 'worker-one' : null, timeout_seconds: 60, status,
  started_at: '2026-01-01T00:00:00Z', completed_at: status === 'RUNNING' ? null : '2026-01-01T00:00:01Z',
  duration_ms: status === 'RUNNING' ? null : 1_000, error_message: status === 'FAILED' ? 'execution failed' : null,
  created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:01Z',
})

describe('AttemptTimeline', () => {
  it('sorts attempts and renders every supported status', () => {
    const statuses: AttemptStatus[] = ['RUNNING', 'SUCCEEDED', 'FAILED', 'TIMED_OUT', 'ABANDONED', 'CANCELLED']
    render(<AttemptTimeline attempts={statuses.map((status, index) => attempt(index + 1, status)).reverse()} attemptCount={6} />)
    const headings = screen.getAllByRole('heading', { level: 3 }).map((node) => node.textContent)
    expect(headings).toEqual(['Attempt 1', 'Attempt 2', 'Attempt 3', 'Attempt 4', 'Attempt 5', 'Attempt 6'])
    for (const status of statuses) expect(screen.getByText(status)).toBeInTheDocument()
    expect(screen.getByText('execution failed')).toBeInTheDocument()
    expect(screen.getByText('worker-one')).toBeInTheDocument()
  })

  it('discloses missing persisted history honestly', () => {
    render(<AttemptTimeline attempts={[attempt(2, 'SUCCEEDED')]} attemptCount={2} />)
    expect(screen.getByText(/some attempts predate/i)).toBeInTheDocument()
  })
})
