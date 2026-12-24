import { useCallback, useEffect, useRef, useState } from 'react'

export type RoutePage =
  | 'welcome'
  | 'governance'
  | 'snapshot'
  | 'ledger'
  | 'checklists'
  | 'inspections'
  | 'mobile_inspect'
  | 'rectifications'
  | 'incidents'
  | 'wiki'
  | 'monitoring'
  | 'room'
  | 'alarms'
  | 'catalog'
  | 'system'
  | 'settings'

export type FloorLayer = 'status' | 'temp' | 'power' | 'u'
export type RiskFilterMode = 'all' | 'priority'

export interface UrlState {
  page: RoutePage
  roomId: string
  rackId: string
  deviceId: string
  portId: string
  inspectionId: string
  snapshotToken: string
  layer: FloorLayer
  rangeMin: number
  // Grafana-style global template variables & TV kiosk controls
  city: string
  riskFilter: RiskFilterMode
  windowDays: number
  kiosk: boolean
  playlistSec: number
  scan: boolean
}

const VALID_WINDOWS = new Set([7, 30, 90, 180])

export function parseUrl(
  rawPath: string = window.location.pathname,
  rawSearch: string = window.location.search,
): UrlState {
  const path = rawPath.length > 1 ? rawPath.replace(/\/+$/, '') : rawPath
  const sp = new URLSearchParams(rawSearch)

  let page: RoutePage = 'governance'
  let roomId = ''
  let inspectionId = sp.get('inspection') || ''
  let snapshotToken = ''

  if (path === '/welcome') {
    page = 'welcome'
  } else if (path.startsWith('/snapshot/')) {
    page = 'snapshot'
    snapshotToken = decodeURIComponent(path.slice('/snapshot/'.length).split('/')[0] || '')
  } else if (path.startsWith('/m/inspect/')) {
    page = 'mobile_inspect'
    inspectionId = decodeURIComponent(path.slice('/m/inspect/'.length).split('/')[0] || '')
  } else if (path === '/ledger') {
    page = 'ledger'
  } else if (path === '/checklists') {
    page = 'checklists'
  } else if (path === '/inspections') {
    page = 'inspections'
  } else if (path === '/rectifications') {
    page = 'rectifications'
  } else if (path === '/incidents') {
    page = 'incidents'
  } else if (path === '/wiki') {
    page = 'wiki'
  } else if (path === '/monitoring') {
    page = 'monitoring'
  } else if (path.startsWith('/rooms/')) {
    page = 'room'
    roomId = decodeURIComponent(path.slice('/rooms/'.length).split('/')[0] || '')
  } else if (path === '/rooms') {
    page = 'room'
  } else if (path === '/alarms') {
    page = 'alarms'
  } else if (path === '/catalog') {
    page = 'catalog'
  } else if (path === '/system') {
    page = 'system'
  } else if (path === '/settings') {
    page = 'settings'
  }

  const rawLayer = sp.get('layer')
  const layer: FloorLayer =
    rawLayer === 'temp' || rawLayer === 'power' || rawLayer === 'u' ? rawLayer : 'status'

  const rawRisk = sp.get('risk')
  const riskFilter: RiskFilterMode = rawRisk === 'priority' ? 'priority' : 'all'

  const rawDays = Number(sp.get('days'))
  const windowDays = VALID_WINDOWS.has(rawDays) ? rawDays : 30

  const rawKiosk = sp.get('kiosk')
  const kiosk = rawKiosk === '1' || rawKiosk === 'true' || rawKiosk === 'tv'

  const rawPlaylist = Number(sp.get('playlist'))
  const playlistSec = Number.isFinite(rawPlaylist) && rawPlaylist >= 10 && rawPlaylist <= 300 ? Math.floor(rawPlaylist) : 0

  const rawScan = sp.get('scan')
  const scan = rawScan === '1' || rawScan === 'true'

  return {
    page,
    roomId,
    rackId: sp.get('rack') || '',
    deviceId: sp.get('device') || '',
    portId: sp.get('port') || '',
    inspectionId,
    snapshotToken,
    layer,
    rangeMin: Number(sp.get('range')) || 45,
    city: sp.get('city') || 'all',
    riskFilter,
    windowDays,
    kiosk,
    playlistSec,
    scan,
  }
}

export function buildUrl(next: UrlState): string {
  let pathname = '/'
  switch (next.page) {
    case 'welcome':
      pathname = '/welcome'
      break
    case 'snapshot':
      pathname = `/snapshot/${encodeURIComponent(next.snapshotToken)}`
      break
    case 'ledger':
      pathname = '/ledger'
      break
    case 'checklists':
      pathname = '/checklists'
      break
    case 'inspections':
      pathname = '/inspections'
      break
    case 'mobile_inspect':
      pathname = `/m/inspect/${encodeURIComponent(next.inspectionId)}`
      break
    case 'rectifications':
      pathname = '/rectifications'
      break
    case 'incidents':
      pathname = '/incidents'
      break
    case 'wiki':
      pathname = '/wiki'
      break
    case 'monitoring':
      pathname = '/monitoring'
      break
    case 'room':
      pathname = next.roomId ? `/rooms/${encodeURIComponent(next.roomId)}` : '/rooms'
      break
    case 'alarms':
      pathname = '/alarms'
      break
    case 'catalog':
      pathname = '/catalog'
      break
    case 'system':
      pathname = '/system'
      break
    case 'settings':
      pathname = '/settings'
      break
  }

  const sp = new URLSearchParams()
  if (next.rackId) sp.set('rack', next.rackId)
  if (next.deviceId) sp.set('device', next.deviceId)
  if (next.portId) sp.set('port', next.portId)
  if (next.page === 'inspections' && next.inspectionId) sp.set('inspection', next.inspectionId)
  if (next.page === 'room' && next.layer !== 'status') sp.set('layer', next.layer)
  if (next.rangeMin !== 45) sp.set('range', String(next.rangeMin))
  if (next.city && next.city !== 'all') sp.set('city', next.city)
  if (next.riskFilter !== 'all') sp.set('risk', next.riskFilter)
  if (next.windowDays !== 30) sp.set('days', String(next.windowDays))
  if (next.kiosk) sp.set('kiosk', '1')
  if (next.playlistSec > 0) sp.set('playlist', String(next.playlistSec))
  if (next.scan) sp.set('scan', '1')

  const qs = sp.toString()
  return qs ? `${pathname}?${qs}` : pathname
}

export function useUrlRouter() {
  const [state, setState] = useState<UrlState>(parseUrl)
  const stateRef = useRef<UrlState>(state)
  stateRef.current = state

  useEffect(() => {
    const onPop = () => setState(parseUrl())
    window.addEventListener('popstate', onPop)
    return () => window.removeEventListener('popstate', onPop)
  }, [])

  const navigate = useCallback((patch: Partial<UrlState>, replace = false) => {
    const next: UrlState = { ...stateRef.current, ...patch }
    stateRef.current = next
    const url = buildUrl(next)
    if (replace) {
      window.history.replaceState(null, '', url)
    } else {
      window.history.pushState(null, '', url)
    }
    setState(next)
  }, [])

  return { state, navigate }
}
