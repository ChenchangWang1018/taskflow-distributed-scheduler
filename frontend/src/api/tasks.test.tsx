import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, renderHook } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { taskKeys, useCancelTask } from './tasks'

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
