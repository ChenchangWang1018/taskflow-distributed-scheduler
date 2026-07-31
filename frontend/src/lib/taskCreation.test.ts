import { describe, expect, it } from 'vitest'

import {
  parseJSONPayload,
  taskPresets,
  validateCreationForm,
  validateMaxRetries,
  validateTaskPayload,
  validateTimeoutSeconds,
} from './taskCreation'

describe('task creation validation', () => {
  it('parses JSON objects and rejects malformed JSON and arrays', () => {
    expect(parseJSONPayload('{"duration_seconds": 3}')).toEqual({ payload: { duration_seconds: 3 } })
    expect(parseJSONPayload('{oops')).toEqual({ error: 'Payload must contain valid JSON.' })
    expect(parseJSONPayload('[1, 2]')).toEqual({ error: 'Payload must be a JSON object.' })
    expect(parseJSONPayload('null')).toEqual({ error: 'Payload must be a JSON object.' })
  })

  it('enforces retry integer and range rules', () => {
    expect(validateMaxRetries('0')).toEqual({ value: 0 })
    expect(validateMaxRetries('10')).toEqual({ value: 10 })
    expect(validateMaxRetries('-1').error).toMatch(/0 and 10/)
    expect(validateMaxRetries('1.5').error).toMatch(/whole number/)
  })

  it('enforces per-attempt timeout integer and range rules', () => {
    expect(validateTimeoutSeconds('1')).toEqual({ value: 1 })
    expect(validateTimeoutSeconds('3600')).toEqual({ value: 3600 })
    expect(validateTimeoutSeconds('0').error).toMatch(/1 and 3600/)
    expect(validateTimeoutSeconds('3601').error).toMatch(/1 and 3600/)
  })

  it('matches backend sleep payload validation', () => {
    expect(validateTaskPayload('sleep', { duration_seconds: 1 })).toBeUndefined()
    expect(validateTaskPayload('sleep', {})).toMatch(/required/)
    expect(validateTaskPayload('sleep', { duration_seconds: 31 })).toMatch(/1 and 30/)
    expect(validateTaskPayload('sleep', { duration_seconds: 1.5 })).toMatch(/integer/)
  })

  it('matches backend flaky payload validation', () => {
    expect(validateTaskPayload('flaky', { fail_until_attempt: 1 })).toBeUndefined()
    expect(validateTaskPayload('flaky', { fail_until_attempt: 11, duration_seconds: 30 })).toBeUndefined()
    expect(validateTaskPayload('flaky', { fail_until_attempt: 0 })).toMatch(/1 and 11/)
    expect(validateTaskPayload('flaky', { fail_until_attempt: 1, duration_seconds: 31 })).toMatch(/0 and 30/)
  })

  it('constructs the exact create request only for a valid form', () => {
    expect(validateCreationForm({ type: 'sleep', payloadText: '{"duration_seconds":2,"note":"kept"}', maxRetries: '3', timeoutSeconds: '20' }).request).toEqual({
      type: 'sleep', payload: { duration_seconds: 2, note: 'kept' }, max_retries: 3, timeout_seconds: 20,
    })
    expect(validateCreationForm({ type: 'sleep', payloadText: '{}', maxRetries: '-1', timeoutSeconds: '0' }).errors).toEqual({
      payload: 'duration_seconds is required.',
      maxRetries: 'Maximum retries must be a whole number between 0 and 10.',
      timeoutSeconds: 'Timeout seconds must be a whole number between 1 and 3600.',
    })
  })
})

describe('task creation presets', () => {
  it('defines every verified preset with editable API fields', () => {
    expect(taskPresets.map((preset) => preset.id)).toEqual(['quick-success', 'long-running', 'always-fail', 'retry-success', 'timeout-demo'])
    expect(taskPresets.find((preset) => preset.id === 'quick-success')).toMatchObject({ type: 'sleep', payload: { duration_seconds: 1 }, maxRetries: 0, timeoutSeconds: 10 })
    expect(taskPresets.find((preset) => preset.id === 'long-running')).toMatchObject({ payload: { duration_seconds: 25 }, timeoutSeconds: 60 })
    expect(taskPresets.find((preset) => preset.id === 'always-fail')).toMatchObject({ type: 'always_fail', maxRetries: 0 })
    expect(taskPresets.find((preset) => preset.id === 'retry-success')).toMatchObject({ type: 'flaky', payload: { fail_until_attempt: 1 }, maxRetries: 1 })
    expect(taskPresets.find((preset) => preset.id === 'timeout-demo')).toMatchObject({ payload: { duration_seconds: 10 }, timeoutSeconds: 2 })
  })
})
