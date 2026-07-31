import { describe, expect, it } from 'vitest'
import { calculateSuccessRate, formatTimestamp } from './format'

describe('dashboard formatting', () => {
  it('calculates success rate across terminal outcomes', () => expect(calculateSuccessRate(8, 1, 1)).toBe(80))
  it('returns zero without terminal tasks', () => expect(calculateSuccessRate(0, 0, 0)).toBe(0))
  it('handles invalid timestamps safely', () => expect(formatTimestamp('not-a-date')).toBe('Unknown'))
})
