import { expect, it } from 'vitest'
import { configDiff } from './configDiff'

it('shows reordered lines and removal of duplicate lines', () => {
  expect(configDiff('first\nsecond', 'second\nfirst').filter((line) => line.sign !== ' ')).toHaveLength(2)
  expect(configDiff('first\nfirst\nsecond', 'first\nsecond').filter((line) => line.sign === '-')).toEqual([{ sign: '-', text: 'first' }])
})
