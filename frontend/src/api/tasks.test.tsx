import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, renderHook } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import type { Task } from '../types/api'
import { taskKeys, useCancelTask, useCreateTask } from './tasks'

afterEach(() => vi.unstubAllGlobals())

describe('task cancellation query behavior', () => {
  it('recognizes accepted cancellation and invalidates every consumer', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({ id: 'task-id', status: 'RUNNING' }), { status: 202 })))
    const client = new QueryClient({ defaultOptions: { mutations: { retry: false } } })
    const invalidate = vi.spyOn(client, 'invalidateQueries').mockResolvedValue()
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>
    const { result } = renderHook(() => useCancelTask('task-id'), { wrapper })
    let accepted = false
    await act(async () => { accepted = (await result.current.mutateAsync()).accepted })
    expect(accepted).toBe(true)
    expect(invalidate).toHaveBeenCalledWith({ queryKey: taskKeys.detail('task-id') })
    expect(invalidate).toHaveBeenCalledWith({ queryKey: taskKeys.attempts('task-id') })
    expect(invalidate).toHaveBeenCalledWith({ queryKey: taskKeys.lists() })
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['tasks', 'recent'] })
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['system-stats'] })
  })
})

describe('task creation query behavior', () => {
  it('posts the exact request, caches the response, and invalidates every list consumer', async () => {
    const created: Task = { id: 'created-id', type: 'sleep', payload: { duration_seconds: 1 }, status: 'PENDING', error_message: null, created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z', started_at: null, completed_at: null, attempt_count: 0, max_retries: 0, next_attempt_at: null, worker_id: null, timeout_seconds: 10, cancellation_requested_at: null }
    const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify(created), { status: 201 }))
    vi.stubGlobal('fetch', fetchMock)
    const client = new QueryClient({ defaultOptions: { mutations: { retry: false } } })
    const invalidate = vi.spyOn(client, 'invalidateQueries').mockResolvedValue()
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>
    const { result } = renderHook(() => useCreateTask(), { wrapper })
    const request = { type: 'sleep' as const, payload: { duration_seconds: 1 }, max_retries: 0, timeout_seconds: 10 }
    await act(async () => { await result.current.mutateAsync(request) })
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(fetchMock.mock.calls[0][0]).toBe('http://localhost:8080/api/tasks')
    expect(fetchMock.mock.calls[0][1]).toMatchObject({ method: 'POST', body: JSON.stringify(request) })
    expect(client.getQueryData(taskKeys.detail(created.id))).toEqual(created)
    expect(invalidate).toHaveBeenCalledWith({ queryKey: taskKeys.lists() })
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['tasks', 'recent'] })
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ['system-stats'] })
  })
})
