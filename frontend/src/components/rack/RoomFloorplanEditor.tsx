import { useEffect, useMemo, useRef, useState } from 'react'
import { RotateCw, Save, Trash2, Undo2, Wand2, X } from 'lucide-react'
import type { Device, JSONMap, Location, Rack } from '../../api/types'
import { api } from '../../api/client'
import {
  CANVAS_H,
  CANVAS_W,
  DEFAULT_DOORS,
  DEFAULT_UTILITIES,
  computeDefaultRackPositions,
  computeDefaultSensorPositions,
  computeRoomGeometry,
  parseFloorplanCfg,
  type FloorplanDoorItem,
  type FloorplanUtilityItem,
  type RoomFloorplanConfig,
  type RoomShapeKind,
} from './floorplanLayout'

interface Props {
  room: Location
  racks: Rack[]
  sensors: Device[]
  onClose: () => void
  onSaved: () => Promise<void> | void
}

type SelectedRef =
  | { kind: 'rack'; id: string }
  | { kind: 'sensor'; id: string }
  | { kind: 'utility'; id: string }
  | { kind: 'door'; id: string }
  | null

interface EditorSnapshot {
  cfg: RoomFloorplanConfig
  rackPos: Record<string, { x: number; y: number; rot: number }>
  sensorPos: Record<string, { x: number; y: number }>
}

const SHAPE_OPTIONS: [RoomShapeKind, string][] = [
  ['rect', '标准矩形'],
  ['l_tr', 'L型 (右上缺角)'],
  ['l_br', 'L型 (右下缺角)'],
  ['l_tl', 'L型 (左上缺角)'],
  ['l_bl', 'L型 (左下缺角)'],
]

const UTILITY_LABELS: Record<FloorplanUtilityItem['kind'], string> = {
  crac: '精密空调 CRAC',
  pdu_cab: '配电列头柜',
  aisle: '封闭冷通道区',
  ups_room: '独立 UPS 电源区',
  pillar: '承重柱 / 障碍物',
}

