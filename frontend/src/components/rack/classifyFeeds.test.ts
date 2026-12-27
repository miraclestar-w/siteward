import { describe, expect, it } from 'vitest'
import { classifyFeeds } from './classifyFeeds'

describe('registered power feeds', () => {
  const main = { upstream_ups_id: 'ups-a' }
  const standby = { upstream_ups_id: 'ups-b' }

  it('distinguishes missing mappings and either single feed', () => {
    expect(classifyFeeds().kind).toBe('unknown')
    expect(classifyFeeds({}, {}).kind).toBe('unknown')
    expect(classifyFeeds(main, {}).kind).toBe('unknown')
    expect(classifyFeeds(main).label).toBe('A 单路供电')
    expect(classifyFeeds(undefined, standby).label).toBe('B 单路供电')
  })

  it('never indicates independent sources for known shared equipment', () => {
    expect(classifyFeeds(main, main).kind).toBe('shared')
    expect(classifyFeeds({ ...main, upstream_pdu_id: 'shared' }, { ...standby, upstream_pdu_id: 'shared' }).kind).toBe('shared')
    expect(classifyFeeds(main, standby).kind).toBe('dual')
  })
})
