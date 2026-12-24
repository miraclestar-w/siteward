import type { Device, Rack } from '../../api/types'

export type RoomShapeKind = 'rect' | 'l_tr' | 'l_br' | 'l_tl' | 'l_bl'

export interface FloorplanUtilityItem {
  id: string
  kind: 'crac' | 'pdu_cab' | 'aisle' | 'pillar' | 'ups_room'
  label: string
  x: number
  y: number
  w: number
  h: number
  rotation?: number
}

export interface FloorplanDoorItem {
  id: string
  label: string
  x: number
  y: number
  w: number
  wall: 'top' | 'bottom' | 'left' | 'right'
}

export interface RoomFloorplanConfig {
  shape: RoomShapeKind
  width_m: number
  depth_m: number
  cut_w_ratio: number
  cut_h_ratio: number
  tile_mm: number
  bg_image_url: string
  use_custom_coords: boolean
  utilities: FloorplanUtilityItem[]
  doors: FloorplanDoorItem[]
}

export const CANVAS_W = 680
export const CANVAS_H = 410

export const DEFAULT_UTILITIES: FloorplanUtilityItem[] = [
  { id: 'util-crac-1', kind: 'crac', label: 'CRAC-01 精密空调', x: 32, y: 56, w: 92, h: 104 },
  { id: 'util-pdu-1', kind: 'pdu_cab', label: '配电列头柜 A/B', x: 32, y: 184, w: 92, h: 88 },
  { id: 'util-aisle-1', kind: 'aisle', label: '封闭冷通道', x: 148, y: 178, w: 492, h: 52 },
]

export const DEFAULT_DOORS: FloorplanDoorItem[] = [
  { id: 'door-1', label: '安全门禁入口', x: 32, y: 368, w: 54, wall: 'bottom' },
]

export function parseFloorplanCfg(raw?: Record<string, unknown>): RoomFloorplanConfig {
  const obj = raw || {}
  const shapeRaw = String(obj.shape || 'rect') as RoomShapeKind
  const validShape: RoomShapeKind =
    shapeRaw === 'l_tr' || shapeRaw === 'l_br' || shapeRaw === 'l_tl' || shapeRaw === 'l_bl' ? shapeRaw : 'rect'
  const width_m = Number(obj.width_m) > 1 ? Number(obj.width_m) : 12.0
  const depth_m = Number(obj.depth_m) > 1 ? Number(obj.depth_m) : 7.2
  const cut_w_ratio = Number(obj.cut_w_ratio) >= 0.15 && Number(obj.cut_w_ratio) <= 0.7 ? Number(obj.cut_w_ratio) : 0.34
  const cut_h_ratio = Number(obj.cut_h_ratio) >= 0.15 && Number(obj.cut_h_ratio) <= 0.7 ? Number(obj.cut_h_ratio) : 0.38
  const tile_mm = Number(obj.tile_mm) > 0 ? Number(obj.tile_mm) : 600
  const bg_image_url = typeof obj.bg_image_url === 'string' ? obj.bg_image_url : ''
  const use_custom_coords = Boolean(obj.use_custom_coords)
  const utilities = Array.isArray(obj.utilities) ? (obj.utilities as FloorplanUtilityItem[]) : DEFAULT_UTILITIES
  const doors = Array.isArray(obj.doors) ? (obj.doors as FloorplanDoorItem[]) : DEFAULT_DOORS

  return {
    shape: validShape,
    width_m,
    depth_m,
    cut_w_ratio,
    cut_h_ratio,
    tile_mm,
    bg_image_url,
    use_custom_coords,
    utilities,
    doors,
  }
}

export interface RoomGeometry {
  x: number
  y: number
  w: number
  h: number
  pxPerMeter: number
  points: [number, number][]
  polygonStr: string
  grossAreaSqm: number
  netAreaSqm: number
  tileCols: number
  tileRows: number
}

