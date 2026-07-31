import { describe, expect, it } from 'vitest'

import { formatAttemptDuration, isTaskCancellable, pageOffset, shortenUUID } from './tasks'

describe('task utilities', () => {
  it('calculates offset from a one-based page', () => expect(pageOffset(3, 20)).toBe(40))
  it('shortens UUIDs without changing null display', () => {
    expect(shortenUUID('11111111-1111-4111-8111-111111111111')).toBe('11111111…1111')
    expect(shortenUUID(null)).toBe('—')
  })
  it('limits cancellation to active lifecycle states', () => {
    expect(isTaskCancellable('PENDING')).toBe(true)
    expect(isTaskCancellable('RUNNING')).toBe(true)
    expect(isTaskCancellable('SUCCEEDED')).toBe(false)
  })
  it('formats backend and derived attempt durations safely', () => {
    expect(formatAttemptDuration(428)).toBe('428 ms')
    expect(formatAttemptDuration(1_200)).toBe('1.2 s')
    expect(formatAttemptDuration(65_000)).toBe('1m 05s')
    expect(formatAttemptDuration(-5)).toBe('0 ms')
    expect(formatAttemptDuration(null, '2026-01-01T00:00:02Z', '2026-01-01T00:00:01Z')).toBe('0 ms')
  })
})
