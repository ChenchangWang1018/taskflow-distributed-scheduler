import { describe, expect, it } from 'vitest'
import { calculateSuccessRate, formatDuration, formatRelativeTime, formatTimestamp, safePercentage } from './format'

describe('dashboard formatting', () => {
  it('calculates success rate across terminal outcomes', () => expect(calculateSuccessRate(8, 1, 1)).toBe(80))
  it('returns zero without terminal tasks', () => expect(calculateSuccessRate(0, 0, 0)).toBe(0))
  it('handles invalid timestamps safely', () => expect(formatTimestamp('not-a-date')).toBe('Unknown'))
  it('formats relative time using the supplied clock', () => expect(formatRelativeTime('2026-01-01T11:59:00Z', Date.parse('2026-01-01T12:00:00Z'))).toBe('1 minute ago'))
  it('never returns a negative duration', () => expect(formatDuration('2026-01-01T12:00:02Z', '2026-01-01T12:00:01Z')).toBe('0ms'))
  it('handles nullable and invalid duration timestamps', () => {
    expect(formatDuration(null, null)).toBe('Not started')
    expect(formatDuration('invalid', null)).toBe('Unknown duration')
  })
  it('clamps safe percentages and handles zero totals', () => {
    expect(safePercentage(2, 0)).toBe(0)
    expect(safePercentage(12, 10)).toBe(100)
  })
})
