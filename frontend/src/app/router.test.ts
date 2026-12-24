import { describe, expect, it } from 'vitest'
import { buildUrl, parseUrl, type UrlState } from './router'

describe('router parseUrl / buildUrl', () => {
  it('defaults root and unknown paths to governance', () => {
    const root = parseUrl('/', '')
    expect(root.page).toBe('governance')
    expect(root.layer).toBe('status')
    expect(root.rangeMin).toBe(45)
    expect(root.city).toBe('all')
    expect(root.windowDays).toBe(30)
    expect(root.kiosk).toBe(false)
    expect(root.playlistSec).toBe(0)
    expect(root.scan).toBe(false)

    expect(parseUrl('/unknown/path', '').page).toBe('governance')
  })

  it('parses mobile field inspection route and decodes inspection id', () => {
    const st = parseUrl('/m/inspect/ins%20demo-01/', '')
    expect(st.page).toBe('mobile_inspect')
    expect(st.inspectionId).toBe('ins demo-01')

    expect(buildUrl(st)).toBe('/m/inspect/ins%20demo-01')
  })

  it('parses public read-only snapshot route', () => {
    const st = parseUrl('/snapshot/tok_abc123', '')
    expect(st.page).toBe('snapshot')
    expect(st.snapshotToken).toBe('tok_abc123')
    expect(buildUrl(st)).toBe('/snapshot/tok_abc123')
  })

  it('parses room route with rack, device, port, scan, layer, range, and Grafana variables', () => {
    const st = parseUrl(
      '/rooms/room-bj-01',
      '?rack=rk-1&device=dev-9&port=ge-0-1&layer=power&range=120&city=%E4%B8%8A%E6%B5%B7&risk=priority&days=90&kiosk=1&playlist=30&scan=1',
    )
    expect(st).toEqual<UrlState>({
      page: 'room',
      roomId: 'room-bj-01',
      rackId: 'rk-1',
      deviceId: 'dev-9',
      portId: 'ge-0-1',
      inspectionId: '',
      snapshotToken: '',
      layer: 'power',
      rangeMin: 120,
      city: '上海',
      riskFilter: 'priority',
      windowDays: 90,
      kiosk: true,
      playlistSec: 30,
      scan: true,
    })

    const built = buildUrl(st)
    expect(built).toBe(
      '/rooms/room-bj-01?rack=rk-1&device=dev-9&port=ge-0-1&layer=power&range=120&city=%E4%B8%8A%E6%B5%B7&risk=priority&days=90&kiosk=1&playlist=30&scan=1',
    )
  })

  it('sanitizes invalid floor layer and window days', () => {
    const st = parseUrl('/rooms/room-sh', '?layer=invalid&days=999&playlist=3')
    expect(st.layer).toBe('status')
    expect(st.windowDays).toBe(30)
    expect(st.playlistSec).toBe(0)
  })

  it('round-trips all top-level governance and telemetry pages', () => {
    const pages: Array<[UrlState['page'], string]> = [
      ['welcome', '/welcome'],
      ['ledger', '/ledger'],
      ['checklists', '/checklists'],
      ['inspections', '/inspections'],
      ['rectifications', '/rectifications'],
      ['incidents', '/incidents'],
      ['wiki', '/wiki'],
      ['monitoring', '/monitoring'],
      ['alarms', '/alarms'],
      ['catalog', '/catalog'],
      ['system', '/system'],
      ['settings', '/settings'],
    ]
    for (const [page, expectedPath] of pages) {
      const parsed = parseUrl(expectedPath, '')
      expect(parsed.page).toBe(page)
      expect(buildUrl(parsed)).toBe(expectedPath)
    }
  })
})
