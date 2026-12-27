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
