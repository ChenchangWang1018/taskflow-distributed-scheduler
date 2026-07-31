import type { StructuredError } from '../types/api'

const baseURL = (import.meta.env.VITE_API_BASE_URL || 'http://localhost:8080').replace(/\/$/, '')

export class ApiError extends Error {
  constructor(public readonly status: number, public readonly code: string, message: string, public readonly details?: Record<string, string>) {
    super(message)
    this.name = 'ApiError'
  }
}

export async function apiFetchResponse<T>(path: string, options: RequestInit = {}): Promise<{ data: T; status: number }> {
  let response: Response
  try { response = await fetch(`${baseURL}${path}`, { ...options, headers: { Accept: 'application/json', ...options.headers } }) }
  catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') throw error
    throw new ApiError(0, 'API_UNREACHABLE', 'Unable to reach the TaskFlow API')
  }
  const text = await response.text()
  let body: unknown
  try { body = text ? JSON.parse(text) : null } catch { body = null }
  if (!response.ok) {
    const structured = body as StructuredError | null
    const error = structured?.error
    throw new ApiError(response.status, typeof error === 'object' ? error.code ?? 'HTTP_ERROR' : 'HTTP_ERROR', typeof error === 'string' ? error : error?.message ?? `Request failed with status ${response.status}`, typeof error === 'object' ? error.details : undefined)
  }
  if (body === null) throw new ApiError(response.status, 'INVALID_RESPONSE', 'The API returned an empty or invalid response')
  return { data: body as T, status: response.status }
}

export async function apiFetch<T>(path: string, signal?: AbortSignal): Promise<T> {
  return (await apiFetchResponse<T>(path, { signal })).data
}
