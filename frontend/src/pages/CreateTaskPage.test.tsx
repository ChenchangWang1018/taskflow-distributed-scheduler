import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi, type Mock } from 'vitest'

import { ApiError } from '../api/client'
import { useCreateTask } from '../api/tasks'
import type { Task } from '../types/api'
import { CreateTaskPage } from './CreateTaskPage'

vi.mock('../api/tasks', () => ({ useCreateTask: vi.fn() }))

const created: Task = { id: '11111111-1111-4111-8111-111111111111', type: 'sleep', payload: { duration_seconds: 1 }, status: 'PENDING', error_message: null, created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z', started_at: null, completed_at: null, attempt_count: 0, max_retries: 0, next_attempt_at: null, worker_id: null, timeout_seconds: 10, cancellation_requested_at: null }
const mutateAsync = vi.fn()

function Destination() { const location = useLocation(); return <div>Task detail destination {location.pathname} {(location.state as { toast?: string } | null)?.toast}</div> }
function renderPage() {
  return render(<MemoryRouter initialEntries={['/tasks/new']}><Routes><Route path="/tasks/new" element={<CreateTaskPage />} /><Route path="/tasks/:taskId" element={<Destination />} /><Route path="/tasks" element={<div>Tasks destination</div>} /></Routes></MemoryRouter>)
}

describe('CreateTaskPage', () => {
  beforeEach(() => {
    mutateAsync.mockReset().mockResolvedValue(created)
    ;(useCreateTask as Mock).mockReturnValue({ mutateAsync, isPending: false })
  })

  it('renders every required field and navigation action', () => {
    renderPage()
    expect(screen.getByLabelText('Task type')).toBeInTheDocument()
    expect(screen.getByLabelText('Payload')).toBeInTheDocument()
    expect(screen.getByLabelText('Maximum retries')).toBeInTheDocument()
    expect(screen.getByLabelText('Timeout seconds')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Back to Tasks' })).toHaveAttribute('href', '/tasks')
  })

  it.each([
    ['Quick success', 'sleep', '1', '0', '10'],
    ['Long-running', 'sleep', '25', '0', '60'],
    ['Always fail', 'always_fail', '1', '0', '10'],
    ['Retry then succeed', 'flaky', 'fail_until_attempt', '1', '10'],
    ['Timeout demo', 'sleep', '10', '0', '2'],
  ])('applies the %s preset without submitting', (name, type, payloadValue, retries, timeout) => {
    renderPage()
    fireEvent.click(screen.getByRole('button', { name: new RegExp(`^${name}`) }))
    expect(screen.getByLabelText('Task type')).toHaveValue(type)
    expect((screen.getByLabelText('Payload') as HTMLTextAreaElement).value).toContain(payloadValue)
    expect(screen.getByLabelText('Maximum retries')).toHaveValue(Number(retries))
    expect(screen.getByLabelText('Timeout seconds')).toHaveValue(Number(timeout))
    expect(mutateAsync).not.toHaveBeenCalled()
  })

  it('blocks malformed JSON, focuses its field, and displays validation errors', async () => {
    renderPage()
    fireEvent.change(screen.getByLabelText('Payload'), { target: { value: '{bad' } })
    fireEvent.change(screen.getByLabelText('Maximum retries'), { target: { value: '-1' } })
    fireEvent.change(screen.getByLabelText('Timeout seconds'), { target: { value: '0' } })
    fireEvent.click(screen.getByRole('button', { name: 'Create Task' }))
    expect((await screen.findAllByText('Payload must contain valid JSON.')).length).toBeGreaterThan(0)
    expect(screen.getByText(/Maximum retries must be a whole number/)).toBeInTheDocument()
    expect(screen.getByText(/Timeout seconds must be a whole number/)).toBeInTheDocument()
    expect(screen.getByLabelText('Payload')).toHaveFocus()
    expect(mutateAsync).not.toHaveBeenCalled()
  })

  it('submits the exact API shape and navigates with success feedback', async () => {
    renderPage()
    fireEvent.click(screen.getByRole('button', { name: 'Create Task' }))
    await waitFor(() => expect(mutateAsync).toHaveBeenCalledWith({ type: 'sleep', payload: { duration_seconds: 1 }, max_retries: 0, timeout_seconds: 10 }))
    expect(await screen.findByText(new RegExp(`Task detail destination /tasks/${created.id}`))).toBeInTheDocument()
    expect(screen.getByText(/Task created successfully/)).toBeInTheDocument()
  })

  it('prevents duplicate submission while the first request is unresolved', () => {
    mutateAsync.mockReturnValue(new Promise(() => undefined))
    renderPage()
    const submit = screen.getByRole('button', { name: 'Create Task' })
    fireEvent.click(submit); fireEvent.click(submit)
    expect(mutateAsync).toHaveBeenCalledTimes(1)
  })

  it.each([
    [new ApiError(0, 'API_UNREACHABLE', 'Unable to reach the TaskFlow API'), 'Unable to reach the TaskFlow API'],
    [new ApiError(400, 'HTTP_ERROR', 'duration_seconds must be an integer between 1 and 30'), 'duration_seconds must be an integer between 1 and 30'],
  ])('retains form contents after a submission error', async (error, message) => {
    mutateAsync.mockRejectedValue(error)
    renderPage()
    fireEvent.change(screen.getByLabelText('Payload'), { target: { value: '{"duration_seconds":4,"note":"retain me"}' } })
    fireEvent.click(screen.getByRole('button', { name: 'Create Task' }))
    expect(await screen.findByText(message)).toBeInTheDocument()
    expect((screen.getByLabelText('Payload') as HTMLTextAreaElement).value).toContain('retain me')
  })

  it('returns to the Tasks page without cancelling a backend task', () => {
    renderPage(); fireEvent.click(screen.getByRole('button', { name: 'Return to Tasks' }))
    expect(screen.getByText('Tasks destination')).toBeInTheDocument(); expect(mutateAsync).not.toHaveBeenCalled()
  })
})
