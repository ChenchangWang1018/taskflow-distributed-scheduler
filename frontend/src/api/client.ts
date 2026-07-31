import type { StructuredError } from '../types/api'

const baseURL = (import.meta.env.VITE_API_BASE_URL || 'http://localhost:8080').replace(/\/$/, '')

export class ApiError extends Error {
  constructor(public readonly status: number, public readonly code: string, message: string, public readonly details?: Record<string, string>) {
    super(message)
    this.name = 'ApiError'
  }
}

export async function apiFetch<T>(path: string, signal?: AbortSignal): Promise<T> {
  let response: Response
  try { response = await fetch(`${baseURL}${path}`, { signal, headers: { Accept: 'application/json' } }) }
  catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') throw error
    throw new ApiError(0, 'API_UNREACHABLE', 'Unable to reach the TaskFlow API')
  }
  const text = await response.text()
  let body: unknown
  try { body = text ? JSON.parse(text) : null } catch { body = null }
  if (!response.ok) {
    const structured = body as StructuredError | null
    throw new ApiError(response.status, structured?.error?.code ?? 'HTTP_ERROR', structured?.error?.message ?? `Request failed with status ${response.status}`, structured?.error?.details)
  }
  if (body === null) throw new ApiError(response.status, 'INVALID_RESPONSE', 'The API returned an empty or invalid response')
  return body as T
}
