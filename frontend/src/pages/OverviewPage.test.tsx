import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi, type Mock } from 'vitest'

import { useRecentTasks } from '../api/tasks'
import { useSystemStats } from '../api/stats'
import { useWorkersSummary } from '../api/workers'
import type { SystemStatsResponse } from '../types/api'
import { OverviewPage } from './OverviewPage'

vi.mock('../api/stats', () => ({ useSystemStats: vi.fn() }))
vi.mock('../api/tasks', () => ({ useRecentTasks: vi.fn() }))
vi.mock('../api/workers', () => ({ useWorkersSummary: vi.fn() }))

const stats: SystemStatsResponse = {
  tasks: { total: 3, pending: 1, running: 1, retrying: 0, succeeded: 1, failed: 0, cancelled: 0 },
  workers: { total: 1, active: 1, stopped: 0, offline: 0 },
  recent: { succeeded_last_24h: 1, failed_last_24h: 0 },
  generated_at: '2026-01-01T12:00:00Z',
}

const query = (data: unknown) => ({ data, isPending: false, isError: false, isFetching: false, error: null, refetch: vi.fn() })

describe('OverviewPage', () => {
  beforeEach(() => {
    ;(useSystemStats as Mock).mockReturnValue(query(stats))
    ;(useRecentTasks as Mock).mockReturnValue(query({ items: [], pagination: { limit: 8, offset: 0, total: 0 }, filters: { status: null, type: null, sort: 'created_at', order: 'desc' } }))
    ;(useWorkersSummary as Mock).mockReturnValue(query({ items: [], pagination: { limit: 100, offset: 0, total: 0 }, filters: { status: null, sort: 'last_seen', order: 'desc' } }))
  })

  it('renders a structured initial loading state', () => {
    ;(useSystemStats as Mock).mockReturnValue({ ...query(undefined), isPending: true })
    render(<MemoryRouter><OverviewPage /></MemoryRouter>)
    expect(screen.getByLabelText('Loading overview')).toBeInTheDocument()
  })

  it('renders populated operational statistics', () => {
    render(<MemoryRouter><OverviewPage /></MemoryRouter>)
    expect(screen.getByText('Distributed operations, at a glance.')).toBeInTheDocument()
    expect(screen.getAllByText('All systems operational')).toHaveLength(2)
    expect(screen.getByText('Recent task activity')).toBeInTheDocument()
  })

  it('renders task and worker empty states', () => {
    ;(useSystemStats as Mock).mockReturnValue(query({ ...stats, tasks: { ...stats.tasks, total: 0, pending: 0, running: 0, succeeded: 0 }, workers: { total: 0, active: 0, stopped: 0, offline: 0 } }))
    render(<MemoryRouter><OverviewPage /></MemoryRouter>)
    expect(screen.getByText('No task activity yet')).toBeInTheDocument()
    expect(screen.getAllByText('No workers registered').length).toBeGreaterThan(0)
  })

  it('shows the disconnected error state without initial data', () => {
    ;(useSystemStats as Mock).mockReturnValue({ ...query(undefined), isError: true, error: new Error('offline') })
    render(<MemoryRouter><OverviewPage /></MemoryRouter>)
    expect(screen.getByRole('alert')).toHaveTextContent('API disconnected')
  })
})
