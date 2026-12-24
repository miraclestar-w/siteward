import { useEffect, useState } from 'react'
import { ArrowDown, ArrowUp, GripVertical, PackageMinus, Pencil, Plus, Redo2, SlidersHorizontal, Trash2, Undo2 } from 'lucide-react'
import type { Device, Rack } from '../../api/types'
import { DynamicFaceplateSVG } from '../catalog/DynamicFaceplateSVG'
import { DeviceCategoryIcon, categoryMeta } from './DeviceCategoryIcon'
import { StatusBadge } from '../ui/StatusBadge'

export interface RackMetaSnapshot {
  code: string
  name: string
  u_height: number
  rated_power_w: number
  max_load_kg: number
  pos_x: number
  pos_y: number
  rotation_deg: number
}

interface DragPayload {
  device: Device
  fromRackId: string
  fromUPos: number
  uSpan: number
}

interface Props {
  rack: Rack
  unrackedDevices: Device[]
  livePowerW: number
  canEdit: boolean
  editMode: boolean
  busy: boolean
  undoCount: number
  redoCount: number
  undoLabel?: string
  redoLabel?: string
  opNotice?: string
  onToggleEditMode: () => void
  onUndo: () => void
  onRedo: () => void
  onMoveDevice: (dev: Device, targetRackId: string, targetUPos: number, targetFace?: string) => void
  onUnrackDevice: (dev: Device) => void
  onSaveRackMeta: (rackId: string, before: RackMetaSnapshot, after: RackMetaSnapshot) => void
  onDeleteRack: (rackId: string) => void
  onOpenDevice: (deviceId: string, initialTab?: 'ports' | 'overview') => void
  onQuickMountU?: (uPos: number) => void
}

function canPlaceAt(
  rackDevices: Device[],
  movingId: string,
  startU: number,
  uSpan: number,
  uHeight: number,
): { ok: boolean; startU: number; topU: number } {
  const s = Math.max(1, startU)
  const t = s + uSpan - 1
  if (t > uHeight || s < 1) return { ok: false, startU: s, topU: t }
  for (const d of rackDevices) {
    if (d.id === movingId) continue
    const ds = d.u_position ?? 1
    const dt = ds + Math.max(1, Math.round(d.u_size || 1)) - 1
    if (!(t < ds || s > dt)) {
      return { ok: false, startU: s, topU: t }
    }
  }
  return { ok: true, startU: s, topU: t }
}

function resolveDropTarget(
  rackDevices: Device[],
  movingId: string,
  hoveredU: number,
  uSpan: number,
  uHeight: number,
): { ok: boolean; startU: number; topU: number } {
  // Try aligning bottom or top to hoveredU so dropping a 2U/3U chassis feels natural
  const candDown = Math.max(1, Math.min(uHeight - uSpan + 1, hoveredU - uSpan + 1))
  const res1 = canPlaceAt(rackDevices, movingId, candDown, uSpan, uHeight)
  if (res1.ok) return res1
  const candUp = Math.max(1, Math.min(uHeight - uSpan + 1, hoveredU))
  const res2 = canPlaceAt(rackDevices, movingId, candUp, uSpan, uHeight)
  if (res2.ok) return res2
  return res1
}

