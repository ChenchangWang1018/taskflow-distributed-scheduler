import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi, type Mock } from 'vitest'

import { ApiError } from '../api/client'
import { useWorker, useWorkerWorkload } from '../api/workers'
import type { Task, Worker } from '../types/api'
import { WorkerDetailPage } from './WorkerDetailPage'

vi.mock('../api/workers', () => ({ useWorker: vi.fn(), useWorkerWorkload: vi.fn() }))
const worker: Worker = { id: '11111111-1111-4111-8111-111111111111', hostname: 'worker-alpha', status: 'ACTIVE', started_at: '2026-01-01T00:00:00Z', last_seen: '2026-01-01T01:00:00Z', created_at: '2026-01-01T00:00:00Z', running_task_count: 1 }
const task: Task = { id: '22222222-2222-4222-8222-222222222222', type: 'sleep', payload: {}, status: 'RUNNING', error_message: null, created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:01Z', started_at: '2026-01-01T00:00:00Z', completed_at: null, attempt_count: 1, max_retries: 0, next_attempt_at: null, worker_id: worker.id, timeout_seconds: 60, cancellation_requested_at: null }
const workerQuery = (data: Worker | undefined = worker) => ({ data, isPending: !data, isError: false, isFetching: false, error: null, refetch: vi.fn() })
const workloadQuery = (items: Task[] = [task]) => ({ data: { items, pagination: { limit: 100, offset: 0, total: items.length }, filters: { status: 'RUNNING', worker_id: worker.id, sort: 'started_at', order: 'asc' } }, isPending: false, isError: false, isFetching: false, error: null, refetch: vi.fn() })
const renderPage = () => render(<MemoryRouter initialEntries={[`/workers/${worker.id}`]}><Routes><Route path="/workers/:workerId" element={<WorkerDetailPage />} /></Routes></MemoryRouter>)

describe('WorkerDetailPage', () => {
  beforeEach(() => { (useWorker as Mock).mockReturnValue(workerQuery()); (useWorkerWorkload as Mock).mockReturnValue(workloadQuery()) })
  it.each(['ACTIVE', 'STOPPED', 'OFFLINE'] as const)('renders %s Worker health', (status) => {
    ;(useWorker as Mock).mockReturnValue(workerQuery({ ...worker, status, running_task_count: status === 'ACTIVE' ? 1 : 0 }))
    renderPage(); expect(screen.getAllByText(status).length).toBeGreaterThan(0)
    expect(screen.getByText(status === 'ACTIVE' ? 'Worker is active' : status === 'STOPPED' ? 'Worker stopped normally' : 'Worker is offline')).toBeInTheDocument()
  })
  it('renders current workload with Task Detail navigation', () => {
    renderPage(); expect(screen.getByText('Sleep')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: /sleep/i })).toHaveAttribute('href', `/tasks/${task.id}`)
  })
  it('renders active idle and terminal empty workload states', () => {
    ;(useWorkerWorkload as Mock).mockReturnValue(workloadQuery([]))
    const idle = renderPage(); expect(screen.getByText('Worker is idle')).toBeInTheDocument(); idle.unmount()
    ;(useWorker as Mock).mockReturnValue(workerQuery({ ...worker, status: 'STOPPED', running_task_count: 0 }))
    renderPage(); expect(screen.getByText('No current workload')).toBeInTheDocument()
  })
  it.each([
    [400, 'INVALID_UUID', 'invalid worker ID', 'Invalid request'],
    [404, 'WORKER_NOT_FOUND', 'worker not found', 'Not found'],
  ])('handles structured Worker detail error %i', (status, code, message, heading) => {
    ;(useWorker as Mock).mockReturnValue({ ...workerQuery(), data: undefined, isPending: false, isError: true, error: new ApiError(status, code, message) })
    renderPage(); expect(screen.getByRole('alert')).toHaveTextContent(heading); expect(screen.getByRole('alert')).toHaveTextContent(message)
  })
  it('retains and labels stale Worker data after a background refresh failure', () => {
    ;(useWorker as Mock).mockReturnValue({ ...workerQuery(), isError: true, error: new ApiError(0, 'API_UNREACHABLE', 'offline') })
    renderPage(); expect(screen.getByText('worker-alpha')).toBeInTheDocument(); expect(screen.getByText(/latest refresh failed/i)).toBeInTheDocument()
  })
  it('handles nullable timestamps without crashing', () => {
    ;(useWorker as Mock).mockReturnValue(workerQuery({ ...worker, started_at: null as unknown as string, last_seen: null as unknown as string }))
    renderPage(); expect(screen.getByText('No heartbeat recorded')).toBeInTheDocument(); expect(screen.getAllByText('Not available').length).toBeGreaterThan(0)
  })
  it('copies the full Worker ID with accessible feedback', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } })
    renderPage(); fireEvent.click(screen.getByRole('button', { name: 'Copy full Worker ID' }))
    await waitFor(() => expect(screen.getByText('Worker ID copied.')).toBeInTheDocument())
    expect(writeText).toHaveBeenCalledWith(worker.id)
  })
})
