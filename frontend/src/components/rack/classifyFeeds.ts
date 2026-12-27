import type { RoomPowerFeed } from '../../api/types'

type Feed = Pick<RoomPowerFeed, 'upstream_ups_id' | 'upstream_pdu_id'>

export function classifyFeeds(feedA?: Feed, feedB?: Feed) {
  const unknown = { kind: 'unknown', label: '供电关系未知', color: '#64748b' }
  if (!feedA && !feedB) return unknown
  if (!feedA || !feedB) return { kind: 'single', label: `${feedA ? 'A' : 'B'} 单路供电`, color: '#f59e0b' }
  if (feedA.upstream_pdu_id && feedA.upstream_pdu_id === feedB.upstream_pdu_id) {
    return { kind: 'shared', label: '伪双路(同PDU)', color: '#f43f5e' }
  }
  if (!feedA.upstream_ups_id || !feedB.upstream_ups_id) return unknown
  if (feedA.upstream_ups_id === feedB.upstream_ups_id) {
    return { kind: 'shared', label: '伪双路(同UPS)', color: '#f43f5e' }
  }
  return { kind: 'dual', label: 'A/B 不同UPS', color: '#10b981' }
}