export function RackElevationView({
  rack,
  unrackedDevices,
  livePowerW,
  canEdit,
  editMode,
  busy,
  undoCount,
  redoCount,
  undoLabel,
  redoLabel,
  opNotice,
  onToggleEditMode,
  onUndo,
  onRedo,
  onMoveDevice,
  onUnrackDevice,
  onSaveRackMeta,
  onDeleteRack,
  onOpenDevice,
  onQuickMountU,
}: Props) {
  const [compactMode, setCompactMode] = useState(false)
  const [showMetaForm, setShowMetaForm] = useState(false)
  const [dragItem, setDragItem] = useState<DragPayload | null>(null)
  const [hoverTarget, setHoverTarget] = useState<{ startU: number; topU: number; ok: boolean } | null>(null)
  const [hoverStaging, setHoverStaging] = useState(false)

  // Local rack meta form state (edits right inside the rack panel)
  const [rkCode, setRkCode] = useState(rack.code)
  const [rkName, setRkName] = useState(rack.name)
  const [rkUHeight, setRkUHeight] = useState(rack.u_height)
  const [rkPowerW, setRkPowerW] = useState(rack.rated_power_w)
  const [rkMaxLoadKg, setRkMaxLoadKg] = useState(rack.max_load_kg || 1000)
  const [rkPosX, setRkPosX] = useState(rack.pos_x)
  const [rkPosY, setRkPosY] = useState(rack.pos_y)
  const [rkRot, setRkRot] = useState(rack.rotation_deg)

  useEffect(() => {
    setRkCode(rack.code)
    setRkName(rack.name)
    setRkUHeight(rack.u_height)
    setRkPowerW(rack.rated_power_w)
    setRkMaxLoadKg(rack.max_load_kg || 1000)
    setRkPosX(rack.pos_x)
    setRkPosY(rack.pos_y)
    setRkRot(rack.rotation_deg)
  }, [rack])

  const uHeight = rack.u_height || 42
  const rackDevices = (rack.devices ?? []).filter((d) => d.mount_face !== 'side')
  const sidePDUs = (rack.devices ?? []).filter((d) => d.mount_face === 'side')

  const vendorBar = (vendor?: string, category?: string) => {
    if (category === 'ups') return '#10b981'
    if (vendor === 'Huawei') return '#e11d48'
    if (vendor === 'Cisco') return '#06b6d4'
    if (vendor === 'H3C') return '#f59e0b'
    return '#38bdf8'
  }

  // Occupied map for 42U down to 1U
  const devAtTopU = new Map<number, Device>()
  const occupiedSlots = new Set<number>()
  for (const d of rackDevices) {
    const startU = d.u_position ?? 1
    const span = Math.max(1, Math.round(d.u_size || 1))
    const topU = Math.min(uHeight, startU + span - 1)
    devAtTopU.set(topU, d)
    for (let u = startU; u <= topU; u++) {
      occupiedSlots.add(u)
    }
  }

  const slotRows: { topU: number; span: number; device?: Device }[] = []
  for (let u = uHeight; u >= 1; ) {
    const dev = devAtTopU.get(u)
    if (dev) {
      const span = Math.max(1, Math.round(dev.u_size || 1))
      slotRows.push({ topU: u, span, device: dev })
      u -= span
    } else if (occupiedSlots.has(u)) {
      u -= 1
    } else {
      slotRows.push({ topU: u, span: 1 })
      u -= 1
    }
  }

  const visibleRows = compactMode && !editMode ? slotRows.filter((r) => r.device) : slotRows

  const catCounts = rackDevices.reduce(
    (acc, d) => {
      const key = d.category || 'other'
      acc[key] = (acc[key] || 0) + 1
      return acc
    },
    {} as Record<string, number>,
  )

  const findNextFreeSlot = (dev: Device, dir: 1 | -1): number | null => {
    const span = Math.max(1, Math.round(dev.u_size || 1))
    const cur = dev.u_position ?? 1
    for (let u = cur + dir; u >= 1 && u + span - 1 <= uHeight; u += dir) {
      if (canPlaceAt(rackDevices, dev.id, u, span, uHeight).ok) {
        return u
      }
    }
    return null
  }

  const handleSaveMeta = () => {
    const before: RackMetaSnapshot = {
      code: rack.code,
      name: rack.name,
      u_height: rack.u_height,
      rated_power_w: rack.rated_power_w,
      max_load_kg: rack.max_load_kg || 1000,
      pos_x: rack.pos_x,
      pos_y: rack.pos_y,
      rotation_deg: rack.rotation_deg,
    }
    const after: RackMetaSnapshot = {
      code: rkCode,
      name: rkName,
      u_height: rkUHeight,
      rated_power_w: rkPowerW,
      max_load_kg: Math.max(50, Number(rkMaxLoadKg) || 1000),
      pos_x: rkPosX,
      pos_y: rkPosY,
      rotation_deg: rkRot,
    }
    onSaveRackMeta(rack.id, before, after)
    setShowMetaForm(false)
  }

  const maxLoadKg = rack.max_load_kg && rack.max_load_kg > 0 ? rack.max_load_kg : 1000
  const estWeightKg = rack.est_weight_kg ?? rackDevices.reduce((sum, d) => sum + (d.weight_kg || 0), 0)
  const weightPct = (estWeightKg / maxLoadKg) * 100

  return (
    <div className="space-y-4">
      {/* Rack Header + Category Chips + Edit/Undo/Redo Toolbar */}
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="flex items-center gap-2 flex-wrap">
            <h2 className="text-sm font-semibold">
              {rack.name} · 物理正立面 ({uHeight}U)
            </h2>
            {editMode && (
              <span className="px-1.5 py-0.5 text-[10px] font-mono border border-sky-500/45 bg-sky-500/15 text-sky-300">
                拖拽编排模式
              </span>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-1.5 mt-1.5 text-[11px] font-mono">
            {Object.entries(catCounts).map(([cat, cnt]) => {
              const meta = categoryMeta(cat)
              return (
                <span key={cat} className="inline-flex items-center gap-1.5 px-2 py-0.5 dcim-subcard">
                  <DeviceCategoryIcon category={cat} size={11} />
                  <span>
                    {meta.label} ×{cnt}
                  </span>
                </span>
              )
            })}
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2 text-xs font-mono tabular-nums">
          <span style={{ color: 'var(--text-2)' }}>
            <strong>{rack.used_u ?? 0}U</strong>/{uHeight}U · <strong>{(livePowerW / 1000).toFixed(1)}</strong>/{(rack.rated_power_w / 1000).toFixed(0)}kW ·{' '}
            <span className={weightPct >= 95 ? 'text-rose-400' : weightPct >= 80 ? 'text-amber-400' : ''}>
              <strong>{Math.round(estWeightKg)}</strong>/{Math.round(maxLoadKg)}kg
            </span>
          </span>
          {!editMode && (
            <button
              type="button"
              onClick={() => setCompactMode((v) => !v)}
              className={`sw-tab py-1 px-2 text-[11px] ${compactMode ? 'sw-tab-active' : ''}`}
            >
              {compactMode ? '展开 42U' : '仅看设备'}
            </button>
          )}
          {canEdit && (
            <button
              type="button"
              onClick={() => {
                setCompactMode(false)
                onToggleEditMode()
              }}
              className={editMode ? 'sw-btn py-1 px-2.5 border-sky-400 text-sky-300' : 'sw-btn-ghost py-1 px-2.5'}
            >
              {editMode ? '完成编排' : '编排机柜'}
            </button>
          )}
        </div>
      </div>

      {/* Edit Mode Toolbar: Undo / Redo / Rack Parameters */}
      {editMode && canEdit && (
        <div className="dcim-subcard p-3 space-y-3 text-xs">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-2">
              <button
                type="button"
                disabled={busy || undoCount === 0}
                onClick={onUndo}
                title={undoLabel ? `撤销: ${undoLabel} (Ctrl+Z)` : '暂无可撤销操作'}
                className="sw-btn-ghost py-1 px-2.5 inline-flex items-center gap-1.5 disabled:opacity-35"
              >
                <Undo2 size={13} />
                <span>撤销{undoCount > 0 ? ` (${undoCount})` : ''}</span>
              </button>
              <button
                type="button"
                disabled={busy || redoCount === 0}
                onClick={onRedo}
                title={redoLabel ? `重做: ${redoLabel} (Ctrl+Y)` : '暂无可重做操作'}
                className="sw-btn-ghost py-1 px-2.5 inline-flex items-center gap-1.5 disabled:opacity-35"
              >
                <Redo2 size={13} />
                <span>重做{redoCount > 0 ? ` (${redoCount})` : ''}</span>
              </button>
              <button
                type="button"
                onClick={() => setShowMetaForm((v) => !v)}
                className={`sw-btn-ghost py-1 px-2.5 inline-flex items-center gap-1.5 ${showMetaForm ? 'text-sky-300 border-sky-500/40' : ''}`}
              >
                <SlidersHorizontal size={12} />
                <span>机柜参数</span>
              </button>
            </div>
            <span className="font-mono text-[11px]" style={{ color: opNotice?.includes('失败') || opNotice?.includes('冲突') ? '#f43f5e' : '#38bdf8' }}>
              {opNotice || '拖动左侧 ⋮⋮ 把手或点击 ▲/▼ 调整 U 位 · Ctrl+Z 撤销'}
            </span>
          </div>

          {/* Inline Rack Metadata Editor */}
          {showMetaForm && (
            <div className="pt-3 border-t grid grid-cols-2 sm:grid-cols-4 gap-2.5 items-end" style={{ borderColor: 'var(--border)' }}>
              <label className="space-y-1">
                <span style={{ color: 'var(--text-3)' }}>机柜编号</span>
                <input value={rkCode} onChange={(e) => setRkCode(e.target.value)} className="w-full dcim-card px-2 py-1.5 font-mono" style={{ color: 'var(--text)' }} />
              </label>
              <label className="space-y-1 sm:col-span-2">
                <span style={{ color: 'var(--text-3)' }}>机柜名称</span>
                <input value={rkName} onChange={(e) => setRkName(e.target.value)} className="w-full dcim-card px-2 py-1.5" style={{ color: 'var(--text)' }} />
              </label>
              <label className="space-y-1">
                <span style={{ color: 'var(--text-3)' }}>总 U 高</span>
                <input type="number" min={12} max={52} value={rkUHeight} onChange={(e) => setRkUHeight(Number(e.target.value))} className="w-full dcim-card px-2 py-1.5 font-mono" style={{ color: 'var(--text)' }} />
              </label>
              <label className="space-y-1">
                <span style={{ color: 'var(--text-3)' }}>额定功率(W)</span>
                <input type="number" step={500} value={rkPowerW} onChange={(e) => setRkPowerW(Number(e.target.value))} className="w-full dcim-card px-2 py-1.5 font-mono" style={{ color: 'var(--text)' }} />
              </label>
              <label className="space-y-1">
                <span style={{ color: 'var(--text-3)' }}>最大承重(kg)</span>
                <input type="number" min={50} max={20000} step={50} value={rkMaxLoadKg} onChange={(e) => setRkMaxLoadKg(Number(e.target.value))} className="w-full dcim-card px-2 py-1.5 font-mono" style={{ color: 'var(--text)' }} />
              </label>
              <label className="space-y-1">
                <span style={{ color: 'var(--text-3)' }}>X / Y 坐标</span>
                <div className="grid grid-cols-2 gap-1">
                  <input type="number" step="0.5" value={rkPosX} onChange={(e) => setRkPosX(Number(e.target.value))} className="dcim-card px-1.5 py-1.5 font-mono" style={{ color: 'var(--text)' }} />
                  <input type="number" step="0.5" value={rkPosY} onChange={(e) => setRkPosY(Number(e.target.value))} className="dcim-card px-1.5 py-1.5 font-mono" style={{ color: 'var(--text)' }} />
                </div>
              </label>
              <label className="space-y-1">
                <span style={{ color: 'var(--text-3)' }}>朝向角(°)</span>
                <input type="number" step={90} value={rkRot} onChange={(e) => setRkRot(Number(e.target.value))} className="w-full dcim-card px-2 py-1.5 font-mono" style={{ color: 'var(--text)' }} />
              </label>
              <div className="flex items-center justify-end gap-1.5">
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => onDeleteRack(rack.id)}
                  className="sw-btn-ghost py-1.5 px-2 text-rose-400"
                  title="删除空机柜"
                >
                  <Trash2 size={13} />
                </button>
                <button type="button" disabled={busy} onClick={handleSaveMeta} className="sw-btn py-1.5 px-3">
                  保存
                </button>
              </div>
            </div>
          )}

          {/* Staging Dropzone & Unracked Devices Shelf */}
          <div
            onDragOver={(e) => {
              if (!dragItem) return
              e.preventDefault()
              setHoverStaging(true)
            }}
            onDragLeave={() => setHoverStaging(false)}
            onDrop={(e) => {
              e.preventDefault()
              setHoverStaging(false)
              setHoverTarget(null)
              if (dragItem && dragItem.fromRackId) {
                onUnrackDevice(dragItem.device)
              }
              setDragItem(null)
            }}
            className={`p-2.5 border border-dashed transition ${
              hoverStaging ? 'border-amber-400 bg-amber-500/10' : 'border-[#2c313d] bg-[#0a0c10]'
            }`}
          >
            <div className="flex items-center justify-between text-[11px] font-mono mb-1.5" style={{ color: 'var(--text-3)' }}>
              <span>待上架暂存区 ({unrackedDevices.length})</span>
              <span>拖入设备暂存腾挪 · 或从此处拖回下方空闲 U 位</span>
            </div>
            {unrackedDevices.length > 0 && (
              <div className="flex flex-wrap gap-2">
                {unrackedDevices.map((ud) => (
                  <div
                    key={ud.id}
                    draggable
                    onDragStart={() =>
                      setDragItem({
                        device: ud,
                        fromRackId: '',
                        fromUPos: 0,
                        uSpan: Math.max(1, Math.round(ud.u_size || 1)),
                      })
                    }
                    onDragEnd={() => {
                      setDragItem(null)
                      setHoverTarget(null)
                      setHoverStaging(false)
                    }}
                    className="dcim-card px-2.5 py-1.5 flex items-center gap-2 cursor-grab active:cursor-grabbing"
                  >
                    <GripVertical size={12} style={{ color: 'var(--text-3)' }} />
                    <DeviceCategoryIcon category={ud.category} size={12} />
                    <span className="font-mono font-medium">{ud.name}</span>
                    <span className="text-[10px] font-mono" style={{ color: 'var(--text-3)' }}>
                      {Math.max(1, Math.round(ud.u_size || 1))}U
                    </span>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      )}

      {/* Mobile Compact A/B PDU Strip (frees full chassis width on small screens) */}
      <div className="md:hidden grid grid-cols-2 gap-2 text-[11px] font-mono">
        <button
          type="button"
          onClick={() => sidePDUs[0] && onOpenDevice(sidePDUs[0].id)}
          className="dcim-subcard px-2.5 py-1.5 flex items-center justify-between cursor-pointer"
        >
          <span className="text-sky-400 font-semibold">PDU-A</span>
          <span style={{ color: 'var(--text-3)' }}>{sidePDUs[0] ? '在线' : 'A路'}</span>
        </button>
        <button
          type="button"
          onClick={() => (sidePDUs[1] || sidePDUs[0]) && onOpenDevice((sidePDUs[1] || sidePDUs[0]).id)}
          className="dcim-subcard px-2.5 py-1.5 flex items-center justify-between cursor-pointer"
        >
          <span className="text-amber-400 font-semibold">PDU-B</span>
          <span style={{ color: 'var(--text-3)' }}>{sidePDUs[1] ? '在线' : 'B路'}</span>
        </button>
      </div>

      {/* Physical Chassis Frame with Left/Right PDU Rails + 42U Grid */}
      <div className="flex gap-2.5 items-stretch">
        {/* Left Vertical PDU-A Rail */}
        <button
          type="button"
          onClick={() => sidePDUs[0] && onOpenDevice(sidePDUs[0].id)}
          className="hidden md:flex w-11 border py-2.5 px-1 flex-col items-center justify-between shrink-0 cursor-pointer hover:border-[#5b5e68] transition"
          style={{ background: '#090b0f', borderColor: 'var(--border-strong)' }}
          title={sidePDUs[0]?.name || 'PDU-A 供电排'}
        >
          <span className="text-[9px] font-mono text-sky-400 font-semibold">PDU-A</span>
          <div className="flex flex-col gap-1">
            {Array.from({ length: 12 }).map((_, i) => (
              <div
                key={i}
                className={`w-5 h-2.5 border ${
                  i < 9 ? 'bg-emerald-500/20 border-emerald-500/50' : 'bg-slate-800/40 border-slate-700'
                }`}
              />
            ))}
          </div>
          <span className="text-[9px] font-mono" style={{ color: 'var(--text-3)' }}>
            {sidePDUs[0] ? '在线' : 'A路'}
          </span>
        </button>

        {/* Center 42U Steel Frame */}
        <div
          className="flex-1 border p-2 space-y-1 min-w-0"
          style={{ background: '#07090d', borderColor: 'var(--border-strong)' }}
        >
          {visibleRows.map((row) => {
            if (!row.device) {
              const inDropSpan = Boolean(hoverTarget && row.topU >= hoverTarget.startU && row.topU <= hoverTarget.topU)
              return (
                <div
                  key={`empty-${row.topU}`}
                  onDragOver={(e) => {
                    if (!editMode || !dragItem) return
                    e.preventDefault()
                    setHoverTarget(resolveDropTarget(rackDevices, dragItem.device.id, row.topU, dragItem.uSpan, uHeight))
                  }}
                  onDrop={(e) => {
                    if (!editMode || !dragItem) return
                    e.preventDefault()
                    const resolved = resolveDropTarget(rackDevices, dragItem.device.id, row.topU, dragItem.uSpan, uHeight)
                    setHoverTarget(null)
                    if (resolved.ok) {
                      onMoveDevice(dragItem.device, rack.id, resolved.startU, dragItem.device.mount_face === 'room' ? 'front' : dragItem.device.mount_face)
                    }
                    setDragItem(null)
                  }}
                  className="flex items-center gap-2 h-[22px] group"
                >
                  <span className="w-8 text-right text-[10px] font-mono shrink-0" style={{ color: 'var(--text-3)' }}>
                    {row.topU}U
                  </span>
                  <div
                    className={`flex-1 h-full border flex items-center justify-between px-2.5 text-[10px] font-mono transition ${
                      inDropSpan
                        ? hoverTarget?.ok
                          ? 'border-emerald-400 bg-emerald-500/20 text-emerald-300'
                          : 'border-rose-500 bg-rose-500/20 text-rose-300'
                        : 'border-dashed'
                    }`}
                    style={
                      inDropSpan
                        ? undefined
                        : {
                            borderColor: '#1d222c',
                            background: 'repeating-linear-gradient(90deg, rgba(255,255,255,0.015) 0 4px, transparent 4px 10px)',
                            color: '#475569',
                          }
                    }
                  >
                    <span>
                      {inDropSpan && hoverTarget
                        ? hoverTarget.ok
                          ? `放置到 ${hoverTarget.topU === hoverTarget.startU ? `${hoverTarget.startU}U` : `${hoverTarget.topU}-${hoverTarget.startU}U`}`
                          : `U位冲突`
                        : '空闲槽位'}
                    </span>
                    {canEdit && onQuickMountU && !inDropSpan && (
                      <button
                        type="button"
                        onClick={() => onQuickMountU(row.topU)}
                        className="opacity-0 group-hover:opacity-100 inline-flex items-center gap-1 text-sky-400 hover:underline cursor-pointer transition"
                      >
                        <Plus size={10} />
                        <span>上架到 {row.topU}U</span>
                      </button>
                    )}
                  </div>
                </div>
              )
            }

            const dev = row.device
            const uSpan = Math.max(1, Math.round(dev.u_size || 1))
            const uStart = dev.u_position ?? 1
            const uEnd = uStart + uSpan - 1
            const devAttrs = (dev.attrs || {}) as Record<string, unknown>
            const stackGroup = typeof devAttrs.stack_group === 'string' ? devAttrs.stack_group : ''
            const stackSlot = devAttrs.stack_member_id !== undefined && devAttrs.stack_member_id !== null ? Number(devAttrs.stack_member_id) : null
            const stackRole = typeof devAttrs.stack_role === 'string' ? devAttrs.stack_role : ''
            const stackProto = typeof devAttrs.stack_protocol === 'string' ? devAttrs.stack_protocol : '堆叠'
            const rowHeightPx = compactMode && !editMode ? Math.max(46, 30 + (uSpan - 1) * 18) : Math.max(38, uSpan * 28 + (uSpan - 1) * 4)
            const isDraggingThis = dragItem?.device.id === dev.id
            const upTarget = editMode ? findNextFreeSlot(dev, 1) : null
            const downTarget = editMode ? findNextFreeSlot(dev, -1) : null

            return (
              <div key={dev.id} className="flex items-stretch gap-2" style={{ minHeight: `${rowHeightPx}px` }}>
                <div
                  className="w-8 flex flex-col justify-center text-right text-[10px] font-mono shrink-0"
                  style={{ color: 'var(--text-2)' }}
                >
                  {uSpan > 1 ? `${uEnd}-${uStart}U` : `${uStart}U`}
                </div>
                <div
                  draggable={editMode && canEdit && !busy}
                  onDragStart={(e) => {
                    if (!editMode) return
                    e.dataTransfer.effectAllowed = 'move'
                    setDragItem({ device: dev, fromRackId: rack.id, fromUPos: uStart, uSpan })
                  }}
                  onDragEnd={() => {
                    setDragItem(null)
                    setHoverTarget(null)
                    setHoverStaging(false)
                  }}
                  onClick={() => {
                    if (!editMode) onOpenDevice(dev.id)
                  }}
                  className={`flex-1 border px-2.5 py-1.5 flex items-center justify-between gap-2 transition min-w-0 ${
                    editMode ? 'cursor-grab active:cursor-grabbing' : 'cursor-pointer hover:border-[#646975]'
                  } ${isDraggingThis ? 'opacity-45 border-dashed border-sky-400' : ''}`}
                  style={{
                    background: '#12151c',
                    borderColor: isDraggingThis
                      ? '#38bdf8'
                      : dev.status === 'critical'
                        ? '#f43f5e'
                        : stackGroup
                          ? 'rgba(139, 92, 246, 0.45)'
                          : '#2a303d',
                  }}
                >
                  <div className="flex items-center gap-2 min-w-0 flex-1">
                    {editMode && (
                      <GripVertical size={14} className="shrink-0 text-slate-400" />
                    )}
                    <span
                      className="w-1 self-stretch shrink-0"
                      style={{ background: vendorBar(dev.vendor, dev.category) }}
                    />
                    <DeviceCategoryIcon category={dev.category} size={14} />
                    <div className="text-left min-w-0 flex-1 overflow-hidden">
                      <div className="text-xs font-semibold text-slate-100 truncate">
                        {dev.name}{' '}
                        <span className="font-normal text-slate-400">
                          · {dev.vendor} {dev.model}
                        </span>
                      </div>
                      <div className="flex items-center gap-1.5 min-w-0 overflow-hidden text-[10px] font-mono text-slate-400 mt-0.5">
                        {stackGroup && (
                          <span
                            title={`${stackProto} · 组 ${stackGroup}`}
                            className={`shrink-0 px-1 py-0 text-[9px] leading-3.5 font-mono border ${
                              stackRole === 'master'
                                ? 'bg-violet-500/20 border-violet-400/60 text-violet-200'
                                : 'bg-indigo-500/15 border-indigo-400/45 text-indigo-300'
                            }`}
                          >
                            堆叠#{stackSlot ?? '-'} {stackRole === 'master' ? '主' : stackRole === 'standby' ? '备' : '成员'}
                          </span>
                        )}
                        <span className="truncate">
                          {dev.mgmt_ip || 'N/A'} · {uSpan}U · {dev.asset_tag}
                          {stackGroup ? ` · ${stackProto}` : ''}
                        </span>
                      </div>
                    </div>
                  </div>

                  {!editMode && (
                    <div
                      className="hidden sm:flex items-center justify-center px-1 py-0.5 border shrink-0 overflow-hidden"
                      style={{
                        background: '#080c15',
                        borderColor: '#252b38',
                        width: '124px',
                        height: `${Math.min(46, 24 + (uSpan - 1) * 12)}px`,
                      }}
                    >
                      <DynamicFaceplateSVG
                        category={dev.category}
                        vendor={dev.vendor}
                        model={dev.model}
                        uSize={uSpan}
                        formFactor={dev.form_factor}
                        portLayout={dev.port_layout}
                        frontImageUrl={dev.front_image_url}
                        powerInputs={dev.power_inputs}
                        compact
                        className="w-full h-full"
                      />
                    </div>
                  )}

                  {editMode ? (
                    <div className="flex items-center gap-1 shrink-0" onClick={(e) => e.stopPropagation()}>
                      <button
                        type="button"
                        disabled={busy || upTarget === null}
                        onClick={() => upTarget !== null && onMoveDevice(dev, rack.id, upTarget)}
                        title={upTarget !== null ? `上移至 ${upTarget}U` : '上方无可用槽位'}
                        className="sw-btn-ghost p-1 disabled:opacity-30"
                      >
                        <ArrowUp size={12} />
                      </button>
                      <button
                        type="button"
                        disabled={busy || downTarget === null}
                        onClick={() => downTarget !== null && onMoveDevice(dev, rack.id, downTarget)}
                        title={downTarget !== null ? `下移至 ${downTarget}U` : '下方无可用槽位'}
                        className="sw-btn-ghost p-1 disabled:opacity-30"
                      >
                        <ArrowDown size={12} />
                      </button>
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => onUnrackDevice(dev)}
                        title="移出到待上架暂存区"
                        className="sw-btn-ghost p-1 text-amber-400"
                      >
                        <PackageMinus size={12} />
                      </button>
                      <button
                        type="button"
                        onClick={() => onOpenDevice(dev.id, 'overview')}
                        className="sw-btn-ghost py-0.5 px-2 text-[11px] inline-flex items-center gap-1"
                        title="直接编辑此设备参数"
                      >
                        <Pencil size={10} />
                        <span>编辑</span>
                      </button>
                    </div>
                  ) : (
                    <div className="flex items-center gap-1.5 shrink-0">
                      {canEdit && (
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation()
                            onOpenDevice(dev.id, 'overview')
                          }}
                          title="编辑此设备"
                          className="sw-btn-ghost py-0.5 px-1.5 text-[11px] inline-flex items-center gap-1 opacity-75 hover:opacity-100"
                        >
                          <Pencil size={10} />
                          <span>编辑</span>
                        </button>
                      )}
                      <StatusBadge status={dev.status} pulse={dev.status === 'critical'} />
                    </div>
                  )}
                </div>
              </div>
            )
          })}
        </div>

        {/* Right Vertical PDU-B Rail */}
        <button
          type="button"
          onClick={() => (sidePDUs[1] || sidePDUs[0]) && onOpenDevice((sidePDUs[1] || sidePDUs[0]).id)}
          className="hidden md:flex w-11 border py-2.5 px-1 flex-col items-center justify-between shrink-0 cursor-pointer hover:border-[#5b5e68] transition"
          style={{ background: '#090b0f', borderColor: 'var(--border-strong)' }}
          title={(sidePDUs[1] || sidePDUs[0])?.name || 'PDU-B 冗余供电排'}
        >
          <span className="text-[9px] font-mono text-amber-400 font-semibold">PDU-B</span>
          <div className="flex flex-col gap-1">
            {Array.from({ length: 12 }).map((_, i) => (
              <div
                key={i}
                className={`w-5 h-2.5 border ${
                  i < 7 ? 'bg-amber-500/20 border-amber-500/50' : 'bg-slate-800/40 border-slate-700'
                }`}
              />
            ))}
          </div>
          <span className="text-[9px] font-mono" style={{ color: 'var(--text-3)' }}>
            B路
          </span>
        </button>
      </div>
    </div>
  )
}
