import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi, type Mock } from 'vitest'

import { useSystemStats } from '../api/stats'
import { useWorkers, useWorkersSummary } from '../api/workers'
import type { Worker, WorkerListResponse } from '../types/api'
import { WorkersPage } from './WorkersPage'

vi.mock('../api/workers', async () => { const actual = await vi.importActual('../api/workers'); return { ...actual, useWorkers: vi.fn(), useWorkersSummary: vi.fn() } })
vi.mock('../api/stats', () => ({ useSystemStats: vi.fn() }))

const makeWorker = (id: string, status: Worker['status'], running = 0): Worker => ({ id, hostname: `worker-${status.toLowerCase()}`, status, started_at: '2026-01-01T00:00:00Z', last_seen: '2026-01-01T01:00:00Z', created_at: '2026-01-01T00:00:00Z', running_task_count: running })
const workers = [makeWorker('11111111-1111-4111-8111-111111111111', 'ACTIVE', 2), makeWorker('22222222-2222-4222-8222-222222222222', 'STOPPED'), makeWorker('33333333-3333-4333-8333-333333333333', 'OFFLINE')]
const response: WorkerListResponse = { items: workers, pagination: { limit: 20, offset: 0, total: 3 }, filters: { status: null, sort: 'last_seen', order: 'desc' } }
const query = (data: WorkerListResponse | undefined = response) => ({ data, isPending: !data, isError: false, isFetching: false, error: null, refetch: vi.fn() })

describe('WorkersPage', () => {
  beforeEach(() => {
    ;(useWorkers as Mock).mockReturnValue(query())
    ;(useWorkersSummary as Mock).mockReturnValue(query())
    ;(useSystemStats as Mock).mockReturnValue({ data: { workers: { total: 3, active: 1, stopped: 1, offline: 1 } } })
  })
  it('renders Workers, every status, running task totals, and detail links', () => {
    render(<MemoryRouter><WorkersPage /></MemoryRouter>)
    for (const status of ['ACTIVE', 'STOPPED', 'OFFLINE']) expect(screen.getAllByText(status).length).toBeGreaterThan(0)
    expect(screen.getAllByText('2').length).toBeGreaterThan(0)
    expect(screen.getByRole('link', { name: /worker-active/i })).toHaveAttribute('href', `/workers/${workers[0].id}`)
  })
  it('updates status and sort query parameters', async () => {
    render(<MemoryRouter><WorkersPage /></MemoryRouter>)
    fireEvent.change(screen.getByLabelText('Status'), { target: { value: 'OFFLINE' } })
    await waitFor(() => expect((useWorkers as Mock).mock.calls.at(-1)?.[0]).toMatchObject({ status: 'OFFLINE', offset: 0 }))
    fireEvent.change(screen.getByLabelText('Sort by'), { target: { value: 'hostname' } })
    await waitFor(() => expect((useWorkers as Mock).mock.calls.at(-1)?.[0]).toMatchObject({ sort: 'hostname' }))
  })
  it('calculates offset from URL pagination', () => {
    render(<MemoryRouter initialEntries={['/workers?page=3&limit=10']}><WorkersPage /></MemoryRouter>)
    expect((useWorkers as Mock).mock.calls.at(-1)?.[0]).toMatchObject({ limit: 10, offset: 20 })
  })
  it('renders loading, empty-fleet, filtered-empty, and error states', () => {
    ;(useWorkers as Mock).mockReturnValue({ ...query(), data: undefined, isPending: true })
    const loading = render(<MemoryRouter><WorkersPage /></MemoryRouter>); expect(screen.getByLabelText('Loading workers')).toBeInTheDocument(); loading.unmount()
    ;(useWorkers as Mock).mockReturnValue(query({ ...response, items: [], pagination: { ...response.pagination, total: 0 } }))
    const empty = render(<MemoryRouter><WorkersPage /></MemoryRouter>); expect(screen.getByText('No workers registered')).toBeInTheDocument(); empty.unmount()
    const filtered = render(<MemoryRouter initialEntries={['/workers?status=OFFLINE']}><WorkersPage /></MemoryRouter>); expect(screen.getByText('No workers match this filter')).toBeInTheDocument(); filtered.unmount()
    ;(useWorkers as Mock).mockReturnValue({ ...query(), data: undefined, isPending: false, isError: true, error: new Error('offline') })
    render(<MemoryRouter><WorkersPage /></MemoryRouter>); expect(screen.getByRole('alert')).toHaveTextContent('API disconnected')
  })
})
