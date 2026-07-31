import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi, type Mock } from 'vitest'

import { useTasks } from '../api/tasks'
import type { Task, TaskListResponse } from '../types/api'
import { TasksPage } from './TasksPage'

vi.mock('../api/tasks', async () => {
  const actual = await vi.importActual('../api/tasks')
  return { ...actual, useTasks: vi.fn() }
})

const task: Task = { id: '11111111-1111-4111-8111-111111111111', type: 'sleep', payload: { duration_seconds: 2 }, status: 'CANCELLED', error_message: null, created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:01Z', started_at: null, completed_at: '2026-01-01T00:00:01Z', attempt_count: 0, max_retries: 1, next_attempt_at: null, worker_id: null, timeout_seconds: 60, cancellation_requested_at: '2026-01-01T00:00:01Z' }
const response: TaskListResponse = { items: [task], pagination: { limit: 20, offset: 0, total: 1 }, filters: { status: null, type: null, sort: 'created_at', order: 'desc' } }
const query = (data: TaskListResponse | undefined = response) => ({ data, isPending: !data, isError: false, isFetching: false, error: null, refetch: vi.fn() })

describe('TasksPage', () => {
  beforeEach(() => (useTasks as Mock).mockReturnValue(query()))
  afterEach(() => vi.useRealTimers())

  it('renders API rows, cancelled status, and navigable task links', () => {
    render(<MemoryRouter><TasksPage /></MemoryRouter>)
    expect(screen.getAllByText('Sleep').length).toBeGreaterThan(0)
    expect(screen.getAllByText('CANCELLED').length).toBeGreaterThan(0)
    expect(screen.getByRole('link', { name: /sleep/i })).toHaveAttribute('href', `/tasks/${task.id}`)
    expect(screen.getByRole('link', { name: 'Create Task' })).toHaveAttribute('href', '/tasks/new')
  })

  it('updates status filters and resets pagination in the query', async () => {
    render(<MemoryRouter initialEntries={['/tasks?page=3']}><TasksPage /></MemoryRouter>)
    fireEvent.change(screen.getByLabelText('Status'), { target: { value: 'FAILED' } })
    await waitFor(() => expect((useTasks as Mock).mock.calls.at(-1)?.[0]).toMatchObject({ status: 'FAILED', offset: 0 }))
  })

  it('debounces task type filtering', async () => {
    render(<MemoryRouter><TasksPage /></MemoryRouter>)
    fireEvent.change(screen.getByLabelText('Task type'), { target: { value: 'flaky' } })
    await waitFor(() => expect((useTasks as Mock).mock.calls.at(-1)?.[0]).toMatchObject({ type: 'flaky', offset: 0 }), { timeout: 1_000 })
  })

  it('calculates offset from URL pagination', () => {
    render(<MemoryRouter initialEntries={['/tasks?page=3&limit=10']}><TasksPage /></MemoryRouter>)
    expect((useTasks as Mock).mock.calls.at(-1)?.[0]).toMatchObject({ limit: 10, offset: 20 })
  })

  it('renders loading, empty, and error states', () => {
    ;(useTasks as Mock).mockReturnValue({ ...query(), data: undefined, isPending: true })
    const loading = render(<MemoryRouter><TasksPage /></MemoryRouter>)
    expect(screen.getByLabelText('Loading tasks')).toBeInTheDocument()
    loading.unmount()
    ;(useTasks as Mock).mockReturnValue(query({ ...response, items: [], pagination: { ...response.pagination, total: 0 } }))
    const empty = render(<MemoryRouter><TasksPage /></MemoryRouter>)
    expect(screen.getByText('No tasks yet')).toBeInTheDocument()
    empty.unmount()
    ;(useTasks as Mock).mockReturnValue({ ...query(), data: undefined, isPending: false, isError: true, error: new Error('offline') })
    render(<MemoryRouter><TasksPage /></MemoryRouter>)
    expect(screen.getByRole('alert')).toHaveTextContent('API disconnected')
  })
})
