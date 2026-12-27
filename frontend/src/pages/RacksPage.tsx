import { EntityAttrsEditor } from '../components/ui/EntityAttrsEditor'
import { Suspense, lazy, useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CheckCircle2, ChevronDown, ChevronRight, Layers, PencilRuler, Plus, QrCode, SlidersHorizontal, Wrench } from 'lucide-react'
import { api, type CheckInCondition } from '../api/client'
import type { FloorLayer } from '../app/router'
import type { Device, Location, Rack } from '../api/types'
import { ProfileEditorModal } from '../components/catalog/ProfileEditorModal'
import { ProfilePicker } from '../components/catalog/ProfilePicker'
import { ArchitecturalFloorplan } from '../components/rack/ArchitecturalFloorplan'
import { DeviceCategoryIcon, formFactorMeta } from '../components/rack/DeviceCategoryIcon'
import { RackElevationView, type RackMetaSnapshot } from '../components/rack/RackElevationView'
import { StatusBadge } from '../components/ui/StatusBadge'

const RoomFloorplanEditor = lazy(() =>
  import('../components/rack/RoomFloorplanEditor').then((m) => ({ default: m.RoomFloorplanEditor })),
)
const PowerRoutingMap = lazy(() =>
  import('../components/rack/PowerRoutingMap').then((m) => ({ default: m.PowerRoutingMap })),
)
const QrLabelModal = lazy(() =>
  import('../components/ui/QrLabelModal').then((m) => ({ default: m.QrLabelModal })),
)
const DeviceBatchImportModal = lazy(() =>
  import('../components/rack/DeviceBatchImportModal').then((m) => ({ default: m.DeviceBatchImportModal })),
)
const RackCapacityPlannerModal = lazy(() =>
  import('../components/rack/RackCapacityPlannerModal').then((m) => ({ default: m.RackCapacityPlannerModal })),
)

type RackEditOp =
  | {
      kind: 'move_device'
      label: string
      deviceId: string
      deviceName: string
      fromRackId: string
      fromUPos: number
      fromFace: string
      toRackId: string
      toUPos: number
      toFace: string
    }
  | {
      kind: 'update_rack'
      label: string
      rackId: string
      before: RackMetaSnapshot
      after: RackMetaSnapshot
    }

interface Props {
  roomId: string
  selectedRackId: string
  layer: FloorLayer
  scanMode?: boolean
  canEdit: boolean
  onSelectRoom: (roomId: string) => void
  onSelectRack: (rackId: string) => void
  onSelectLayer: (layer: FloorLayer) => void
  onDismissScan?: () => void
  onOpenDevice: (deviceId: string, initialTab?: 'ports' | 'overview') => void
}

function collectBuildings(nodes: Location[]): Location[] {
  const out: Location[] = []
  const walk = (list: Location[]) => {
    for (const n of list) {
      if (n.type === 'building' || n.type === 'city' || n.type === 'floor') out.push(n)
      if (n.children) walk(n.children)
    }
  }
  walk(nodes)
  return out
}

function buildGroupedRooms(tree: Location[]): { groupLabel: string; rooms: Location[] }[] {
  const groups = new Map<string, Location[]>()
  const walk = (nodes: Location[], chain: string[]) => {
    for (const n of nodes) {
      if (n.type === 'room') {
        const lbl = chain.length > 0 ? chain.join(' · ') : '其他区域'
        const arr = groups.get(lbl) ?? []
        arr.push(n)
        groups.set(lbl, arr)
      } else if (n.children && n.children.length > 0) {
        walk(n.children, [...chain, n.name])
      }
    }
  }
  walk(tree, [])
  return Array.from(groups.entries()).map(([groupLabel, rooms]) => ({ groupLabel, rooms }))
}

