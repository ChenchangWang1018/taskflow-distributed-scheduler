import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi, type Mock } from 'vitest'

import { useCancelTask, useTask, useTaskAttempts } from '../api/tasks'
import { ApiError } from '../api/client'
import type { Task } from '../types/api'
import { TaskDetailPage } from './TaskDetailPage'

vi.mock('../api/tasks', () => ({ useTask: vi.fn(), useTaskAttempts: vi.fn(), useCancelTask: vi.fn() }))

const task: Task = { id: '11111111-1111-4111-8111-111111111111', type: 'sleep', payload: { nested: { duration_seconds: 2 } }, status: 'RUNNING', error_message: null, created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:01Z', started_at: '2026-01-01T00:00:00Z', completed_at: null, attempt_count: 1, max_retries: 2, next_attempt_at: null, worker_id: null, timeout_seconds: 60, cancellation_requested_at: null }
const taskQuery = (data: Task | undefined = task) => ({ data, isPending: !data, isError: false, isFetching: false, error: null, refetch: vi.fn() })
const attemptsQuery = { data: { items: [], task: { id: task.id, status: task.status, attempt_count: 1 } }, isPending: false, isError: false, isFetching: false, error: null, refetch: vi.fn() }
const cancelMutation = { mutateAsync: vi.fn(), isPending: false }
const renderPage = () => render(<MemoryRouter initialEntries={[`/tasks/${task.id}`]}><Routes><Route path="/tasks/:taskId" element={<TaskDetailPage />} /></Routes></MemoryRouter>)

describe('TaskDetailPage', () => {
  beforeEach(() => {
    ;(useTask as Mock).mockReturnValue(taskQuery())
    ;(useTaskAttempts as Mock).mockReturnValue(attemptsQuery)
    ;(useCancelTask as Mock).mockReturnValue(cancelMutation)
    cancelMutation.mutateAsync.mockReset()
  })

  it('renders populated fields, payload JSON, and null-safe values', () => {
    renderPage()
    expect(screen.getByText('Sleep')).toBeInTheDocument()
    expect(screen.getByText(/"nested"/)).toBeInTheDocument()
    expect(screen.getAllByText('Not available').length).toBeGreaterThan(0)
    expect(screen.getByRole('button', { name: 'Cancel task' })).toBeEnabled()
  })

  it('links current Worker ownership to Worker Detail', () => {
    const workerId = '22222222-2222-4222-8222-222222222222'
    ;(useTask as Mock).mockReturnValue(taskQuery({ ...task, worker_id: workerId }))
    renderPage()
    expect(screen.getByRole('link', { name: /22222222/ })).toHaveAttribute('href', `/workers/${workerId}`)
  })

  it('announces successful creation after navigation from the form', () => {
    render(<MemoryRouter initialEntries={[{ pathname: `/tasks/${task.id}`, state: { from: '/tasks', toast: 'Task created successfully.' } }]}><Routes><Route path="/tasks/:taskId" element={<TaskDetailPage />} /></Routes></MemoryRouter>)
    expect(screen.getByText('Task created successfully.')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Back to tasks' })).toHaveAttribute('href', '/tasks')
  })

  it('disables cancellation for terminal tasks', () => {
    ;(useTask as Mock).mockReturnValue(taskQuery({ ...task, status: 'SUCCEEDED', completed_at: '2026-01-01T00:00:02Z' }))
    renderPage()
    expect(screen.getByRole('button', { name: 'Cancellation unavailable' })).toBeDisabled()
  })

  it('opens an accessible cooperative cancellation dialog and prevents duplicate submission', () => {
    ;(useCancelTask as Mock).mockReturnValue({ ...cancelMutation, isPending: true })
    renderPage()
    fireEvent.click(screen.getByRole('button', { name: 'Cancel task' }))
    expect(screen.getByRole('dialog')).toHaveTextContent('cooperative')
    expect(screen.getByRole('dialog').querySelectorAll('button')[2]).toBeDisabled()
  })

  it('shows accepted cooperative cancellation feedback', async () => {
    cancelMutation.mutateAsync.mockResolvedValue({ task: { ...task, cancellation_requested_at: '2026-01-01T00:00:02Z' }, accepted: true })
    renderPage()
    fireEvent.click(screen.getByRole('button', { name: 'Cancel task' }))
    fireEvent.click(screen.getByRole('dialog').querySelectorAll('button')[2])
    await waitFor(() => expect(screen.getByText(/waiting for worker acknowledgement/i)).toBeInTheDocument())
    expect(cancelMutation.mutateAsync).toHaveBeenCalledTimes(1)
  })

  it('shows immediate cancellation feedback', async () => {
    ;(useTask as Mock).mockReturnValue(taskQuery({ ...task, status: 'PENDING', started_at: null }))
    cancelMutation.mutateAsync.mockResolvedValue({ task: { ...task, status: 'CANCELLED' }, accepted: false })
    renderPage()
    fireEvent.click(screen.getByRole('button', { name: 'Cancel task' }))
    fireEvent.click(screen.getByRole('dialog').querySelectorAll('button')[2])
    await waitFor(() => expect(screen.getByText('Task cancelled before execution.')).toBeInTheDocument())
  })

  it('refetches and reports cancellation conflicts', async () => {
    const refetch = vi.fn()
    ;(useTask as Mock).mockReturnValue({ ...taskQuery(), refetch })
    cancelMutation.mutateAsync.mockRejectedValue(new ApiError(409, 'TASK_NOT_CANCELLABLE', 'task is already in a terminal state'))
    renderPage()
    fireEvent.click(screen.getByRole('button', { name: 'Cancel task' }))
    fireEvent.click(screen.getByRole('dialog').querySelectorAll('button')[2])
    await waitFor(() => expect(screen.getByText('task is already in a terminal state')).toBeInTheDocument())
    expect(refetch).toHaveBeenCalled()
  })

  it('reports network failures without changing task state', async () => {
    cancelMutation.mutateAsync.mockRejectedValue(new ApiError(0, 'API_UNREACHABLE', 'Unable to reach the TaskFlow API'))
    renderPage()
    fireEvent.click(screen.getByRole('button', { name: 'Cancel task' }))
    fireEvent.click(screen.getByRole('dialog').querySelectorAll('button')[2])
    await waitFor(() => expect(screen.getByText('Unable to reach the TaskFlow API')).toBeInTheDocument())
    expect(screen.getAllByText('RUNNING').length).toBeGreaterThan(0)
  })

  it('renders malformed or missing task errors', () => {
    ;(useTask as Mock).mockReturnValue({ ...taskQuery(undefined), isPending: false, isError: true, error: new Error('missing') })
    renderPage()
    expect(screen.getByRole('alert')).toHaveTextContent('API disconnected')
  })
})
