import { afterEach, describe, expect, it, vi } from 'vitest'

import { apiFetch } from './client'

afterEach(() => vi.unstubAllGlobals())

describe('apiFetch', () => {
  it('preserves structured backend errors', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({
      error: { code: 'INVALID_FILTER', message: 'Status is invalid', details: { status: 'unknown' } },
    }), { status: 400 })))

    const request = apiFetch('/api/stats')
    await expect(request).rejects.toMatchObject({
      status: 400,
      code: 'INVALID_FILTER',
      message: 'Status is invalid',
      details: { status: 'unknown' },
    })
  })

  it('returns a safe unreachable error for network failures', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('network details')))

    await expect(apiFetch('/api/stats')).rejects.toMatchObject({
      status: 0,
      code: 'API_UNREACHABLE',
      message: 'Unable to reach the TaskFlow API',
    })
  })

  it('preserves legacy string error messages used by task detail', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify({ error: 'task not found' }), { status: 404 })))
    await expect(apiFetch('/api/tasks/missing')).rejects.toMatchObject({ status: 404, message: 'task not found' })
  })
})