export function RoomFloorplanEditor({ room, racks, sensors, onClose, onSaved }: Props) {
  const initialData = useMemo((): EditorSnapshot => {
    const cfg = parseFloorplanCfg(room.floorplan_cfg)
    const defRacks = computeDefaultRackPositions(racks).coordsByRackId
    const defSensors = computeDefaultSensorPositions(sensors)

    const rackPos: Record<string, { x: number; y: number; rot: number }> = {}
    for (const rk of racks) {
      const hasCustom = cfg.use_custom_coords || rk.pos_x > 10 || rk.pos_y > 10
      const fb = defRacks[rk.id] ?? { x: 180, y: 120, rot: 0 }
      rackPos[rk.id] = {
        x: Math.round(hasCustom ? rk.pos_x : fb.x),
        y: Math.round(hasCustom ? rk.pos_y : fb.y),
        rot: Math.round(hasCustom ? rk.rotation_deg || 0 : fb.rot),
      }
    }

    const sensorPos: Record<string, { x: number; y: number }> = {}
    for (const s of sensors) {
      const hasCustom = (cfg.use_custom_coords && (s.room_pos_x > 0 || s.room_pos_y > 0)) || s.room_pos_x > 10 || s.room_pos_y > 10
      const fb = defSensors[s.id] ?? { x: 340, y: 200 }
      sensorPos[s.id] = {
        x: Math.round(hasCustom ? s.room_pos_x : fb.x),
        y: Math.round(hasCustom ? s.room_pos_y : fb.y),
      }
    }
    return { cfg, rackPos, sensorPos }
  }, [room, racks, sensors])

  const [cfg, setCfg] = useState<RoomFloorplanConfig>(initialData.cfg)
  const [rackPos, setRackPos] = useState<Record<string, { x: number; y: number; rot: number }>>(initialData.rackPos)
  const [sensorPos, setSensorPos] = useState<Record<string, { x: number; y: number }>>(initialData.sensorPos)
  const [undoStack, setUndoStack] = useState<EditorSnapshot[]>([])
  const [selected, setSelected] = useState<SelectedRef>(null)
  const [snapPx, setSnapPx] = useState<number>(12)
  const [saving, setSaving] = useState(false)
  const [saveErr, setSaveErr] = useState('')

  const svgRef = useRef<SVGSVGElement | null>(null)
  const dragRef = useRef<{
    target: NonNullable<SelectedRef>
    startSvgX: number
    startSvgY: number
    origX: number
    origY: number
    snapshotPushed: boolean
  } | null>(null)

  const geom = useMemo(() => computeRoomGeometry(cfg), [cfg])
  const defRacks = useMemo(() => computeDefaultRackPositions(racks), [racks])

  const pushUndo = () => {
    setUndoStack((prev) => [...prev.slice(-24), { cfg: structuredClone(cfg), rackPos: structuredClone(rackPos), sensorPos: structuredClone(sensorPos) }])
  }

  const handleUndo = () => {
    setUndoStack((prev) => {
      if (prev.length === 0) return prev
      const last = prev[prev.length - 1]
      setCfg(last.cfg)
      setRackPos(last.rackPos)
      setSensorPos(last.sensorPos)
      return prev.slice(0, -1)
    })
  }

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement | null)?.tagName
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'z') {
        e.preventDefault()
        handleUndo()
      } else if (e.key === 'Escape') {
        onClose()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])

  const snap = (v: number) => (snapPx > 0 ? Math.round(v / snapPx) * snapPx : Math.round(v))

  const clientToSvg = (clientX: number, clientY: number) => {
    const el = svgRef.current
    if (!el) return { x: 0, y: 0 }
    const rect = el.getBoundingClientRect()
    return {
      x: ((clientX - rect.left) / rect.width) * CANVAS_W,
      y: ((clientY - rect.top) / rect.height) * CANVAS_H,
    }
  }

  const beginDrag = (e: React.PointerEvent, target: NonNullable<SelectedRef>, origX: number, origY: number) => {
    e.stopPropagation()
    setSelected(target)
    const pt = clientToSvg(e.clientX, e.clientY)
    dragRef.current = {
      target,
      startSvgX: pt.x,
      startSvgY: pt.y,
      origX,
      origY,
      snapshotPushed: false,
    }
    ;(e.currentTarget as Element).setPointerCapture?.(e.pointerId)
  }

  const onCanvasPointerMove = (e: React.PointerEvent) => {
    const dr = dragRef.current
    if (!dr) return
    const pt = clientToSvg(e.clientX, e.clientY)
    const dx = pt.x - dr.startSvgX
    const dy = pt.y - dr.startSvgY
    if (!dr.snapshotPushed && Math.hypot(dx, dy) > 3) {
      pushUndo()
      dr.snapshotPushed = true
    }
    const nx = Math.max(12, Math.min(CANVAS_W - 24, snap(dr.origX + dx)))
    const ny = Math.max(12, Math.min(CANVAS_H - 24, snap(dr.origY + dy)))

    if (dr.target.kind === 'rack') {
      setRackPos((prev) => ({
        ...prev,
        [dr.target.id]: { ...(prev[dr.target.id] ?? { rot: 0 }), x: nx, y: ny },
      }))
    } else if (dr.target.kind === 'sensor') {
      setSensorPos((prev) => ({
        ...prev,
        [dr.target.id]: { x: nx, y: ny },
      }))
    } else if (dr.target.kind === 'utility') {
      setCfg((prev) => ({
        ...prev,
        utilities: prev.utilities.map((u) => (u.id === dr.target.id ? { ...u, x: nx, y: ny } : u)),
      }))
    } else if (dr.target.kind === 'door') {
      setCfg((prev) => ({
        ...prev,
        doors: prev.doors.map((d) => (d.id === dr.target.id ? { ...d, x: nx, y: ny } : d)),
      }))
    }
  }

  const endDrag = () => {
    dragRef.current = null
  }

  const addUtility = (kind: FloorplanUtilityItem['kind']) => {
    pushUndo()
    const id = `util-${kind}-${Date.now().toString().slice(-5)}`
    const dims: Record<FloorplanUtilityItem['kind'], { w: number; h: number }> = {
      crac: { w: 86, h: 96 },
      pdu_cab: { w: 82, h: 78 },
      aisle: { w: 280, h: 48 },
      ups_room: { w: 100, h: 74 },
      pillar: { w: 32, h: 32 },
    }
    const item: FloorplanUtilityItem = {
      id,
      kind,
      label: UTILITY_LABELS[kind],
      x: Math.round(geom.x + 28),
      y: Math.round(geom.y + 42),
      w: dims[kind].w,
      h: dims[kind].h,
    }
    setCfg((prev) => ({ ...prev, utilities: [...prev.utilities, item] }))
    setSelected({ kind: 'utility', id })
  }

  const addDoor = () => {
    pushUndo()
    const id = `door-${Date.now().toString().slice(-5)}`
    const d: FloorplanDoorItem = {
      id,
      label: '安全门禁入口',
      x: Math.round(geom.x + 24),
      y: Math.round(geom.y + geom.h - 24),
      w: 54,
      wall: 'bottom',
    }
    setCfg((prev) => ({ ...prev, doors: [...prev.doors, d] }))
    setSelected({ kind: 'door', id })
  }

  const resetToDefaultLayout = () => {
    pushUndo()
    const nextRacks: Record<string, { x: number; y: number; rot: number }> = {}
    for (const rk of racks) {
      const fb = defRacks.coordsByRackId[rk.id] ?? { x: 180, y: 120, rot: 0 }
      nextRacks[rk.id] = { x: fb.x, y: fb.y, rot: fb.rot }
    }
    const defSensors = computeDefaultSensorPositions(sensors)
    setRackPos(nextRacks)
    setSensorPos(defSensors)
    setCfg((prev) => ({
      ...prev,
      shape: 'rect',
      width_m: 12.0,
      depth_m: 7.2,
      utilities: DEFAULT_UTILITIES,
      doors: DEFAULT_DOORS,
    }))
    setSelected(null)
  }

  const handleSaveAll = async () => {
    setSaving(true)
    setSaveErr('')
    try {
      const nextCfg: RoomFloorplanConfig = { ...cfg, use_custom_coords: true }
      await api.updateLocation(room.id, {
        floorplan_cfg: nextCfg as unknown as JSONMap,
        attrs: { area_sqm: geom.netAreaSqm },
      })

      for (const rk of racks) {
        const cur = rackPos[rk.id]
        if (!cur) continue
        if (
          Math.round(rk.pos_x) !== cur.x ||
          Math.round(rk.pos_y) !== cur.y ||
          Math.round(rk.rotation_deg || 0) !== cur.rot ||
          !cfg.use_custom_coords
        ) {
          await api.updateRack(rk.id, {
            pos_x: cur.x,
            pos_y: cur.y,
            rotation_deg: cur.rot,
          })
        }
      }

      for (const s of sensors) {
        const cur = sensorPos[s.id]
        if (!cur) continue
        if (Math.round(s.room_pos_x) !== cur.x || Math.round(s.room_pos_y) !== cur.y || !cfg.use_custom_coords) {
          await api.updateDevice(s.id, {
            room_pos_x: cur.x,
            room_pos_y: cur.y,
            version: s.version,
          })
        }
      }

      await onSaved()
      onClose()
    } catch (e) {
      setSaveErr(e instanceof Error ? e.message : '保存机房空间布局失败')
    } finally {
      setSaving(false)
    }
  }

  const selRack = selected?.kind === 'rack' ? racks.find((r) => r.id === selected.id) : undefined
  const selSensor = selected?.kind === 'sensor' ? sensors.find((s) => s.id === selected.id) : undefined
  const selUtil = selected?.kind === 'utility' ? cfg.utilities.find((u) => u.id === selected.id) : undefined
  const selDoor = selected?.kind === 'door' ? cfg.doors.find((d) => d.id === selected.id) : undefined

  return (
    <div className="fixed inset-0 z-50 bg-black/85 backdrop-blur-sm p-0 sm:p-5 flex items-center justify-center" onClick={onClose}>
      <div
        className="w-full h-full sm:h-[90vh] sm:max-w-[1380px] min-w-0 dcim-card flex flex-col overflow-hidden"
        onClick={(e) => e.stopPropagation()}
      >
        {/* Top Editor Header */}
        <div className="px-3.5 py-2.5 sm:px-5 sm:py-3 border-b flex flex-wrap items-center justify-between gap-2 sm:gap-3 shrink-0" style={{ borderColor: 'var(--border)' }}>
          <div className="flex items-center gap-3 flex-wrap">
            <div>
              <h2 className="text-sm font-semibold">机房空间平面编辑器 · {room.name}</h2>
              <div className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
                {cfg.width_m.toFixed(1)}m × {cfg.depth_m.toFixed(1)}m · 净面积 {geom.netAreaSqm} ㎡（{geom.tileCols}×{geom.tileRows} 块防静电地板） · 直接拖放机柜、动环与设施
              </div>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2 text-xs">
            <select
              aria-label="网格吸附粒度"
              value={snapPx}
              onChange={(e) => setSnapPx(Number(e.target.value))}
              className="dcim-subcard px-2 py-1 font-mono"
              style={{ color: 'var(--text)' }}
            >
              <option value={12}>网格吸附 12px (半砖)</option>
              <option value={24}>网格吸附 24px (整砖 600mm)</option>
              <option value={0}>自由拖拽 (无吸附)</option>
            </select>
            <button type="button" disabled={undoStack.length === 0} onClick={handleUndo} className="sw-btn-ghost py-1 px-2.5 inline-flex items-center gap-1 disabled:opacity-40">
              <Undo2 size={13} />
              <span>撤销 ({undoStack.length})</span>
            </button>
            <button type="button" onClick={resetToDefaultLayout} className="sw-btn-ghost py-1 px-2.5 inline-flex items-center gap-1">
              <Wand2 size={13} />
              <span>恢复默认冷通道排版</span>
            </button>
            <button type="button" disabled={saving} onClick={() => void handleSaveAll()} className="sw-btn py-1 px-3 inline-flex items-center gap-1">
              <Save size={13} />
              <span>{saving ? '保存中...' : '保存空间布局'}</span>
            </button>
            <button type="button" onClick={onClose} className="sw-btn-ghost p-1.5" aria-label="关闭编辑器">
              <X size={15} />
            </button>
          </div>
        </div>

        {saveErr && (
          <div className="px-5 py-2 border-b border-rose-500/45 bg-rose-500/12 text-rose-400 text-xs font-mono shrink-0">
            保存失败：{saveErr}
          </div>
        )}

        {/* Main Split Workspace */}
        <div className="flex-1 min-h-0 grid grid-cols-1 xl:grid-cols-12 overflow-hidden">
          {/* Interactive CAD Canvas */}
          <div className="xl:col-span-8 p-4 flex flex-col justify-center overflow-auto" style={{ background: '#07090d' }}>
            <svg
              ref={svgRef}
              viewBox={`0 0 ${CANVAS_W} ${CANVAS_H}`}
              className="w-full h-auto max-h-full select-none border border-[#232936]"
              style={{ background: '#090b0f', touchAction: 'none' }}
              onPointerMove={onCanvasPointerMove}
              onPointerUp={endDrag}
              onPointerCancel={endDrag}
              onClick={() => setSelected(null)}
            >
              <defs>
                <pattern id="editTile600" width="24" height="24" patternUnits="userSpaceOnUse">
                  <path d="M 24 0 L 0 0 0 24" fill="none" stroke="#181d27" strokeWidth="1" />
                </pattern>
                <pattern id="editAisleHatch" width="8" height="8" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
                  <line x1="0" y1="0" x2="0" y2="8" stroke="rgba(56,189,248,0.14)" strokeWidth="2" />
                </pattern>
                <clipPath id="editRoomClip">
                  <polygon points={geom.polygonStr} />
                </clipPath>
              </defs>

              <rect x="0" y="0" width={CANVAS_W} height={CANVAS_H} fill="url(#editTile600)" />

              {cfg.bg_image_url && (
                <image
                  href={cfg.bg_image_url}
                  x={geom.x}
                  y={geom.y}
                  width={geom.w}
                  height={geom.h}
                  preserveAspectRatio="xMidYMid slice"
                  opacity="0.22"
                  clipPath="url(#editRoomClip)"
                />
              )}

              {/* Room Shape Perimeter Walls */}
              <polygon points={geom.polygonStr} fill="rgba(16, 22, 34, 0.25)" stroke="#38bdf8" strokeOpacity="0.65" strokeWidth="3" />
              <text x={geom.x + 10} y={geom.y + 16} fill="#94a3b8" fontSize="9.5" fontFamily="ui-monospace,monospace">
                {cfg.width_m.toFixed(1)}m × {cfg.depth_m.toFixed(1)}m · 净面积 {geom.netAreaSqm} ㎡
              </text>

              {/* Utilities (CRAC, PDU, Cold Aisle, UPS, Pillar) */}
              {cfg.utilities.map((u) => {
                const isSel = selected?.kind === 'utility' && selected.id === u.id
                const fill =
                  u.kind === 'aisle'
                    ? 'url(#editAisleHatch)'
                    : u.kind === 'pillar'
                      ? '#334155'
                      : u.kind === 'ups_room'
                        ? '#1f162a'
                        : '#101622'
                const stroke = isSel ? '#faf8f9' : u.kind === 'crac' ? '#38bdf8' : u.kind === 'aisle' ? '#0284c7' : u.kind === 'ups_room' ? '#a855f7' : '#475569'
                return (
                  <g
                    key={u.id}
                    transform={u.rotation ? `rotate(${u.rotation} ${u.x + u.w / 2} ${u.y + u.h / 2})` : undefined}
                    onPointerDown={(e) => beginDrag(e, { kind: 'utility', id: u.id }, u.x, u.y)}
                    onClick={(e) => e.stopPropagation()}
                    style={{ cursor: 'move' }}
                  >
                    <rect
                      x={u.x}
                      y={u.y}
                      width={u.w}
                      height={u.h}
                      fill={fill}
                      stroke={stroke}
                      strokeWidth={isSel ? 2 : 1.2}
                      strokeDasharray={u.kind === 'aisle' ? '4 3' : undefined}
                    />
                    <text
                      x={u.x + u.w / 2}
                      y={u.y + u.h / 2 + 3}
                      textAnchor="middle"
                      fill="#cbd5e1"
                      fontSize="9"
                      fontWeight="600"
                      fontFamily="ui-monospace,monospace"
                    >
                      {u.label}
                    </text>
                  </g>
                )
              })}

              {/* Doors */}
              {cfg.doors.map((d) => {
                const isSel = selected?.kind === 'door' && selected.id === d.id
                return (
                  <g
                    key={d.id}
                    onPointerDown={(e) => beginDrag(e, { kind: 'door', id: d.id }, d.x, d.y)}
                    onClick={(e) => e.stopPropagation()}
                    style={{ cursor: 'move' }}
                  >
                    <rect
                      x={d.x}
                      y={d.y}
                      width={d.w}
                      height={22}
                      fill="#090d16"
                      stroke={isSel ? '#faf8f9' : '#34d399'}
                      strokeWidth={isSel ? 2 : 1.4}
                    />
                    <text x={d.x + d.w / 2} y={d.y + 14} textAnchor="middle" fill="#6ee7b7" fontSize="8.5" fontFamily="ui-monospace,monospace">
                      {d.label}
                    </text>
                  </g>
                )
              })}

              {/* Racks */}
              {racks.map((rk) => {
                const pos = rackPos[rk.id] ?? { x: 180, y: 100, rot: 0 }
                const w = defRacks.rackW
                const h = defRacks.rackH
                const isSel = selected?.kind === 'rack' && selected.id === rk.id
                return (
                  <g
                    key={rk.id}
                    transform={pos.rot ? `rotate(${pos.rot} ${pos.x + w / 2} ${pos.y + h / 2})` : undefined}
                    onPointerDown={(e) => beginDrag(e, { kind: 'rack', id: rk.id }, pos.x, pos.y)}
                    onClick={(e) => e.stopPropagation()}
                    style={{ cursor: 'move' }}
                  >
                    <rect
                      x={pos.x}
                      y={pos.y}
                      width={w}
                      height={h}
                      fill={isSel ? '#1e293b' : '#131823'}
                      stroke={isSel ? '#faf8f9' : '#60a5fa'}
                      strokeWidth={isSel ? 2.2 : 1.3}
                    />
                    <rect x={pos.x + 2} y={pos.y + 1} width={w - 4} height={4} fill="#38bdf8" fillOpacity="0.65" />
                    <text x={pos.x + w / 2} y={pos.y + h / 2} textAnchor="middle" fill="#f8fafc" fontSize="10" fontWeight="700" fontFamily="ui-monospace,monospace">
                      {rk.code}
                    </text>
                    <text x={pos.x + w / 2} y={pos.y + h / 2 + 14} textAnchor="middle" fill="#94a3b8" fontSize="8" fontFamily="ui-monospace,monospace">
                      {rk.device_count ?? 0} 台 · {pos.rot}°
                    </text>
                  </g>
                )
              })}

              {/* Sensors / Door Access / Cameras / AP / Standalone Floor Equipment */}
              {sensors.map((s) => {
                const pos = sensorPos[s.id] ?? { x: 340, y: 200 }
                const isSel = selected?.kind === 'sensor' && selected.id === s.id
                const isStandalone =
                  s.category !== 'water_leak' &&
                  s.category !== 'temp_humi' &&
                  s.category !== 'access_control' &&
                  s.category !== 'camera' &&
                  s.category !== 'ap'
                const shortLabel =
                  s.category === 'water_leak'
                    ? '漏水'
                    : s.category === 'temp_humi'
                      ? '温湿'
                      : s.category === 'access_control'
                        ? '门禁'
                        : s.category === 'camera'
                          ? '监控'
                          : s.category === 'ap'
                            ? 'AP'
                            : s.category === 'ac'
                              ? '精密空调'
                              : s.category === 'ups'
                                ? '落地UPS'
                                : s.category === 'battery'
                                  ? '电池柜'
                                  : s.form_factor === 'tower'
                                    ? '塔式机'
                                    : s.form_factor === 'floor_cabinet'
                                      ? '落地柜'
                                      : '独立设备'
                const boxW = isStandalone ? 66 : 48
                const boxH = isStandalone ? 30 : 20
                return (
                  <g
                    key={s.id}
                    onPointerDown={(e) => beginDrag(e, { kind: 'sensor', id: s.id }, pos.x, pos.y)}
                    onClick={(e) => e.stopPropagation()}
                    style={{ cursor: 'move' }}
                  >
                    <rect
                      x={pos.x - boxW / 2}
                      y={pos.y - boxH / 2}
                      width={boxW}
                      height={boxH}
                      rx="3"
                      fill={isSel ? '#312e81' : isStandalone ? '#0a1f18' : '#0f172a'}
                      stroke={isSel ? '#faf8f9' : isStandalone ? '#10b981' : '#fbbf24'}
                      strokeWidth={isSel ? 2 : 1.2}
                    />
                    <text
                      x={pos.x}
                      y={isStandalone ? pos.y - 2 : pos.y + 3}
                      textAnchor="middle"
                      fill={isStandalone ? '#6ee7b7' : '#fef08a'}
                      fontSize="8"
                      fontFamily="ui-monospace,monospace"
                    >
                      {shortLabel}
                    </text>
                    {isStandalone && (
                      <text x={pos.x} y={pos.y + 9} textAnchor="middle" fill="#cbd5e1" fontSize="7" fontFamily="ui-monospace,monospace">
                        {s.name.length > 8 ? `${s.name.slice(0, 7)}…` : s.name}
                      </text>
                    )}
                  </g>
                )
              })}
            </svg>
          </div>

          {/* Right Toolbox & Property Panel */}
          <div className="xl:col-span-4 border-l p-4 overflow-y-auto space-y-4 text-xs" style={{ borderColor: 'var(--border)' }}>
            {/* 1. Room Shape & Dimensions */}
            <div className="dcim-subcard p-3.5 space-y-3">
              <div className="flex items-center justify-between">
                <span className="font-semibold">1. 机房轮廓与面积尺寸</span>
                <span className="font-mono text-emerald-400 font-semibold">{geom.netAreaSqm} ㎡</span>
              </div>

              <div className="grid grid-cols-2 gap-1.5">
                {SHAPE_OPTIONS.map(([k, lbl]) => (
                  <button
                    key={k}
                    type="button"
                    onClick={() => {
                      pushUndo()
                      setCfg((prev) => ({ ...prev, shape: k }))
                    }}
                    className={`sw-tab py-1.5 px-2 text-left ${cfg.shape === k ? 'sw-tab-active' : ''}`}
                  >
                    {lbl}
                  </button>
                ))}
              </div>

              <div className="grid grid-cols-2 gap-2.5">
                <label className="space-y-1">
                  <span style={{ color: 'var(--text-3)' }}>机房长度 (m)</span>
                  <input
                    type="number"
                    step="0.6"
                    min={3}
                    max={40}
                    value={cfg.width_m}
                    onChange={(e) => setCfg((prev) => ({ ...prev, width_m: Math.max(3, Number(e.target.value) || 3) }))}
                    className="w-full dcim-card px-2.5 py-1.5 font-mono"
                    style={{ color: 'var(--text)' }}
                  />
                </label>
                <label className="space-y-1">
                  <span style={{ color: 'var(--text-3)' }}>机房进深 (m)</span>
                  <input
                    type="number"
                    step="0.6"
                    min={3}
                    max={30}
                    value={cfg.depth_m}
                    onChange={(e) => setCfg((prev) => ({ ...prev, depth_m: Math.max(3, Number(e.target.value) || 3) }))}
                    className="w-full dcim-card px-2.5 py-1.5 font-mono"
                    style={{ color: 'var(--text)' }}
                  />
                </label>
              </div>

              {cfg.shape !== 'rect' && (
                <div className="grid grid-cols-2 gap-2.5">
                  <label className="space-y-1">
                    <span style={{ color: 'var(--text-3)' }}>缺角宽度比 ({Math.round(cfg.cut_w_ratio * 100)}%)</span>
                    <input
                      type="range"
                      min={0.18}
                      max={0.65}
                      step={0.02}
                      value={cfg.cut_w_ratio}
                      onChange={(e) => setCfg((prev) => ({ ...prev, cut_w_ratio: Number(e.target.value) }))}
                    />
                  </label>
                  <label className="space-y-1">
                    <span style={{ color: 'var(--text-3)' }}>缺角进深比 ({Math.round(cfg.cut_h_ratio * 100)}%)</span>
                    <input
                      type="range"
                      min={0.18}
                      max={0.65}
                      step={0.02}
                      value={cfg.cut_h_ratio}
                      onChange={(e) => setCfg((prev) => ({ ...prev, cut_h_ratio: Number(e.target.value) }))}
                    />
                  </label>
                </div>
              )}

              <label className="block space-y-1">
                <span style={{ color: 'var(--text-3)' }}>CAD 建筑底图 URL（可选）</span>
                <input
                  value={cfg.bg_image_url}
                  onChange={(e) => setCfg((prev) => ({ ...prev, bg_image_url: e.target.value }))}
                  placeholder="/assets/floorplan-cad.png"
                  className="w-full dcim-card px-2.5 py-1.5 font-mono"
                  style={{ color: 'var(--text)' }}
                />
              </label>
            </div>

            {/* 2. Quick Object Spawner */}
            <div className="dcim-subcard p-3.5 space-y-2.5">
              <div className="font-semibold">2. 放置机房设施与建筑元素</div>
              <div className="flex flex-wrap gap-1.5">
                <button type="button" onClick={() => addUtility('crac')} className="sw-btn-ghost py-1 px-2">+ 精密空调</button>
                <button type="button" onClick={() => addUtility('pdu_cab')} className="sw-btn-ghost py-1 px-2">+ 配电列头柜</button>
                <button type="button" onClick={() => addUtility('aisle')} className="sw-btn-ghost py-1 px-2">+ 封闭冷通道</button>
                <button type="button" onClick={() => addUtility('ups_room')} className="sw-btn-ghost py-1 px-2">+ UPS 电源区</button>
                <button type="button" onClick={() => addUtility('pillar')} className="sw-btn-ghost py-1 px-2">+ 承重柱</button>
                <button type="button" onClick={addDoor} className="sw-btn-ghost py-1 px-2">+ 安全门入口</button>
              </div>
            </div>

            {/* 3. Selected Element Precise Coordinates / Rotation */}
            <div className="dcim-subcard p-3.5 space-y-2.5">
              <div className="font-semibold">3. 已选对象位置与朝向微调</div>
              {!selected && (
                <div className="py-4 text-center" style={{ color: 'var(--text-3)' }}>
                  请在左侧画布点击或拖拽任意机柜、传感器、空调或门禁入口
                </div>
              )}

              {selRack && rackPos[selRack.id] && (
                <div className="space-y-2.5">
                  <div className="font-mono font-semibold text-sky-400">机柜：{selRack.code} ({selRack.name})</div>
                  <div className="grid grid-cols-3 gap-2 font-mono">
                    <label className="space-y-1">
                      <span style={{ color: 'var(--text-3)' }}>X (px)</span>
                      <input
                        type="number"
                        value={rackPos[selRack.id].x}
                        onChange={(e) => setRackPos((prev) => ({ ...prev, [selRack.id]: { ...prev[selRack.id], x: Number(e.target.value) } }))}
                        className="w-full dcim-card px-2 py-1"
                        style={{ color: 'var(--text)' }}
                      />
                    </label>
                    <label className="space-y-1">
                      <span style={{ color: 'var(--text-3)' }}>Y (px)</span>
                      <input
                        type="number"
                        value={rackPos[selRack.id].y}
                        onChange={(e) => setRackPos((prev) => ({ ...prev, [selRack.id]: { ...prev[selRack.id], y: Number(e.target.value) } }))}
                        className="w-full dcim-card px-2 py-1"
                        style={{ color: 'var(--text)' }}
                      />
                    </label>
                    <div className="space-y-1">
                      <span style={{ color: 'var(--text-3)' }}>朝向</span>
                      <button
                        type="button"
                        onClick={() => {
                          pushUndo()
                          setRackPos((prev) => ({
                            ...prev,
                            [selRack.id]: { ...prev[selRack.id], rot: (prev[selRack.id].rot + 90) % 360 },
                          }))
                        }}
                        className="w-full sw-btn-ghost py-1 inline-flex items-center justify-center gap-1"
                      >
                        <RotateCw size={12} />
                        <span>{rackPos[selRack.id].rot}°</span>
                      </button>
                    </div>
                  </div>
                </div>
              )}

              {selSensor && sensorPos[selSensor.id] && (
                <div className="space-y-2.5">
                  <div className="font-mono font-semibold text-amber-400">独立设备：{selSensor.name}</div>
                  <div className="grid grid-cols-2 gap-2 font-mono">
                    <label className="space-y-1">
                      <span style={{ color: 'var(--text-3)' }}>X (px)</span>
                      <input
                        type="number"
                        value={sensorPos[selSensor.id].x}
                        onChange={(e) => setSensorPos((prev) => ({ ...prev, [selSensor.id]: { ...prev[selSensor.id], x: Number(e.target.value) } }))}
                        className="w-full dcim-card px-2 py-1"
                        style={{ color: 'var(--text)' }}
                      />
                    </label>
                    <label className="space-y-1">
                      <span style={{ color: 'var(--text-3)' }}>Y (px)</span>
                      <input
                        type="number"
                        value={sensorPos[selSensor.id].y}
                        onChange={(e) => setSensorPos((prev) => ({ ...prev, [selSensor.id]: { ...prev[selSensor.id], y: Number(e.target.value) } }))}
                        className="w-full dcim-card px-2 py-1"
                        style={{ color: 'var(--text)' }}
                      />
                    </label>
                  </div>
                </div>
              )}

              {selUtil && (
                <div className="space-y-2.5">
                  <div className="flex items-center justify-between">
                    <span className="font-semibold text-sky-400">设施：{selUtil.kind}</span>
                    <button
                      type="button"
                      onClick={() => {
                        pushUndo()
                        setCfg((prev) => ({ ...prev, utilities: prev.utilities.filter((u) => u.id !== selUtil.id) }))
                        setSelected(null)
                      }}
                      className="text-rose-400 hover:underline inline-flex items-center gap-1 cursor-pointer"
                    >
                      <Trash2 size={12} />
                      <span>删除设施</span>
                    </button>
                  </div>
                  <input
                    value={selUtil.label}
                    onChange={(e) =>
                      setCfg((prev) => ({
                        ...prev,
                        utilities: prev.utilities.map((u) => (u.id === selUtil.id ? { ...u, label: e.target.value } : u)),
                      }))
                    }
                    className="w-full dcim-card px-2.5 py-1.5"
                    style={{ color: 'var(--text)' }}
                  />
                  <div className="grid grid-cols-4 gap-1.5 font-mono">
                    <label className="space-y-1">
                      <span style={{ color: 'var(--text-3)' }}>X</span>
                      <input
                        type="number"
                        value={selUtil.x}
                        onChange={(e) =>
                          setCfg((prev) => ({
                            ...prev,
                            utilities: prev.utilities.map((u) => (u.id === selUtil.id ? { ...u, x: Number(e.target.value) } : u)),
                          }))
                        }
                        className="w-full dcim-card px-1.5 py-1"
                        style={{ color: 'var(--text)' }}
                      />
                    </label>
                    <label className="space-y-1">
                      <span style={{ color: 'var(--text-3)' }}>Y</span>
                      <input
                        type="number"
                        value={selUtil.y}
                        onChange={(e) =>
                          setCfg((prev) => ({
                            ...prev,
                            utilities: prev.utilities.map((u) => (u.id === selUtil.id ? { ...u, y: Number(e.target.value) } : u)),
                          }))
                        }
                        className="w-full dcim-card px-1.5 py-1"
                        style={{ color: 'var(--text)' }}
                      />
                    </label>
                    <label className="space-y-1">
                      <span style={{ color: 'var(--text-3)' }}>宽</span>
                      <input
                        type="number"
                        value={selUtil.w}
                        onChange={(e) =>
                          setCfg((prev) => ({
                            ...prev,
                            utilities: prev.utilities.map((u) => (u.id === selUtil.id ? { ...u, w: Math.max(20, Number(e.target.value)) } : u)),
                          }))
                        }
                        className="w-full dcim-card px-1.5 py-1"
                        style={{ color: 'var(--text)' }}
                      />
                    </label>
                    <label className="space-y-1">
                      <span style={{ color: 'var(--text-3)' }}>高</span>
                      <input
                        type="number"
                        value={selUtil.h}
                        onChange={(e) =>
                          setCfg((prev) => ({
                            ...prev,
                            utilities: prev.utilities.map((u) => (u.id === selUtil.id ? { ...u, h: Math.max(20, Number(e.target.value)) } : u)),
                          }))
                        }
                        className="w-full dcim-card px-1.5 py-1"
                        style={{ color: 'var(--text)' }}
                      />
                    </label>
                  </div>
                </div>
              )}

              {selDoor && (
                <div className="space-y-2">
                  <div className="flex items-center justify-between">
                    <span className="font-semibold text-emerald-400">安全门入口</span>
                    <button
                      type="button"
                      onClick={() => {
                        pushUndo()
                        setCfg((prev) => ({ ...prev, doors: prev.doors.filter((d) => d.id !== selDoor.id) }))
                        setSelected(null)
                      }}
                      className="text-rose-400 hover:underline inline-flex items-center gap-1 cursor-pointer"
                    >
                      <Trash2 size={12} />
                      <span>删除门</span>
                    </button>
                  </div>
                  <input
                    value={selDoor.label}
                    onChange={(e) =>
                      setCfg((prev) => ({
                        ...prev,
                        doors: prev.doors.map((d) => (d.id === selDoor.id ? { ...d, label: e.target.value } : d)),
                      }))
                    }
                    className="w-full dcim-card px-2.5 py-1.5"
                    style={{ color: 'var(--text)' }}
                  />
                </div>
              )}
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}