export function computeRoomGeometry(cfg: RoomFloorplanConfig): RoomGeometry {
  const maxW = 636
  const maxH = 366
  const pxPerMeter = Math.min(maxW / cfg.width_m, maxH / cfg.depth_m)
  const w = Math.round(cfg.width_m * pxPerMeter)
  const h = Math.round(cfg.depth_m * pxPerMeter)
  const x = Math.round((CANVAS_W - w) / 2)
  const y = Math.round((CANVAS_H - h) / 2)

  const cw = Math.round(w * cfg.cut_w_ratio)
  const ch = Math.round(h * cfg.cut_h_ratio)

  let points: [number, number][]
  switch (cfg.shape) {
    case 'l_tr':
      points = [
        [x, y],
        [x + w - cw, y],
        [x + w - cw, y + ch],
        [x + w, y + ch],
        [x + w, y + h],
        [x, y + h],
      ]
      break
    case 'l_br':
      points = [
        [x, y],
        [x + w, y],
        [x + w, y + h - ch],
        [x + w - cw, y + h - ch],
        [x + w - cw, y + h],
        [x, y + h],
      ]
      break
    case 'l_tl':
      points = [
        [x + cw, y],
        [x + w, y],
        [x + w, y + h],
        [x, y + h],
        [x, y + ch],
        [x + cw, y + ch],
      ]
      break
    case 'l_bl':
      points = [
        [x, y],
        [x + w, y],
        [x + w, y + h],
        [x + cw, y + h],
        [x + cw, y + h - ch],
        [x, y + h - ch],
      ]
      break
    default:
      points = [
        [x, y],
        [x + w, y],
        [x + w, y + h],
        [x, y + h],
      ]
  }

  const grossAreaSqm = Number((cfg.width_m * cfg.depth_m).toFixed(1))
  const netAreaSqm =
    cfg.shape === 'rect'
      ? grossAreaSqm
      : Number((cfg.width_m * cfg.depth_m * (1 - cfg.cut_w_ratio * cfg.cut_h_ratio)).toFixed(1))
  const tileM = cfg.tile_mm / 1000
  return {
    x,
    y,
    w,
    h,
    pxPerMeter,
    points,
    polygonStr: points.map(([px, py]) => `${px},${py}`).join(' '),
    grossAreaSqm,
    netAreaSqm,
    tileCols: Math.round(cfg.width_m / tileM),
    tileRows: Math.round(cfg.depth_m / tileM),
  }
}

export function computeDefaultRackPositions(racks: Rack[]): {
  coordsByRackId: Record<string, { x: number; y: number; rot: number; w: number; h: number }>
  rackW: number
  rackH: number
} {
  const rowACount = Math.max(1, Math.ceil(racks.length / 2))
  const rowA = racks.slice(0, rowACount)
  const rowB = racks.slice(rowACount)
  const maxCols = Math.max(4, rowA.length, rowB.length)
  const bayStartX = 148
  const bayWidthTotal = 492
  const rackGap = 10
  const rackW = Math.min(76, Math.floor((bayWidthTotal - (maxCols - 1) * rackGap) / maxCols))
  const rackH = 82

  const map: Record<string, { x: number; y: number; rot: number; w: number; h: number }> = {}
  rowA.forEach((rk, idx) => {
    map[rk.id] = { x: bayStartX + idx * (rackW + rackGap), y: 86, rot: 0, w: rackW, h: rackH }
  })
  rowB.forEach((rk, idx) => {
    map[rk.id] = { x: bayStartX + idx * (rackW + rackGap), y: 238, rot: 180, w: rackW, h: rackH }
  })
  return { coordsByRackId: map, rackW, rackH }
}

export function computeDefaultSensorPositions(sensors: Device[]): Record<string, { x: number; y: number }> {
  const out: Record<string, { x: number; y: number }> = {}
  const thPins = [
    [184, 192],
    [266, 215],
    [522, 192],
    [604, 215],
  ]
  const wlPins = [
    [186, 48],
    [536, 48],
    [186, 356],
    [536, 356],
  ]
  const accPins = [
    [115, 371],
    [169, 371],
  ]
  const camPins = [
    [40, 318],
    [636, 204],
    [636, 80],
    [38, 170],
  ]
  const apPins = [
    [328, 60],
    [456, 344],
    [180, 198],
    [600, 198],
  ]
  const floorPins = [
    [690, 96],
    [690, 174],
    [690, 252],
    [690, 326],
    [80, 96],
    [80, 174],
    [80, 252],
    [80, 326],
  ]
  let thI = 0
  let wlI = 0
  let accI = 0
  let camI = 0
  let apI = 0
  let floorI = 0
  for (const s of sensors) {
    let pt: number[]
    if (s.category === 'temp_humi') {
      pt = thPins[thI % thPins.length]
      thI++
    } else if (s.category === 'water_leak') {
      pt = wlPins[wlI % wlPins.length]
      wlI++
    } else if (s.category === 'access_control') {
      pt = accPins[accI % accPins.length]
      accI++
    } else if (s.category === 'camera') {
      pt = camPins[camI % camPins.length]
      camI++
    } else if (s.category === 'ap') {
      pt = apPins[apI % apPins.length]
      apI++
    } else {
      pt = floorPins[floorI % floorPins.length]
      floorI++
    }
    out[s.id] = { x: pt[0], y: pt[1] }
  }
  return out
}
