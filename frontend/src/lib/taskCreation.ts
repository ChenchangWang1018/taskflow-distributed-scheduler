import type { BuiltInTaskType, CreateTaskRequest } from '../types/api'

export interface TaskTypeDefinition {
  value: BuiltInTaskType
  label: string
  description: string
  examplePayload: Record<string, unknown>
}

export interface TaskPreset {
  id: 'quick-success' | 'long-running' | 'always-fail' | 'retry-success' | 'timeout-demo'
  name: string
  description: string
  type: BuiltInTaskType
  payload: Record<string, unknown>
  maxRetries: number
  timeoutSeconds: number
}

export interface CreationFormValues {
  type: BuiltInTaskType
  payloadText: string
  maxRetries: string
  timeoutSeconds: string
}

export interface CreationFormErrors {
  type?: string
  payload?: string
  maxRetries?: string
  timeoutSeconds?: string
}

export const taskTypeDefinitions: TaskTypeDefinition[] = [
  { value: 'sleep', label: 'Sleep', description: 'Waits for the configured duration, then succeeds.', examplePayload: { duration_seconds: 3 } },
  { value: 'flaky', label: 'Flaky', description: 'Fails through a chosen attempt, then succeeds.', examplePayload: { fail_until_attempt: 1, duration_seconds: 1 } },
  { value: 'always_fail', label: 'Always fail', description: 'Waits for an optional duration, then intentionally fails.', examplePayload: { duration_seconds: 1 } },
]

export const taskPresets: TaskPreset[] = [
  { id: 'quick-success', name: 'Quick success', description: 'A one-second task that should finish successfully.', type: 'sleep', payload: { duration_seconds: 1 }, maxRetries: 0, timeoutSeconds: 10 },
  { id: 'long-running', name: 'Long-running', description: 'A 25-second task useful for observing RUNNING state and cancellation.', type: 'sleep', payload: { duration_seconds: 25 }, maxRetries: 0, timeoutSeconds: 60 },
  { id: 'always-fail', name: 'Always fail', description: 'An intentional execution failure with no retry.', type: 'always_fail', payload: { duration_seconds: 1 }, maxRetries: 0, timeoutSeconds: 10 },
  { id: 'retry-success', name: 'Retry then succeed', description: 'Fails attempt one, retries once, then succeeds.', type: 'flaky', payload: { fail_until_attempt: 1, duration_seconds: 1 }, maxRetries: 1, timeoutSeconds: 10 },
  { id: 'timeout-demo', name: 'Timeout demo', description: 'A ten-second task with a two-second per-attempt timeout.', type: 'sleep', payload: { duration_seconds: 10 }, maxRetries: 0, timeoutSeconds: 2 },
]

export const defaultTaskPreset = taskPresets[0]

export function prettyPayload(payload: Record<string, unknown>): string {
  return JSON.stringify(payload, null, 2)
}

export function parseJSONPayload(raw: string): { payload?: Record<string, unknown>; error?: string } {
  if (!raw.trim()) return { error: 'Payload is required.' }
  let value: unknown
  try { value = JSON.parse(raw) }
  catch { return { error: 'Payload must contain valid JSON.' } }
  if (value === null || Array.isArray(value) || typeof value !== 'object') {
    return { error: 'Payload must be a JSON object.' }
  }
  return { payload: value as Record<string, unknown> }
}

function integerField(value: unknown, name: string, minimum: number, maximum: number, required: boolean): string | undefined {
  if (value === undefined || value === null) return required ? `${name} is required.` : undefined
  if (typeof value !== 'number' || !Number.isInteger(value) || value < minimum || value > maximum) {
    return `${name} must be an integer between ${minimum} and ${maximum}.`
  }
}

export function validateTaskPayload(type: BuiltInTaskType, payload: Record<string, unknown>): string | undefined {
  if (type === 'sleep') return integerField(payload.duration_seconds, 'duration_seconds', 1, 30, true)
  if (type === 'flaky') {
    return integerField(payload.fail_until_attempt, 'fail_until_attempt', 1, 11, true)
      ?? integerField(payload.duration_seconds, 'duration_seconds', 0, 30, false)
  }
  return integerField(payload.duration_seconds, 'duration_seconds', 0, 30, false)
}

function parseIntegerInput(raw: string, name: string, minimum: number, maximum: number): { value?: number; error?: string } {
  if (!/^\d+$/.test(raw.trim())) return { error: `${name} must be a whole number between ${minimum} and ${maximum}.` }
  const value = Number(raw)
  if (!Number.isSafeInteger(value) || value < minimum || value > maximum) {
    return { error: `${name} must be a whole number between ${minimum} and ${maximum}.` }
  }
  return { value }
}

export function validateMaxRetries(raw: string) { return parseIntegerInput(raw, 'Maximum retries', 0, 10) }
export function validateTimeoutSeconds(raw: string) { return parseIntegerInput(raw, 'Timeout seconds', 1, 3600) }

export function validateCreationForm(values: CreationFormValues): { request?: CreateTaskRequest; errors: CreationFormErrors } {
  const errors: CreationFormErrors = {}
  const parsed = parseJSONPayload(values.payloadText)
  if (parsed.error) errors.payload = parsed.error
  else if (parsed.payload) errors.payload = validateTaskPayload(values.type, parsed.payload)

  const retries = validateMaxRetries(values.maxRetries)
  const timeout = validateTimeoutSeconds(values.timeoutSeconds)
  if (retries.error) errors.maxRetries = retries.error
  if (timeout.error) errors.timeoutSeconds = timeout.error

  if (Object.values(errors).some(Boolean) || !parsed.payload || retries.value === undefined || timeout.value === undefined) {
    return { errors }
  }
  return {
    errors,
    request: { type: values.type, payload: parsed.payload, max_retries: retries.value, timeout_seconds: timeout.value },
  }
}