export function RacksPage({
  roomId,
  selectedRackId,
  layer,
  scanMode = false,
  canEdit,
  onSelectRoom,
  onSelectRack,
  onSelectLayer,
  onDismissScan,
  onOpenDevice,
}: Props) {
  const qc = useQueryClient()
  const { data: locData, isError: locationError, refetch: refetchLocations } = useQuery({ queryKey: ['locations'], queryFn: api.locationsTree })
  const { data: profData } = useQuery({ queryKey: ['profiles'], queryFn: api.profiles, enabled: canEdit })
  const rooms = locData?.rooms ?? []
  const activeRoomId = roomId || rooms[0]?.id || ''
  const activeRoom = rooms.find((r) => r.id === activeRoomId)
  useEffect(() => { if (!roomId && activeRoomId) onSelectRoom(activeRoomId) }, [roomId, activeRoomId, onSelectRoom])

  // Single BFF request for entire room floorplan + racks + sensors + live telemetry
  const { data: roomView, isError: roomError, refetch: refetchRoom } = useQuery({
    queryKey: ['room-view', activeRoomId],
    queryFn: () => api.roomView(activeRoomId),
    enabled: Boolean(activeRoomId),
    refetchInterval: 60000,
  })

  const [panelMode, setPanelMode] = useState<'none' | 'edit_room' | 'new_room' | 'new_rack' | 'new_device'>('none')
  const [importModalOpen, setImportModalOpen] = useState(false)
  const [capacityModalOpen, setCapacityModalOpen] = useState(false)
  const [formMsg, setFormMsg] = useState('')
  const [editMode, setEditMode] = useState(false)
  const [actionMenuOpen, setActionMenuOpen] = useState(false)
  const [toolboxOpen, setToolboxOpen] = useState(false)
  const [sensorsOpen, setSensorsOpen] = useState(false)
  const [mapViewMode, setMapViewMode] = useState<'floorplan' | 'power'>('floorplan')
  const [floorEditorOpen, setFloorEditorOpen] = useState(false)
  const [qrOpen, setQrOpen] = useState(false)
  const [rackBusy, setRackBusy] = useState(false)
  const [opNotice, setOpNotice] = useState('')
  const [undoStack, setUndoStack] = useState<RackEditOp[]>([])
  const [redoStack, setRedoStack] = useState<RackEditOp[]>([])
  const devVersionMap = useRef<Map<string, number>>(new Map())
  const actionMenuRef = useRef<HTMLDivElement>(null)
  const toolboxRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!actionMenuOpen && !toolboxOpen) return
    const onDocClick = (e: MouseEvent) => {
      const target = e.target as Node
      if (actionMenuOpen && actionMenuRef.current && !actionMenuRef.current.contains(target)) {
        setActionMenuOpen(false)
      }
      if (toolboxOpen && toolboxRef.current && !toolboxRef.current.contains(target)) {
        setToolboxOpen(false)
      }
    }
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setActionMenuOpen(false)
        setToolboxOpen(false)
      }
    }
    document.addEventListener('mousedown', onDocClick)
    document.addEventListener('keydown', onKeyDown)
    return () => {
      document.removeEventListener('mousedown', onDocClick)
      document.removeEventListener('keydown', onKeyDown)
    }
  }, [actionMenuOpen, toolboxOpen])

  // Room form state
  const [rmParentId, setRmParentId] = useState('')
  const [rmCode, setRmCode] = useState('')
  const [rmName, setRmName] = useState('')
  const [rmOwner, setRmOwner] = useState('')
  const [rmBgUrl, setRmBgUrl] = useState('')

  // New Rack form state
  const [rkCode, setRkCode] = useState('')
  const [rkName, setRkName] = useState('')
  const [rkUHeight, setRkUHeight] = useState(42)
  const [rkPowerW, setRkPowerW] = useState(8000)
  const [rkMaxLoadKg, setRkMaxLoadKg] = useState(1000)
  const [rkPosX, setRkPosX] = useState(0)
  const [rkPosY, setRkPosY] = useState(0)
  const [rkRot, setRkRot] = useState(0)

  // New Device form state
  const [dvName, setDvName] = useState('')
  const [dvProfileId, setDvProfileId] = useState('')
  const [dvRackId, setDvRackId] = useState('')
  const [dvUPos, setDvUPos] = useState(1)
  const [dvFace, setDvFace] = useState<'front' | 'rear' | 'side' | 'room'>('front')
  const [dvAsset, setDvAsset] = useState('')
  const [dvIP, setDvIP] = useState('')
  const [quickProfileModalOpen, setQuickProfileModalOpen] = useState(false)

  const racks = useMemo(() => roomView?.racks ?? [], [roomView?.racks])
  const sensors = useMemo(() => roomView?.sensors ?? [], [roomView?.sensors])
  const unracked = useMemo(() => roomView?.unracked ?? [], [roomView?.unracked])
  const floorDevices = useMemo(() => {
    const map = new Map<string, Device>()
    for (const s of sensors) map.set(s.id, s)
    for (const u of unracked) {
      const nonRack = Boolean(u.form_factor && u.form_factor !== 'rack')
      if (nonRack || u.mount_face === 'room' || u.room_pos_x > 10 || u.room_pos_y > 10) {
        map.set(u.id, u)
      }
    }
    return Array.from(map.values())
  }, [sensors, unracked])
  const powerFeeds = roomView?.power_feeds ?? []
  const tempByDev = roomView?.temp_by_dev ?? {}
  const leakByDev = roomView?.leak_by_dev ?? {}
  const powerByDev = roomView?.power_by_dev ?? {}

  useEffect(() => {
    for (const rk of racks) {
      for (const d of rk.devices ?? []) {
        devVersionMap.current.set(d.id, d.version)
      }
    }
    for (const u of unracked) {
      devVersionMap.current.set(u.id, u.version)
    }
  }, [racks, unracked])

  const activeRack: Rack | undefined =
    racks.find((r) => r.id === selectedRackId) ??
    (selectedRackId ? racks.find((r) => r.code.toLowerCase() === selectedRackId.toLowerCase()) : undefined) ??
    (scanMode && selectedRackId ? undefined : racks[0])

  const rackDetailRef = useRef<HTMLDivElement | null>(null)
  const [rackCheckInOpen, setRackCheckInOpen] = useState(scanMode)
  const [rackCheckInCond, setRackCheckInCond] = useState<CheckInCondition>('ok')
  const [rackCheckInNote, setRackCheckInNote] = useState('')
  const [rackCheckInMsg, setRackCheckInMsg] = useState('')

  const { data: rackCheckInsData } = useQuery({
    queryKey: ['rack-check-ins', activeRack?.id],
    queryFn: () => api.rackCheckIns(activeRack!.id, 5),
    enabled: Boolean(activeRack?.id),
  })
  const latestRackCheckIn = rackCheckInsData?.items?.[0]

  const rackCheckInMut = useMutation({
    mutationFn: () => {
      if (!activeRack) throw new Error('扫码机柜不存在，请重新扫描')
      return api.rackCheckIn(activeRack.id, {
        condition: rackCheckInCond,
        note: rackCheckInNote.trim(),
        source: scanMode ? 'qr_scan' : 'manual',
      })
    },
    onSuccess: () => {
      setRackCheckInMsg('整柜现场盘点已入库 ✓')
      setRackCheckInNote('')
      void qc.invalidateQueries({ queryKey: ['rack-check-ins', activeRack?.id] })
      setTimeout(() => setRackCheckInMsg(''), 3500)
    },
    onError: (err: Error) => setRackCheckInMsg(`打卡失败：${err.message}`),
  })

  useEffect(() => {
    if (scanMode && activeRack) {
      setRackCheckInOpen(true)
      rackDetailRef.current?.scrollIntoView({ behavior: 'smooth', block: 'nearest' })
    }
  }, [scanMode, activeRack])
  const hasLeak = sensors.some((s) => s.category === 'water_leak' && (s.status === 'critical' || (leakByDev[s.id] ?? 0) >= 1))

  const avgRoomTemp = (() => {
    const vals = sensors.filter((s) => s.category === 'temp_humi').filter((s) => s.status === 'online').map((s) => tempByDev[s.id]).filter((v) => v !== undefined && Number.isFinite(v))
    if (vals.length === 0) return null
    return vals.reduce((a, b) => a + b, 0) / vals.length
  })()

  const rackLivePowerW = (rk: Rack) => {
    const liveSum = (rk.devices ?? []).reduce((acc, d) => acc + (powerByDev[d.id] ?? 0), 0)
    return (rk.devices ?? []).some((d) => powerByDev[d.id] !== undefined) ? liveSum : (rk.est_power_w ?? 0)
  }

  const rackWorstStatus = (rk: Rack): Device['status'] => {
    if ((rk.devices ?? []).some((d) => d.status === 'critical')) return 'critical'
    if ((rk.devices ?? []).some((d) => d.status === 'warning')) return 'warning'
    if ((rk.devices ?? []).some((d) => d.status === 'offline')) return 'offline'
    if ((rk.devices ?? []).some((d) => d.status === 'maintenance')) return 'maintenance'
    if ((rk.devices ?? []).some((d) => d.status === 'unknown')) return 'unknown'
    return (rk.devices ?? []).length ? 'online' : 'unknown'
  }

  const roomTotalDevices = racks.reduce((acc, rk) => acc + (rk.device_count ?? 0), 0) + sensors.length
  const roomTotalPowerKW = racks.reduce((acc, rk) => acc + rackLivePowerW(rk), 0) / 1000
  const roomRatedPowerKW = racks.reduce((acc, rk) => acc + (rk.rated_power_w || 0), 0) / 1000

  const createRoomMut = useMutation({
    mutationFn: () =>
      api.createLocation({
        parent_id: rmParentId || collectBuildings(locData?.tree ?? [])[0]?.id,
        type: 'room',
        code: rmCode,
        name: rmName,
        attrs: rmOwner ? { owner: rmOwner } : {},
      }),
    onSuccess: (created) => {
      setPanelMode('none')
      setFormMsg('机房已创建')
      void qc.invalidateQueries({ queryKey: ['locations'] })
      onSelectRoom(created.id)
    },
    onError: (e: Error) => setFormMsg(e.message),
  })

  const updateRoomMut = useMutation({
    mutationFn: () =>
      api.updateLocation(activeRoomId, {
        code: rmCode,
        name: rmName,
        floorplan_cfg: rmBgUrl.trim() ? { bg_image_url: rmBgUrl.trim() } : undefined,
        attrs: rmOwner ? { owner: rmOwner } : undefined,
      }),
    onSuccess: () => {
      setPanelMode('none')
      setFormMsg('机房信息已更新')
      void qc.invalidateQueries({ queryKey: ['locations'] })
    },
    onError: (e: Error) => setFormMsg(e.message),
  })

  const createRackMut = useMutation({
    mutationFn: () =>
      api.createRack({
        room_id: activeRoomId,
        code: rkCode,
        name: rkName || rkCode,
        u_height: rkUHeight,
        rated_power_w: rkPowerW,
        max_load_kg: rkMaxLoadKg,
        pos_x: rkPosX,
        pos_y: rkPosY,
        pos_z: 0,
        rotation_deg: rkRot,
      }),
    onSuccess: (created) => {
      setPanelMode('none')
      setFormMsg('机柜已创建')
      void qc.invalidateQueries({ queryKey: ['room-view', activeRoomId] })
      void qc.invalidateQueries({ queryKey: ['locations'] })
      onSelectRack(created.id)
    },
    onError: (e: Error) => setFormMsg(e.message),
  })

  const deleteRackMut = useMutation({
    mutationFn: (id: string) => api.deleteRack(id),
    onSuccess: () => {
      setEditMode(false)
      setOpNotice('空机柜已移除')
      void qc.invalidateQueries({ queryKey: ['room-view', activeRoomId] })
      void qc.invalidateQueries({ queryKey: ['locations'] })
      onSelectRack('')
    },
    onError: (e: Error) => setOpNotice(`删除失败: ${e.message}`),
  })

  const createDeviceMut = useMutation({
    mutationFn: () =>
      api.createDevice({
        room_id: activeRoomId,
        rack_id: dvFace === 'room' ? undefined : dvRackId || activeRack?.id || undefined,
        u_position: dvFace === 'room' ? undefined : dvUPos,
        mount_face: dvFace,
        profile_id: dvProfileId || profData?.items[0]?.id || '',
        name: dvName,
        asset_tag: dvAsset,
        mgmt_ip: dvIP,
      }),
    onSuccess: (created) => {
      setPanelMode('none')
      setDvName('')
      setDvAsset('')
      setDvIP('')
      setFormMsg('设备已上架并生成端口面板')
      void qc.invalidateQueries({ queryKey: ['room-view', activeRoomId] })
      void qc.invalidateQueries({ queryKey: ['locations'] })
      onOpenDevice(created.id)
    },
    onError: (e: Error) => setFormMsg(e.message),
  })

  const executeOp = useCallback(
    async (op: RackEditOp, direction: 'apply' | 'revert') => {
      setRackBusy(true)
      try {
        if (op.kind === 'move_device') {
          const targetRack = direction === 'apply' ? op.toRackId : op.fromRackId
          const targetU = direction === 'apply' ? op.toUPos : op.fromUPos
          const targetFace = direction === 'apply' ? op.toFace : op.fromFace
          const latestVer = devVersionMap.current.get(op.deviceId)
          const updated = await api.updateDevice(op.deviceId, {
            rack_id: targetRack,
            u_position: targetU,
            mount_face: targetFace,
            version: latestVer,
          })
          if (updated?.version) {
            devVersionMap.current.set(op.deviceId, updated.version)
          }
          setOpNotice(direction === 'apply' ? `已执行: ${op.label}` : `已撤销: ${op.label}`)
        } else {
          const snap = direction === 'apply' ? op.after : op.before
          await api.updateRack(op.rackId, snap)
          setOpNotice(direction === 'apply' ? `已更新机柜参数: ${snap.code}` : `已撤销机柜修改: ${snap.code}`)
        }
        await qc.invalidateQueries({ queryKey: ['room-view', activeRoomId] })
        await qc.invalidateQueries({ queryKey: ['locations'] })
        return true
      } catch (e) {
        setOpNotice(`操作失败: ${e instanceof Error ? e.message : '未知错误'}`)
        return false
      } finally {
        setRackBusy(false)
      }
    },
    [activeRoomId, qc],
  )

  const handleMoveDevice = async (dev: Device, targetRackId: string, targetUPos: number, targetFace?: string) => {
    const fromRack = dev.rack_id || ''
    const fromU = dev.u_position ?? 0
    const nextFace = targetFace || (dev.mount_face === 'room' ? 'front' : dev.mount_face)
    if (fromRack === targetRackId && fromU === targetUPos && dev.mount_face === nextFace) return
    const op: RackEditOp = {
      kind: 'move_device',
      label: targetRackId ? `${dev.name} 移至 ${targetUPos}U` : `${dev.name} 移入暂存区`,
      deviceId: dev.id,
      deviceName: dev.name,
      fromRackId: fromRack,
      fromUPos: fromU,
      fromFace: dev.mount_face,
      toRackId: targetRackId,
      toUPos: targetUPos,
      toFace: nextFace,
    }
    const ok = await executeOp(op, 'apply')
    if (ok) {
      setUndoStack((prev) => [...prev, op])
      setRedoStack([])
    }
  }

  const handleUnrackDevice = async (dev: Device) => {
    await handleMoveDevice(dev, '', 0, 'front')
  }

  const handleSaveRackMeta = async (rackId: string, before: RackMetaSnapshot, after: RackMetaSnapshot) => {
    const op: RackEditOp = {
      kind: 'update_rack',
      label: `修改机柜 ${before.code} 参数`,
      rackId,
      before,
      after,
    }
    const ok = await executeOp(op, 'apply')
    if (ok) {
      setUndoStack((prev) => [...prev, op])
      setRedoStack([])
    }
  }

  const handleUndo = useCallback(async () => {
    if (rackBusy || undoStack.length === 0) return
    const last = undoStack[undoStack.length - 1]
    const ok = await executeOp(last, 'revert')
    if (ok) {
      setUndoStack((prev) => prev.slice(0, -1))
      setRedoStack((prev) => [...prev, last])
    }
  }, [executeOp, rackBusy, undoStack])

  const handleRedo = useCallback(async () => {
    if (rackBusy || redoStack.length === 0) return
    const last = redoStack[redoStack.length - 1]
    const ok = await executeOp(last, 'apply')
    if (ok) {
      setRedoStack((prev) => prev.slice(0, -1))
      setUndoStack((prev) => [...prev, last])
    }
  }, [executeOp, rackBusy, redoStack])

  useEffect(() => {
    if (!editMode) return
    const onKeyDown = (e: KeyboardEvent) => {
      const tag = (e.target as HTMLElement | null)?.tagName
      if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'z') {
        e.preventDefault()
        if (e.shiftKey) void handleRedo()
        else void handleUndo()
      } else if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'y') {
        e.preventDefault()
        void handleRedo()
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [editMode, handleRedo, handleUndo])

  const openRoomEdit = () => {
    if (!activeRoom) return
    setRmCode(activeRoom.code)
    setRmName(activeRoom.name)
    setRmOwner(String((activeRoom.attrs as Record<string, unknown>)?.owner || ''))
    setRmBgUrl(String((activeRoom.floorplan_cfg as Record<string, unknown>)?.bg_image_url || ''))
    setPanelMode(panelMode === 'edit_room' ? 'none' : 'edit_room')
  }

  const roomGroups = buildGroupedRooms(locData?.tree ?? [])

  return (
    <div className="space-y-5">
      {(locationError || roomError) && <p role="alert" className="dcim-card p-3">机房数据加载失败。<button className="sw-btn" onClick={() => { void refetchLocations(); void refetchRoom() }}>重试</button></p>}
      {/* Compact Unified Room Command Bar (No Cluttered Button Spread) */}
      <div className="dcim-card px-3.5 py-3 sm:px-4 flex flex-col sm:flex-row sm:flex-wrap sm:items-center sm:justify-between gap-2.5 sm:gap-3 text-xs">
        <div className="flex items-center gap-2 min-w-0 w-full sm:w-auto sm:flex-initial">
          <span className="text-[11px] font-mono shrink-0" style={{ color: 'var(--text-3)' }}>
            机房
          </span>
          <select
            aria-label="选择机房"
            value={activeRoomId}
            onChange={(e) => onSelectRoom(e.target.value)}
            className="dcim-subcard px-2.5 py-1.5 font-mono flex-1 min-w-0 sm:min-w-[240px] max-w-full cursor-pointer"
            style={{ color: 'var(--text)' }}
          >
            {roomGroups.length > 0
              ? roomGroups.map((g) => (
                  <optgroup key={g.groupLabel} label={g.groupLabel}>
                    {g.rooms.map((rm) => (
                      <option key={rm.id} value={rm.id}>
                        {rm.name} ({rm.code})
                      </option>
                    ))}
                  </optgroup>
                ))
              : rooms.map((rm) => (
                  <option key={rm.id} value={rm.id}>
                    {rm.code} · {rm.name}
                  </option>
                ))}
          </select>
          <span className="hidden md:inline text-[11px] font-mono shrink-0" style={{ color: 'var(--text-3)' }}>
            {rooms.length} 机房
          </span>
        </div>

        <div className="flex flex-wrap items-center gap-2 w-full sm:w-auto">
          {/* Compact 4-Layer Map Mode Switcher */}
          <div className="inline-flex border p-0.5" style={{ background: 'var(--surface)', borderColor: 'var(--border)' }}>
            {(
              [
                ['status', '状态'],
                ['temp', '温度'],
                ['power', '功率'],
                ['u', 'U位'],
              ] as const
            ).map(([k, label]) => (
              <button
                key={k}
                type="button"
                onClick={() => onSelectLayer(k)}
                className={`px-2 py-1 text-[11px] cursor-pointer transition ${
                  layer === k ? 'bg-[#1f2430] text-slate-100 font-medium' : 'text-slate-400 hover:text-slate-200'
                }`}
              >
                {label}
              </button>
            ))}
          </div>

          {canEdit && activeRack && (
            <button
              type="button"
              onClick={() => setEditMode((v) => !v)}
              className={`px-2.5 py-1.5 border inline-flex items-center gap-1.5 cursor-pointer transition ${
                editMode ? 'border-sky-400 bg-sky-500/15 text-sky-300 font-medium' : 'sw-btn-ghost'
              }`}
            >
              <SlidersHorizontal size={12} />
              <span>{editMode ? `退出编排 (${activeRack.code})` : '编排机柜'}</span>
            </button>
          )}

          {activeRoomId && (
            <div ref={toolboxRef} className="relative">
              <button
                type="button"
                aria-expanded={toolboxOpen}
                aria-haspopup="menu"
                onClick={() => {
                  setActionMenuOpen(false)
                  setToolboxOpen((v) => !v)
                }}
                className="sw-btn-ghost py-1.5 px-2.5 inline-flex items-center gap-1.5"
              >
                <Wrench size={12} />
                <span>机房工具箱</span>
                <ChevronDown size={12} className={`transition-transform ${toolboxOpen ? 'rotate-180' : ''}`} />
              </button>
              {toolboxOpen && (
                <div
                  role="menu"
                  className="absolute right-0 mt-1.5 w-52 border shadow-xl z-30 py-1 text-xs"
                  style={{ background: 'var(--rail)', borderColor: 'var(--border-strong)' }}
                >
                  <button
                    type="button"
                    role="menuitem"
                    onClick={() => {
                      setToolboxOpen(false)
                      setCapacityModalOpen(true)
                    }}
                    className="w-full text-left px-3 py-2 hover:bg-white/5 cursor-pointer flex flex-col gap-0.5"
                  >
                    <span className="font-medium">容量规划与上架推荐</span>
                    <span className="text-[10px]" style={{ color: 'var(--text-3)' }}>
                      评估机柜 U 位、电力余量并智能选位
                    </span>
                  </button>
                  {canEdit && (
                    <button
                      type="button"
                      role="menuitem"
                      onClick={() => {
                        setToolboxOpen(false)
                        setImportModalOpen(true)
                      }}
                      className="w-full text-left px-3 py-2 hover:bg-white/5 cursor-pointer flex flex-col gap-0.5"
                    >
                      <span className="font-medium">批量 CSV 导入设备</span>
                      <span className="text-[10px]" style={{ color: 'var(--text-3)' }}>
                        模板校验并一键批量上架资产
                      </span>
                    </button>
                  )}
                  <a
                    role="menuitem"
                    href={api.devicesExportUrl(activeRoomId)}
                    download
                    onClick={() => setToolboxOpen(false)}
                    className="block w-full text-left px-3 py-2 hover:bg-white/5 cursor-pointer"
                  >
                    <div className="font-medium">导出设备台账 CSV</div>
                    <div className="text-[10px]" style={{ color: 'var(--text-3)' }}>
                      下载当前机房全量设备清单
                    </div>
                  </a>
                  {activeRack && (
                    <button
                      type="button"
                      role="menuitem"
                      onClick={() => {
                        setToolboxOpen(false)
                        setQrOpen(true)
                      }}
                      className="w-full text-left px-3 py-2 border-t hover:bg-white/5 cursor-pointer flex items-center gap-2"
                      style={{ borderColor: 'var(--border)' }}
                    >
                      <QrCode size={12} className="shrink-0" style={{ color: 'var(--text-3)' }} />
                      <div className="min-w-0">
                        <div className="font-medium truncate">机柜扫码标签 ({activeRack.code})</div>
                        <div className="text-[10px]" style={{ color: 'var(--text-3)' }}>
                          生成离线二维码 / NFC 贴纸
                        </div>
                      </div>
                    </button>
                  )}
                </div>
              )}
            </div>
          )}

          {canEdit && (
            <div ref={actionMenuRef} className="relative">
              <button
                type="button"
                aria-expanded={actionMenuOpen}
                aria-haspopup="menu"
                onClick={() => {
                  setToolboxOpen(false)
                  setActionMenuOpen((v) => !v)
                }}
                className="sw-btn py-1.5 px-3 inline-flex items-center gap-1.5"
              >
                <Plus size={12} />
                <span>资产操作</span>
                <ChevronDown size={12} className={`transition-transform ${actionMenuOpen ? 'rotate-180' : ''}`} />
              </button>
              {actionMenuOpen && (
                <div
                  className="absolute right-0 mt-1.5 w-48 border shadow-xl z-30 py-1 text-xs"
                  style={{ background: 'var(--rail)', borderColor: 'var(--border-strong)' }}
                >
                  <button
                    type="button"
                    onClick={() => {
                      setActionMenuOpen(false)
                      setDvRackId(activeRack?.id || '')
                      setDvProfileId(profData?.items[0]?.id || '')
                      setPanelMode(panelMode === 'new_device' ? 'none' : 'new_device')
                    }}
                    className="w-full text-left px-3 py-2 hover:bg-white/5 cursor-pointer flex items-center justify-between"
                  >
                    <span>+ 上架设备 / 添加探头</span>
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setActionMenuOpen(false)
                      setRkCode(`A0${racks.length + 1}`)
                      setRkName(`A0${racks.length + 1} 扩展机柜`)
                      setRkUHeight(42)
                      setRkPowerW(8000)
                      setRkPosX(racks.length * 1.2)
                      setRkPosY(0)
                      setPanelMode(panelMode === 'new_rack' ? 'none' : 'new_rack')
                    }}
                    className="w-full text-left px-3 py-2 hover:bg-white/5 cursor-pointer"
                  >
                    + 新建机柜
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      setActionMenuOpen(false)
                      setRmCode('')
                      setRmName('')
                      setRmOwner('')
                      setPanelMode(panelMode === 'new_room' ? 'none' : 'new_room')
                    }}
                    className="w-full text-left px-3 py-2 hover:bg-white/5 cursor-pointer"
                  >
                    + 新建机房
                  </button>
                  {activeRoom && (
                    <button
                      type="button"
                      onClick={() => {
                        setActionMenuOpen(false)
                        openRoomEdit()
                      }}
                      className="w-full text-left px-3 py-2 border-t hover:bg-white/5 cursor-pointer"
                      style={{ borderColor: 'var(--border)' }}
                    >
                      编辑当前机房信息
                    </button>
                  )}
                </div>
              )}
            </div>
          )}

          {formMsg && <span className="font-mono text-emerald-500">{formMsg}</span>}
        </div>
      </div>

      {(panelMode === 'new_room' || panelMode === 'edit_room') && canEdit && (
        <div className="dcim-card p-5 space-y-3 text-xs">
          <div className="flex items-center justify-between">
            <h3 className="font-semibold">{panelMode === 'new_room' ? '新建机房' : `编辑机房：${activeRoom?.name}`}</h3>
            <button onClick={() => setPanelMode('none')} className="sw-btn-ghost py-1 px-2">关闭</button>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-4 gap-3 items-end">
            {panelMode === 'new_room' && (
              <select
                value={rmParentId || collectBuildings(locData?.tree ?? [])[0]?.id || ''}
                onChange={(e) => setRmParentId(e.target.value)}
                className="dcim-subcard px-2.5 py-2"
                style={{ color: 'var(--text)' }}
              >
                {collectBuildings(locData?.tree ?? []).map((b) => (
                  <option key={b.id} value={b.id}>{b.name} ({b.type})</option>
                ))}
              </select>
            )}
            <input value={rmCode} onChange={(e) => setRmCode(e.target.value)} placeholder="编码（如 ROOM-GZ-2F）" className="dcim-subcard px-2.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
            <input value={rmName} onChange={(e) => setRmName(e.target.value)} placeholder="机房名称（如 2F 汇聚机房）" className="dcim-subcard px-2.5 py-2" style={{ color: 'var(--text)' }} />
            <input value={rmOwner} onChange={(e) => setRmOwner(e.target.value)} placeholder="属地负责人（可选）" className="dcim-subcard px-2.5 py-2" style={{ color: 'var(--text)' }} />
            {panelMode === 'edit_room' && (
              <input value={rmBgUrl} onChange={(e) => setRmBgUrl(e.target.value)} placeholder="CAD 平面底图 URL（可选）" className="dcim-subcard px-2.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
            )}
            <button
              disabled={createRoomMut.isPending || updateRoomMut.isPending}
              onClick={() => (panelMode === 'new_room' ? createRoomMut.mutate() : updateRoomMut.mutate())}
              className="sw-btn"
            >
              保存机房
            </button>
          </div>
        </div>
      )}

      {panelMode === 'new_rack' && canEdit && (
        <div className="dcim-card p-5 space-y-3 text-xs">
          <div className="flex items-center justify-between">
            <h3 className="font-semibold">新建机柜</h3>
            <button onClick={() => setPanelMode('none')} className="sw-btn-ghost py-1 px-2">关闭</button>
          </div>
          <div className="grid grid-cols-2 sm:grid-cols-4 lg:grid-cols-8 gap-3 items-end">
            <label className="space-y-1">
              <span style={{ color: 'var(--text-3)' }}>机柜编号</span>
              <input value={rkCode} onChange={(e) => setRkCode(e.target.value)} className="w-full dcim-subcard px-2.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
            </label>
            <label className="space-y-1 sm:col-span-2">
              <span style={{ color: 'var(--text-3)' }}>机柜名称</span>
              <input value={rkName} onChange={(e) => setRkName(e.target.value)} className="w-full dcim-subcard px-2.5 py-2" style={{ color: 'var(--text)' }} />
            </label>
            <label className="space-y-1">
              <span style={{ color: 'var(--text-3)' }}>总 U 高</span>
              <input type="number" value={rkUHeight} onChange={(e) => setRkUHeight(Number(e.target.value))} className="w-full dcim-subcard px-2.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
            </label>
            <label className="space-y-1">
              <span style={{ color: 'var(--text-3)' }}>额定功率(W)</span>
              <input type="number" value={rkPowerW} onChange={(e) => setRkPowerW(Number(e.target.value))} className="w-full dcim-subcard px-2.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
            </label>
            <label className="space-y-1">
              <span style={{ color: 'var(--text-3)' }}>最大承重(kg)</span>
              <input type="number" min={50} max={20000} step={50} value={rkMaxLoadKg} onChange={(e) => setRkMaxLoadKg(Number(e.target.value))} className="w-full dcim-subcard px-2.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
            </label>
            <label className="space-y-1">
              <span style={{ color: 'var(--text-3)' }}>X / Y / 角度</span>
              <div className="grid grid-cols-3 gap-1">
                <input type="number" step="0.5" value={rkPosX} onChange={(e) => setRkPosX(Number(e.target.value))} className="dcim-subcard px-1.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
                <input type="number" step="0.5" value={rkPosY} onChange={(e) => setRkPosY(Number(e.target.value))} className="dcim-subcard px-1.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
                <input type="number" value={rkRot} onChange={(e) => setRkRot(Number(e.target.value))} className="dcim-subcard px-1.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
              </div>
            </label>
            <button
              disabled={createRackMut.isPending}
              onClick={() => createRackMut.mutate()}
              className="sw-btn"
            >
              保存机柜
            </button>
          </div>
        </div>
      )}

      {panelMode === 'new_device' && canEdit && (
        <div className="dcim-card p-5 space-y-3 text-xs">
          <div className="flex items-center justify-between">
            <h3 className="font-semibold">上架设备 / 添加动环探头</h3>
            <button onClick={() => setPanelMode('none')} className="sw-btn-ghost py-1 px-2">关闭</button>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-3 lg:grid-cols-7 gap-3 items-end">
            <label className="space-y-1 sm:col-span-2">
              <span style={{ color: 'var(--text-3)' }}>设备名称</span>
              <input value={dvName} onChange={(e) => setDvName(e.target.value)} placeholder="如 BJ-A3F-SW03" className="w-full dcim-subcard px-2.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
            </label>
            <div className="space-y-1 sm:col-span-2">
              <span className="block" style={{ color: 'var(--text-3)' }}>
                硬件设备型号
              </span>
              <ProfilePicker
                profiles={profData?.items ?? []}
                value={dvProfileId}
                onChange={(nextId) => {
                  setDvProfileId(nextId)
                  const picked = (profData?.items ?? []).find((p) => p.id === nextId)
                  if (picked && ((picked.form_factor && picked.form_factor !== 'rack') || picked.u_size === 0)) {
                    setDvFace('room')
                  } else if (picked && dvFace === 'room') {
                    setDvFace('front')
                  }
                }}
                onQuickCreate={() => setQuickProfileModalOpen(true)}
              />
            </div>
            <label className="space-y-1">
              <span style={{ color: 'var(--text-3)' }}>安装方式</span>
              <select value={dvFace} onChange={(e) => setDvFace(e.target.value as typeof dvFace)} className="w-full dcim-subcard px-2.5 py-2" style={{ color: 'var(--text)' }}>
                <option value="front">机柜前面板</option>
                <option value="rear">机柜后面板</option>
                <option value="side">机柜侧装 (PDU)</option>
                <option value="room">机房落地 / 非机架 (塔式/电池柜/探头)</option>
              </select>
            </label>
            {dvFace !== 'room' && (
              <>
                <label className="space-y-1">
                  <span style={{ color: 'var(--text-3)' }}>所属机柜 / U位</span>
                  <div className="flex gap-1">
                    <select value={dvRackId} onChange={(e) => setDvRackId(e.target.value)} className="flex-1 dcim-subcard px-1.5 py-2 font-mono" style={{ color: 'var(--text)' }}>
                      {racks.map((rk) => (
                        <option key={rk.id} value={rk.id}>{rk.code}</option>
                      ))}
                    </select>
                    <input type="number" min={1} max={42} value={dvUPos} onChange={(e) => setDvUPos(Number(e.target.value))} className="w-14 dcim-subcard px-1.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
                  </div>
                </label>
              </>
            )}
            <label className="space-y-1">
              <span style={{ color: 'var(--text-3)' }}>管理 IP</span>
              <input value={dvIP} onChange={(e) => setDvIP(e.target.value)} placeholder="10.10.x.x" className="w-full dcim-subcard px-2.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
            </label>
            <label className="space-y-1">
              <span style={{ color: 'var(--text-3)' }}>资产编号</span>
              <input value={dvAsset} onChange={(e) => setDvAsset(e.target.value)} placeholder="AST-..." className="w-full dcim-subcard px-2.5 py-2 font-mono" style={{ color: 'var(--text)' }} />
            </label>
            <button disabled={createDeviceMut.isPending || !dvName.trim()} onClick={() => createDeviceMut.mutate()} className="sw-btn">
              确认上架
            </button>
          </div>
        </div>
      )}

      {scanMode && selectedRackId && !activeRack && <p role="alert" className="text-rose-400">扫码目标机柜不存在，请重新扫描或手动选择机柜。</p>}
      {canEdit && activeRoom && <EntityAttrsEditor key={activeRoom.id} attrs={activeRoom.attrs ?? {}} onSave={async (attrs) => { await api.updateLocation(activeRoom.id, { attrs }); await qc.invalidateQueries({ queryKey: ['locations'] }) }}/> }
      {/* Room Capacity & Telemetry Summary Strip */}
      <div className="grid grid-cols-2 sm:grid-cols-4 gap-4 text-xs">
        <div className="dcim-card px-4 py-3">
          <div style={{ color: 'var(--text-3)' }}>机柜数量</div>
          <div className="text-lg font-semibold font-mono tabular-nums mt-0.5">{racks.length} 柜</div>
        </div>
        <div className="dcim-card px-4 py-3">
          <div style={{ color: 'var(--text-3)' }}>机房设备总量</div>
          <div className="text-lg font-semibold font-mono tabular-nums mt-0.5">{roomTotalDevices} 台</div>
        </div>
        <div className="dcim-card px-4 py-3">
          <div style={{ color: 'var(--text-3)' }}>机房负载（缺测时估算）</div>
          <div className="text-lg font-semibold font-mono tabular-nums mt-0.5 text-sky-400">
            {roomTotalPowerKW.toFixed(1)} <span className="text-xs font-normal" style={{ color: 'var(--text-3)' }}>/ {roomRatedPowerKW.toFixed(0)} kW</span>
          </div>
        </div>
        <div className="dcim-card px-4 py-3">
          <div style={{ color: 'var(--text-3)' }}>动环、安防与无线</div>
          <div className="text-lg font-semibold font-mono tabular-nums mt-0.5 text-emerald-500">{sensors.length} 路</div>
        </div>
      </div>

      <div className="grid grid-cols-1 xl:grid-cols-12 gap-5 sm:gap-6 items-start">
        {/* Left 6 Cols: Architectural Room Blueprint + Rack Switch Strip + Env Sensors */}
        <div className="xl:col-span-6 space-y-5 min-w-0">
          <div className={`dcim-card p-3.5 sm:p-5 space-y-4 ${hasLeak ? 'siteward-glow-stage' : ''}`}>
            <div className="flex flex-col sm:flex-row sm:flex-wrap sm:items-center sm:justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <div className="inline-flex border p-0.5 text-xs" style={{ background: 'var(--surface)', borderColor: 'var(--border)' }}>
                  <button
                    type="button"
                    onClick={() => setMapViewMode('floorplan')}
                    className={`px-2.5 py-1 cursor-pointer transition ${
                      mapViewMode === 'floorplan' ? 'bg-[#1f2430] text-slate-100 font-semibold' : 'text-slate-400 hover:text-slate-200'
                    }`}
                  >
                    建筑平面图
                  </button>
                  <button
                    type="button"
                    onClick={() => setMapViewMode('power')}
                    className={`px-2.5 py-1 cursor-pointer transition ${
                      mapViewMode === 'power' ? 'bg-[#1f2430] text-slate-100 font-semibold' : 'text-slate-400 hover:text-slate-200'
                    }`}
                  >
                    供电路线图
                  </button>
                </div>
                <span className="text-xs font-mono" style={{ color: 'var(--text-3)' }}>
                  {activeRoom?.code || ''} · {racks.length} 柜
                </span>
                {canEdit && activeRoom && (
                  <button
                    type="button"
                    onClick={() => setFloorEditorOpen(true)}
                    className="sw-btn-ghost py-1 px-2 text-xs inline-flex items-center gap-1"
                  >
                    <PencilRuler size={12} />
                    <span>空间布局编辑</span>
                  </button>
                )}
              </div>
              {racks.length > 0 && (
                <div className="flex items-center gap-1.5">
                  <select
                    aria-label="选择机柜"
                    value={activeRack?.id || ''}
                    onChange={(e) => { onDismissScan?.(); onSelectRack(e.target.value) }}
                    className="dcim-subcard px-2 py-1 text-xs font-mono cursor-pointer"
                    style={{ color: 'var(--text)' }}
                  >
                    {racks.map((rk) => (
                      <option key={rk.id} value={rk.id}>
                        {rk.code} · {rk.device_count ?? 0} 台
                      </option>
                    ))}
                  </select>
                </div>
              )}
            </div>

            {mapViewMode === 'floorplan' ? (
              <ArchitecturalFloorplan
                roomName={activeRoom?.name || '核心机房'}
                floorplanCfg={activeRoom?.floorplan_cfg}
                bgImageUrl={String((activeRoom?.floorplan_cfg as Record<string, unknown>)?.bg_image_url || '')}
                racks={racks}
                sensors={floorDevices}
                activeRackId={activeRack?.id}
                layer={layer}
                avgRoomTemp={avgRoomTemp}
                hasLeak={hasLeak}
                tempByDev={tempByDev}
                leakByDev={leakByDev}
                powerByDev={powerByDev}
                onSelectRack={(id) => { onDismissScan?.(); onSelectRack(id) }}
                onOpenDevice={onOpenDevice}
              />
            ) : (
              <Suspense fallback={<div className="py-12 text-center text-xs font-mono" style={{ color: 'var(--text-3)' }}>加载供电路线图...</div>}>
                <PowerRoutingMap
                  roomName={activeRoom?.name || '核心机房'}
                  racks={racks}
                  sensors={sensors}
                  powerFeeds={powerFeeds}
                  powerByDev={powerByDev}
                  onSelectRack={(id) => { onDismissScan?.(); onSelectRack(id) }}
                  onOpenDevice={onOpenDevice}
                />
              </Suspense>
            )}
          </div>

          <div className="dcim-card p-4 space-y-3">
            <button
              type="button"
              onClick={() => setSensorsOpen((v) => !v)}
              className="w-full flex items-center justify-between text-left cursor-pointer"
            >
              <div className="flex items-center gap-2 text-xs font-semibold">
                <ChevronRight size={13} className={`transition-transform ${sensorsOpen ? 'rotate-90' : ''}`} />
                <Layers size={13} className="text-emerald-400" />
                <span>机房落地/塔式设备、动环与安防 ({sensors.length} 台/路)</span>
              </div>
              <div className="flex items-center gap-2 text-[11px] font-mono">
                <StatusBadge status={hasLeak ? 'critical' : 'online'} label={hasLeak ? '存在水浸告警' : '环境正常'} pulse={hasLeak} />
                <span style={{ color: 'var(--text-3)' }}>{sensorsOpen ? '收起' : '展开'}</span>
              </div>
            </button>

            {(sensorsOpen || hasLeak) && (
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5 pt-1">
                {sensors.map((s) => {
                  const isCrit = s.status === 'critical' || (leakByDev[s.id] ?? 0) >= 1
                  const isWarn = s.status === 'warning'
                  const temp = tempByDev[s.id]
                  const sAttrs = (s.attrs || {}) as Record<string, unknown>
                  const subMeta =
                    temp !== undefined
                      ? `实测 ${temp.toFixed(1)}°C`
                      : s.category === 'access_control'
                        ? `门锁 ${String(sAttrs.lock_state ?? '未知')}`
                        : s.category === 'camera'
                          ? `${String(sAttrs.record_status ?? '未知')}`
                          : s.category === 'ap'
                            ? `${String(sAttrs.ssid || 'Wi-Fi')} · ${String(sAttrs.connected_clients ?? '未知')} 终端`
                            : s.category === 'ups_battery'
                              ? `SOH ${String(sAttrs.battery_soh_pct ?? '未知')}%`
                              : ''
                  const badgeLbl = isCrit
                    ? s.category === 'water_leak'
                      ? '水浸告警'
                      : '严重告警'
                    : isWarn
                      ? '状态异常'
                      : s.status === 'online' ? '在线' : s.status === 'offline' ? '离线' : s.status === 'maintenance' ? '维护' : '未知'
                  return (
                    <button
                      key={s.id}
                      onClick={() => onOpenDevice(s.id)}
                      className={`w-full dcim-subcard p-3 flex items-center justify-between gap-2 text-left cursor-pointer hover:opacity-90 transition ${
                        isCrit ? 'alarm-glow border-rose-500' : ''
                      }`}
                    >
                      <div className="flex items-center gap-2.5 min-w-0">
                        <DeviceCategoryIcon category={s.category} size={14} />
                        <div className="min-w-0">
                          <div className="flex items-center gap-1.5">
                            <span className="text-xs font-semibold truncate">{s.name}</span>
                            {s.form_factor && s.form_factor !== 'rack' && (
                              <span
                                className="px-1 py-0.2 border font-mono text-[9px] shrink-0"
                                style={{
                                  borderColor: `${formFactorMeta(s.form_factor, s.u_size).color}66`,
                                  color: formFactorMeta(s.form_factor, s.u_size).color,
                                }}
                              >
                                {formFactorMeta(s.form_factor, s.u_size).short}
                              </span>
                            )}
                          </div>
                          <div className="text-[11px] font-mono mt-0.5 truncate" style={{ color: 'var(--text-3)' }}>
                            {s.mgmt_ip || s.model || ''}
                            {s.weight_kg ? ` · ${s.weight_kg}kg` : ''}
                            {subMeta ? ` · ${subMeta}` : ''}
                          </div>
                        </div>
                      </div>
                      <StatusBadge status={isCrit ? 'critical' : isWarn ? 'warning' : s.status} label={badgeLbl} pulse={isCrit} />
                    </button>
                  )
                })}
              </div>
            )}
          </div>
        </div>

        {/* Right 6 Cols: Full 42U Physical Rack Elevation + Drag-Drop & Undo/Redo Editor */}
        <div
          ref={rackDetailRef}
          className={`xl:col-span-6 dcim-card p-5 space-y-4 ${activeRack && rackWorstStatus(activeRack) === 'critical' ? 'siteward-glow-stage' : ''}`}
        >
          {activeRack && canEdit && <EntityAttrsEditor key={activeRack.id} attrs={activeRack.attrs ?? {}} onSave={async (attrs) => { await api.updateRack(activeRack.id, { attrs }); await qc.invalidateQueries({ queryKey: ['room-view', activeRoomId] }) }}/> }
          {activeRack && (
            <div className="space-y-2.5">
              <div className="flex flex-wrap items-center justify-between gap-2 text-[11px]">
                <div className="flex flex-wrap items-center gap-2 font-mono" style={{ color: 'var(--text-3)' }}>
                  {latestRackCheckIn ? (
                    <span className="px-2 py-0.5 border border-emerald-500/35 bg-emerald-500/10 text-emerald-400">
                      最近盘点：{new Date(latestRackCheckIn.occurred_at).toLocaleString()} · {latestRackCheckIn.actor} ·{' '}
                      {latestRackCheckIn.condition === 'ok'
                        ? '正常'
                        : latestRackCheckIn.condition === 'mismatch'
                          ? '铭牌/U位不符'
                          : latestRackCheckIn.condition === 'missing'
                            ? '缺失'
                            : '异常'}
                    </span>
                  ) : (
                    <span>尚无现场盘点打卡记录</span>
                  )}
                </div>
                {canEdit && (
                  <button
                    type="button"
                    onClick={() => setRackCheckInOpen((v) => !v)}
                    className={rackCheckInOpen ? 'sw-btn py-1 px-2.5 inline-flex items-center gap-1' : 'sw-btn-ghost py-1 px-2 inline-flex items-center gap-1'}
                  >
                    <CheckCircle2 size={12} />
                    <span>机柜盘点打卡</span>
                  </button>
                )}
              </div>

              {rackCheckInOpen && canEdit && (
                <div className="dcim-subcard p-3 space-y-2 border border-emerald-500/40 text-xs">
                  <div className="flex flex-wrap items-center justify-between gap-2 text-[11px]">
                    <span className="font-semibold text-emerald-400">
                      {scanMode ? `扫码定位 · ${activeRack.code} 现场盘点打卡` : `${activeRack.code} 整柜现场盘点打卡`}
                    </span>
                    <div className="flex items-center gap-2">
                      {rackCheckInMsg && <span className="font-mono text-emerald-400">{rackCheckInMsg}</span>}
                      {scanMode && onDismissScan && (
                        <button
                          type="button"
                          onClick={() => {
                            setRackCheckInOpen(false)
                            onDismissScan()
                          }}
                          className="text-[11px] underline"
                          style={{ color: 'var(--text-3)' }}
                        >
                          关闭扫码条
                        </button>
                      )}
                    </div>
                  </div>
                  <div className="grid grid-cols-2 sm:grid-cols-4 gap-1.5 text-[11px]">
                    {(
                      [
                        ['ok', '✓ 机柜账实相符'],
                        ['warning', '⚠ 告警/理线异常'],
                        ['mismatch', '⇄ 资产数量不符'],
                        ['missing', '✕ 标识缺失'],
                      ] as const
                    ).map(([val, lbl]) => (
                      <button
                        key={val}
                        type="button"
                        onClick={() => setRackCheckInCond(val)}
                        className="py-1.5 px-2 border text-center cursor-pointer"
                        style={{
                          borderColor: rackCheckInCond === val ? 'var(--accent)' : 'var(--border)',
                          background: rackCheckInCond === val ? 'var(--accent-soft)' : 'var(--bg)',
                          color: rackCheckInCond === val ? 'var(--accent)' : 'var(--text-2)',
                        }}
                      >
                        {lbl}
                      </button>
                    ))}
                  </div>
                  <div className="flex flex-col sm:flex-row gap-2">
                    <input
                      value={rackCheckInNote}
                      onChange={(e) => setRackCheckInNote(e.target.value)}
                      placeholder="现场备注（如门锁闭锁、冷通道正常、跳线已整理）"
                      className="sw-input text-xs flex-1"
                    />
                    <button
                      type="button"
                      disabled={rackCheckInMut.isPending}
                      onClick={() => rackCheckInMut.mutate()}
                      className="sw-btn text-xs px-3.5 shrink-0"
                    >
                      {rackCheckInMut.isPending ? '提交中...' : '提交整柜打卡'}
                    </button>
                  </div>
                </div>
              )}
            </div>
          )}
          {activeRack ? (
            <RackElevationView
              rack={activeRack}
              unrackedDevices={unracked}
              livePowerW={rackLivePowerW(activeRack)}
              canEdit={canEdit}
              editMode={editMode}
              busy={rackBusy}
              undoCount={undoStack.length}
              redoCount={redoStack.length}
              undoLabel={undoStack[undoStack.length - 1]?.label}
              redoLabel={redoStack[redoStack.length - 1]?.label}
              opNotice={opNotice}
              onToggleEditMode={() => setEditMode((v) => !v)}
              onUndo={() => void handleUndo()}
              onRedo={() => void handleRedo()}
              onMoveDevice={(d, rId, uP, face) => void handleMoveDevice(d, rId, uP, face)}
              onUnrackDevice={(d) => void handleUnrackDevice(d)}
              onSaveRackMeta={(rId, bef, aft) => void handleSaveRackMeta(rId, bef, aft)}
              onDeleteRack={(rId) => deleteRackMut.mutate(rId)}
              onOpenDevice={(did, initTab) => onOpenDevice(did, initTab)}
              onQuickMountU={(uPos, face) => {
                setDvRackId(activeRack.id)
                setDvUPos(uPos)
                setDvFace(face === 'rear' ? 'rear' : 'front')
                setDvProfileId(profData?.items[0]?.id || '')
                setPanelMode('new_device')
              }}
            />
          ) : (
            <div className="text-xs py-12 text-center" style={{ color: 'var(--text-3)' }}>
              暂无机柜数据
            </div>
          )}
        </div>
      </div>

      {activeRack && qrOpen && (
        <Suspense fallback={null}>
          <QrLabelModal
            open={qrOpen}
            onClose={() => setQrOpen(false)}
            code={activeRack.code}
            title={activeRack.name}
            subtitle={activeRoom?.name}
            deepLinkPath={`/rooms/${encodeURIComponent(activeRoomId)}?rack=${encodeURIComponent(activeRack.id)}&scan=1`}
            metaLines={[
              `高度 ${activeRack.u_height}U · 额定 ${(activeRack.rated_power_w / 1000).toFixed(1)} kW`,
              `已上架 ${activeRack.device_count ?? 0} 台设备`,
            ]}
          />
        </Suspense>
      )}

      {capacityModalOpen && (
        <Suspense fallback={null}>
          <RackCapacityPlannerModal
            activeRoomId={activeRoomId}
            activeRoomName={activeRoom?.name}
            onLocateRack={(targetRoomId, targetRackId) => {
              if (targetRoomId && targetRoomId !== activeRoomId) {
                onSelectRoom(targetRoomId)
              }
              onSelectRack(targetRackId)
            }}
            onClose={() => setCapacityModalOpen(false)}
          />
        </Suspense>
      )}

      {importModalOpen && activeRoomId && (
        <Suspense fallback={null}>
          <DeviceBatchImportModal
            defaultRoomId={activeRoomId}
            defaultRoomName={activeRoom?.name}
            onClose={() => setImportModalOpen(false)}
            onImported={async (created) => {
              setFormMsg(`已通过 CSV 成功批量导入 ${created} 台设备`)
              await qc.invalidateQueries({ queryKey: ['room-view', activeRoomId] })
              await qc.invalidateQueries({ queryKey: ['devices'] })
            }}
          />
        </Suspense>
      )}

      {quickProfileModalOpen && (
        <ProfileEditorModal
          profile={null}
          onClose={() => setQuickProfileModalOpen(false)}
          onSaved={(saved) => {
            setDvProfileId(saved.id)
            setFormMsg(`已创建并选中新型号：${saved.vendor} ${saved.model}`)
          }}
        />
      )}

      {floorEditorOpen && activeRoom && (
        <Suspense fallback={null}>
          <RoomFloorplanEditor
            room={activeRoom}
            racks={racks}
            sensors={floorDevices}
            onClose={() => setFloorEditorOpen(false)}
            onSaved={async () => {
              setFormMsg('机房形状、面积与设备空间位置已保存')
              await qc.invalidateQueries({ queryKey: ['locations'] })
              await qc.invalidateQueries({ queryKey: ['room-view', activeRoomId] })
            }}
          />
        </Suspense>
      )}
    </div>
  )
}
