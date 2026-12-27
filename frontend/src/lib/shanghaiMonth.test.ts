import { describe, expect, it } from 'vitest'
import { shanghaiMonth } from './shanghaiMonth'

describe('Shanghai report month', () => {
  it('advances at the Shanghai month boundary', () => {
    expect(shanghaiMonth(new Date('2026-11-30T16:15:00Z'))).toBe('2026-12')
    expect(shanghaiMonth(new Date('2026-11-30T15:59:59Z'))).toBe('2026-11')
  })
})
