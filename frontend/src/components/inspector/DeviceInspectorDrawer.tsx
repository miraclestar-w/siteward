import { EntityAttrsEditor } from '../ui/EntityAttrsEditor'
import { configDiff } from '../../lib/configDiff'
import { useEffect, useRef, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, CheckCircle2, ChevronLeft, ChevronRight, Copy, Layers, MapPin, Pencil, QrCode, X } from 'lucide-react'
import { api, type CheckInCondition } from '../../api/client'
import type { InterfaceItem, JSONMap } from '../../api/types'
import { DynamicFaceplateSVG } from '../catalog/DynamicFaceplateSVG'
import { DeviceCategoryIcon, categoryMeta, formFactorMeta } from '../rack/DeviceCategoryIcon'
import { DeviceConfigTab, DeviceEventsTab, DeviceTimelineTab } from './DeviceInspectorAuxTabs'
import { DeviceOverviewTab } from './DeviceOverviewTab'
import { DevicePortsTab } from './DevicePortsTab'
import { QrLabelModal } from '../ui/QrLabelModal'
import { StatusBadge } from '../ui/StatusBadge'

interface Props {
  deviceId: string
  selectedPortId: string
  initialTab?: 'ports' | 'overview'
  scanMode?: boolean
  isDark: boolean
  canEdit: boolean
  telemetryEnabled?: boolean
  onSelectDevice?: (deviceId: string, portId?: string) => void
  onSelectPort: (portId: string) => void
  onClose: () => void
  onLocateRoom: (roomId: string, rackId?: string) => void
}

export function DeviceInspectorDrawer({
  deviceId,
  selectedPortId,
  initialTab,
  scanMode = false,
  isDark,
  canEdit,
  telemetryEnabled = false,
  onSelectDevice,
  onSelectPort,
  onClose,
  onLocateRoom,
}: Props) {
  const qc = useQueryClient()
  const [tab, setTab] = useState<'overview' | 'ports' | 'events' | 'config' | 'timeline'>('overview')
  const [cfgSubTab, setCfgSubTab] = useState<'diff' | 'telegraf'>('diff')
  const [copiedKey, setCopiedKey] = useState('')
  const [collectBusy, setCollectBusy] = useState(false)
  const [collectMsg, setCollectMsg] = useState('')
  const [telMinutes, setTelMinutes] = useState<15 | 45 | 180>(45)
  const [telStepSec, setTelStepSec] = useState<5 | 15 | 60>(60)
  const [stackUnifiedView, setStackUnifiedView] = useState(false)
  const [qrOpen, setQrOpen] = useState(false)
  const [checkInOpen, setCheckInOpen] = useState(scanMode)
  const [checkInCond, setCheckInCond] = useState<CheckInCondition>('ok')
  const [checkInNote, setCheckInNote] = useState('')
  const [checkInMsg, setCheckInMsg] = useState('')

  const { data, isLoading } = useQuery({
    queryKey: ['device-view', deviceId],
    queryFn: () => api.deviceView(deviceId),
    enabled: Boolean(deviceId),
    refetchInterval: 15000,
  })

  const dev = data?.device
  const interfaces = dev?.interfaces ?? []
  const configs = data?.configs ?? []
  const events = data?.events ?? []

  const { data: roomRacksData } = useQuery({
    queryKey: ['racks', dev?.room_id],
    queryFn: () => api.racks(dev?.room_id),
    enabled: Boolean(dev?.room_id),
  })
  const currentRack = (roomRacksData?.items ?? []).find((r) => r.id === dev?.rack_id)
  const siblingDevices = currentRack?.devices ?? []
  const siblingIdx = siblingDevices.findIndex((d) => d.id === dev?.id)

  const { data: telegrafData } = useQuery({
    queryKey: ['device-telegraf', deviceId],
    queryFn: () => api.deviceTelegrafConfig(deviceId),
    enabled: Boolean(deviceId) && tab === 'config' && cfgSubTab === 'telegraf' && canEdit,
  })

  const {
    data: timelineData,
    isLoading: timelineLoading,
    refetch: refetchTimeline,
  } = useQuery({
    queryKey: ['device-timeline', deviceId],
    queryFn: () => api.deviceTimeline(deviceId, 60),
    enabled: Boolean(deviceId) && tab === 'timeline',
  })

  const stackMembers = data?.stack_members ?? []
  const devAttrs = (dev?.attrs || {}) as Record<string, unknown>
  const stackGroup = typeof devAttrs.stack_group === 'string' ? devAttrs.stack_group : ''
  const stackMemberId = devAttrs.stack_member_id !== undefined && devAttrs.stack_member_id !== null ? Number(devAttrs.stack_member_id) : undefined
  const stackRole = typeof devAttrs.stack_role === 'string' ? devAttrs.stack_role : ''
  const stackProtocol = typeof devAttrs.stack_protocol === 'string' ? devAttrs.stack_protocol : '堆叠系统'

  const allLocalIfaces =
    stackUnifiedView && stackMembers.length > 1
      ? stackMembers.flatMap((m) => m.interfaces ?? [])
      : interfaces

  const activeIf: InterfaceItem | undefined =
    allLocalIfaces.find((i) => i.id === selectedPortId || i.name === selectedPortId) ??
    interfaces.find((i) => i.id === selectedPortId || i.name === selectedPortId) ??
    allLocalIfaces.find((i) => Boolean(i.peer_device_id)) ??
    allLocalIfaces.find((i) => i.port_category === 'sfp_plus' || i.port_category === 'sfp28') ??
    allLocalIfaces[0]

  const { data: ifTel } = useQuery({
    queryKey: ['if-telemetry', activeIf?.id, telMinutes, telStepSec],
    queryFn: () => api.interfaceTelemetry(activeIf!.id, telMinutes, telStepSec),
    enabled: Boolean(activeIf?.id) && tab === 'ports' && telemetryEnabled,
    refetchInterval: telStepSec <= 15 ? 5000 : 15000,
  })

  const { data: peerViewData } = useQuery({
    queryKey: ['device-view', activeIf?.peer_device_id],
    queryFn: () => api.deviceView(activeIf!.peer_device_id!),
    enabled: Boolean(activeIf?.peer_device_id) && tab === 'ports',
  })
  const peerDev = peerViewData?.device
  const peerInterfaces = peerDev?.interfaces ?? []
  const peerStackMembers = peerViewData?.stack_members ?? []

  // Inline Edit State
  const [editName, setEditName] = useState('')
  const [editAsset, setEditAsset] = useState('')
  const [editSerial, setEditSerial] = useState('')
  const [editIP, setEditIP] = useState('')
  const [editRackId, setEditRackId] = useState('')
  const [editUPos, setEditUPos] = useState(1)
  const [editFace, setEditFace] = useState<'front' | 'rear' | 'side' | 'room'>('front')
  const [editStatus, setEditStatus] = useState<'online' | 'warning' | 'critical' | 'offline' | 'maintenance' | 'unknown'>('online')
  const [editAttrs, setEditAttrs] = useState<JSONMap>({})
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [saveMsg, setSaveMsg] = useState('')

  const initializedDevice = useRef('')
  const editBaseline = useRef<typeof dev>(undefined)
  useEffect(() => {
    if (!dev) { initializedDevice.current = ''; editBaseline.current = undefined }
    if (dev && initializedDevice.current !== dev.id) {
      initializedDevice.current = dev.id
      editBaseline.current = dev
      setEditName(dev.name)
      setEditAsset(dev.asset_tag)
      setEditSerial(dev.serial_number || '')
      setEditIP(dev.mgmt_ip)
      setEditRackId(dev.rack_id || '')
      setEditUPos(dev.u_position ?? 1)
      setEditFace((dev.mount_face as typeof editFace) || 'front')
      setEditStatus(dev.status)
      setEditAttrs({ ...(dev.attrs || {}) })
      setConfirmDelete(false)
      setSaveMsg('')
      if (initialTab) {
        setTab(initialTab)
      } else if ((dev.interfaces?.length ?? 0) > 0 && dev.category === 'switch') {
        setTab('ports')
      } else {
        setTab('overview')
      }
    }
  }, [dev, initialTab])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])

  const patchMut = useMutation({
    mutationFn: () => {
      if (!dev) return Promise.reject(new Error('no device'))
      const base = editBaseline.current ?? dev
      const body: {
        name?: string
        asset_tag?: string
        serial_number?: string
        mgmt_ip?: string
        rack_id?: string
        u_position?: number
        mount_face?: string
        status?: string
        attrs?: JSONMap
        version?: number
      } = { version: editBaseline.current?.version ?? base.version }
      if (editName !== base.name) body.name = editName
      if (editAsset !== base.asset_tag) body.asset_tag = editAsset
      if (editSerial !== (base.serial_number || '')) body.serial_number = editSerial
      if (editIP !== base.mgmt_ip) body.mgmt_ip = editIP
      if (editRackId !== (base.rack_id || '')) body.rack_id = editRackId
      if (editUPos !== (base.u_position ?? 1)) body.u_position = editUPos
      if (editFace !== base.mount_face) body.mount_face = editFace
      if (editStatus !== base.status) body.status = editStatus
      body.attrs = { ...editAttrs }
      for (const key of Object.keys(base.attrs ?? {})) if (!(key in editAttrs)) body.attrs[key] = null
      return api.updateDevice(dev.id, body)
    },
    onSuccess: () => {
      setSaveMsg('已保存并写入变更审计 ✓')
      void qc.invalidateQueries({ queryKey: ['device-view', deviceId] })
      void qc.invalidateQueries({ queryKey: ['room-view'] })
      setTimeout(() => setSaveMsg(''), 2500)
    },
    onError: (err: Error) => setSaveMsg(`保存失败: ${err.message}`),
  })

  const deleteDevMut = useMutation({
    mutationFn: () => api.deleteDevice(dev!.id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['room-view'] })
      void qc.invalidateQueries({ queryKey: ['locations'] })
      onClose()
    },
    onError: (err: Error) => setSaveMsg(`删除失败: ${err.message}`),
  })

  const patchIfMut = useMutation({
    mutationFn: (payload: { description: string; peer_label: string; admin_status: 'up' | 'down' }) =>
      api.updateInterface(activeIf!.id, payload),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['device-view', deviceId] })
    },
  })

  const ackEvMut = useMutation({
    mutationFn: (id: number) => api.ackEvent(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['device-view', deviceId] })
      void qc.invalidateQueries({ queryKey: ['events'] })
    },
  })

  const resolveEvMut = useMutation({
    mutationFn: (id: number) => api.resolveEvent(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['device-view', deviceId] })
      void qc.invalidateQueries({ queryKey: ['events'] })
      void qc.invalidateQueries({ queryKey: ['room-view'] })
    },
  })

  const checkInMut = useMutation({
    mutationFn: () =>
      api.deviceCheckIn(deviceId, {
        condition: checkInCond,
        note: checkInNote.trim(),
        source: scanMode ? 'qr_scan' : 'manual',
        verified_u: dev?.u_position,
      }),
    onSuccess: () => {
      setCheckInMsg('现场盘点已记入生命周期轨迹 ✓')
      setCheckInNote('')
      void qc.invalidateQueries({ queryKey: ['device-timeline', deviceId] })
      setTimeout(() => setCheckInMsg(''), 3500)
    },
    onError: (err: Error) => setCheckInMsg(`打卡失败：${err.message}`),
  })

  useEffect(() => {
    if (scanMode) setCheckInOpen(true)
  }, [scanMode, deviceId])

  if (!deviceId) return null

  const copyText = (key: string, text: string) => {
    void navigator.clipboard.writeText(text)
    setCopiedKey(key)
    setTimeout(() => setCopiedKey(''), 1200)
  }

  const latestCfg = configs[0]
  const prevCfg = configs[1]
  const diffLines = latestCfg ? configDiff(prevCfg?.content, latestCfg.content) : []

  const catInfo = categoryMeta(dev?.category)
  const uSpan = Math.max(1, Math.round(dev?.u_size || 1))
  const uLabel = dev?.u_position ? (uSpan > 1 ? `${dev.u_position + uSpan - 1}-${dev.u_position}U` : `${dev.u_position}U`) : '未固定槽位'
  const openEventsCnt = events.filter((e) => !e.resolved_at).length

  return (
    <div
      className="fixed inset-0 z-50 flex items-end sm:items-center justify-center p-0 sm:p-6 bg-black/60 backdrop-blur-[2px]"
      onClick={onClose}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label={dev?.name || '设备详情卡片'}
        onClick={(e) => e.stopPropagation()}
        className="w-full h-[94vh] sm:h-auto sm:max-w-[920px] sm:max-h-[88vh] min-w-0 border flex flex-col shadow-2xl"
        style={{ background: 'var(--rail)', borderColor: 'var(--border-strong)' }}
      >
        <div className="px-3.5 py-3 sm:px-5 sm:py-3.5 border-b space-y-2.5 shrink-0" style={{ borderColor: 'var(--border)' }}>
          <div className="flex flex-wrap items-start justify-between gap-2 sm:gap-3">
            <div className="flex items-start gap-3 min-w-0">
              <DeviceCategoryIcon category={dev?.category} size={18} />
              <div className="min-w-0">
                <div className="flex items-center gap-2 flex-wrap">
                  <h2 className="text-sm font-semibold truncate">{dev?.name ?? (isLoading ? '加载设备中...' : deviceId)}</h2>
                  {dev && <StatusBadge status={dev.status} pulse={dev.status === 'critical'} />}
                  <span className="px-1.5 py-0.5 text-[10px] font-mono border border-[#2d323e] bg-[#16181f] text-slate-300">
                    {catInfo.label}
                  </span>
                  {stackGroup && (
                    <span className="px-1.5 py-0.5 text-[10px] font-mono border border-violet-400/60 bg-violet-500/20 text-violet-200 inline-flex items-center gap-1">
                      <Layers size={10} />
                      <span>
                        {stackProtocol} · 槽位 #{stackMemberId ?? '-'}{' '}
                        {stackRole === 'master' ? '主(Master)' : stackRole === 'standby' ? '备(Standby)' : '成员'}
                      </span>
                    </span>
                  )}
                </div>
                {dev && (
                  <div className="text-[11px] font-mono mt-1 flex items-center gap-2 flex-wrap" style={{ color: 'var(--text-3)' }}>
                    <span>
                      {dev.vendor} · {dev.model}
                    </span>
                    <span>|</span>
                    <span className="text-sky-400">{currentRack ? `${currentRack.code} · ${uLabel}` : uLabel}</span>
                    {dev.rated_power_w ? (
                      <>
                        <span>|</span>
                        <span>{dev.rated_power_w} W</span>
                      </>
                    ) : null}
                  </div>
                )}
              </div>
            </div>

            <div className="flex items-center gap-1.5 shrink-0">
              {dev && canEdit && tab !== 'overview' && (
                <button
                  type="button"
                  onClick={() => setTab('overview')}
                  className="sw-btn py-1 px-2.5 inline-flex items-center gap-1"
                  title="切换到设备编辑表单"
                >
                  <Pencil size={12} />
                  <span>编辑参数</span>
                </button>
              )}
              {dev && canEdit && (
                <button
                  type="button"
                  onClick={() => setCheckInOpen((v) => !v)}
                  className={checkInOpen ? 'sw-btn py-1 px-2.5 inline-flex items-center gap-1' : 'sw-btn-ghost py-1 px-2 inline-flex items-center gap-1'}
                  title="扫码或现场核验后提交盘点打卡记录"
                >
                  <CheckCircle2 size={12} />
                  <span>盘点打卡</span>
                </button>
              )}
              {dev && (
                <button
                  type="button"
                  onClick={() => setQrOpen(true)}
                  className="sw-btn-ghost py-1 px-2 inline-flex items-center gap-1"
                  title="生成设备二维码/NFC资产标签"
                >
                  <QrCode size={12} />
                  <span>资产贴纸</span>
                </button>
              )}
              {dev && (
                <button
                  onClick={() => {
                    onLocateRoom(dev.room_id, dev.rack_id)
                    onClose()
                  }}
                  className="sw-btn-ghost py-1 px-2 inline-flex items-center gap-1"
                  title="在平面图中定位此设备"
                >
                  <MapPin size={12} />
                  <span>定位机柜</span>
                </button>
              )}
              <button onClick={onClose} className="sw-btn-ghost p-1.5" aria-label="关闭卡片">
                <X size={15} />
              </button>
            </div>
          </div>

          {dev && checkInOpen && canEdit && (
            <div className="dcim-subcard p-3 space-y-2.5 border border-emerald-500/40">
              <div className="flex flex-wrap items-center justify-between gap-2 text-[11px]">
                <div className="flex items-center gap-2 font-semibold text-emerald-400">
                  <CheckCircle2 size={13} />
                  <span>{scanMode ? '二维码扫码定位 · 现场资产盘点打卡' : '现场资产盘点打卡'}</span>
                </div>
                {checkInMsg && <span className="font-mono text-emerald-400">{checkInMsg}</span>}
              </div>
              <div className="grid grid-cols-2 sm:grid-cols-4 gap-1.5 text-[11px]">
                {(
                  [
                    ['ok', '✓ 正常在位'],
                    ['warning', '⚠ 状态异常'],
                    ['mismatch', '⇄ U位/铭牌不符'],
                    ['missing', '✕ 缺失失联'],
                  ] as const
                ).map(([val, lbl]) => (
                  <button
                    key={val}
                    type="button"
                    onClick={() => setCheckInCond(val)}
                    className="py-1.5 px-2 border text-center cursor-pointer font-medium"
                    style={{
                      borderColor: checkInCond === val ? 'var(--accent)' : 'var(--border)',
                      background: checkInCond === val ? 'var(--accent-soft)' : 'var(--bg)',
                      color: checkInCond === val ? 'var(--accent)' : 'var(--text-2)',
                    }}
                  >
                    {lbl}
                  </button>
                ))}
              </div>
              <div className="flex flex-col sm:flex-row gap-2">
                <input
                  value={checkInNote}
                  onChange={(e) => setCheckInNote(e.target.value)}
                  placeholder="可选备注：如指示灯绿常亮、理线已核验、标签略有翘边..."
                  className="sw-input text-xs flex-1"
                />
                <button
                  type="button"
                  disabled={checkInMut.isPending}
                  onClick={() => checkInMut.mutate()}
                  className="sw-btn text-xs px-3.5 shrink-0"
                >
                  {checkInMut.isPending ? '提交中...' : '提交现场打卡'}
                </button>
              </div>
            </div>
          )}

          {dev && (
            <div className="flex flex-wrap items-center justify-between gap-2 text-[11px]">
              <div className="flex items-center gap-1.5 font-mono">
                {dev.mgmt_ip && (
                  <button
                    onClick={() => copyText('ip', dev.mgmt_ip)}
                    className="px-2 py-1 dcim-subcard inline-flex items-center gap-1.5 cursor-pointer hover:border-[#4a4c52]"
                  >
                    <span>IP: {dev.mgmt_ip}</span>
                    {copiedKey === 'ip' ? <Check size={11} className="text-emerald-400" /> : <Copy size={11} />}
                  </button>
                )}
                {dev.asset_tag && (
                  <button
                    onClick={() => copyText('asset', dev.asset_tag)}
                    className="px-2 py-1 dcim-subcard inline-flex items-center gap-1 cursor-pointer hover:border-[#4a4c52]"
                  >
                    <span>资产: {dev.asset_tag}</span>
                  </button>
                )}
              </div>

              {onSelectDevice && siblingDevices.length > 1 && (
                <div className="flex items-center gap-1 font-mono w-full sm:w-auto min-w-0">
                  <button
                    disabled={siblingIdx <= 0}
                    onClick={() => siblingIdx > 0 && onSelectDevice(siblingDevices[siblingIdx - 1].id)}
                    className="sw-btn-ghost p-1 disabled:opacity-35 shrink-0"
                    title="机柜上一台设备"
                  >
                    <ChevronLeft size={13} />
                  </button>
                  <select
                    value={dev.id}
                    onChange={(e) => onSelectDevice(e.target.value)}
                    className="dcim-subcard px-2 py-1 text-[11px] flex-1 min-w-0 sm:max-w-[200px]"
                    style={{ color: 'var(--text)' }}
                  >
                    {siblingDevices.map((sd) => (
                      <option key={sd.id} value={sd.id}>
                        {sd.u_position ? `${sd.u_position}U · ` : ''}
                        {sd.name}
                      </option>
                    ))}
                  </select>
                  <button
                    disabled={siblingIdx < 0 || siblingIdx >= siblingDevices.length - 1}
                    onClick={() => siblingIdx < siblingDevices.length - 1 && onSelectDevice(siblingDevices[siblingIdx + 1].id)}
                    className="sw-btn-ghost p-1 disabled:opacity-35"
                    title="机柜下一台设备"
                  >
                    <ChevronRight size={13} />
                  </button>
                </div>
              )}
            </div>
          )}
        </div>

        {dev &&
          (interfaces.length === 0 || ['camera', 'access_control', 'ap', 'ups_battery', 'patch_panel', 'cable_manager', 'blank_panel', 'shelf', 'kvm'].includes(dev.category ?? '')) && (
            <div className="px-5 py-2 border-b flex items-center justify-between gap-3 shrink-0 overflow-hidden" style={{ background: '#090b0f', borderColor: 'var(--border)' }}>
              <div className="flex-1 min-w-0 h-14 sm:h-16 flex items-center justify-center overflow-hidden">
                <DynamicFaceplateSVG
                  category={dev.category}
                  vendor={dev.vendor}
                  model={dev.model}
                  uSize={uSpan}
                  formFactor={dev.form_factor || dev.profile?.form_factor}
                  portLayout={dev.profile?.port_layout || dev.port_layout}
                  frontImageUrl={dev.front_image_url}
                  powerInputs={dev.power_inputs ?? dev.profile?.power_inputs}
                  compact
                  className="w-full h-full"
                />
              </div>
              <span className="text-[10px] font-mono shrink-0" style={{ color: 'var(--text-3)' }}>
                {uSpan > 0 ? `${uSpan}U 物理面板` : formFactorMeta(dev.form_factor || dev.profile?.form_factor, uSpan).label}
              </span>
            </div>
          )}

        <div className="px-3.5 sm:px-5 pt-2 border-b sw-scroll-tabs shrink-0 text-xs" style={{ borderColor: 'var(--border)' }}>
          {(
            [
              ['ports', `端口与对端 (${interfaces.length})`],
              ['overview', '设备概览与编辑'],
              ['timeline', '变更轨迹'],
              ['events', `告警事件 (${openEventsCnt > 0 ? `${openEventsCnt}未闭环` : events.length})`],
              ['config', '配置与采集'],
            ] as const
          ).map(([k, label]) => (
            <button
              key={k}
              onClick={() => setTab(k)}
              className={`px-3 py-2 border-b-2 font-medium cursor-pointer transition whitespace-nowrap ${
                tab === k ? 'border-[#faf8f9] text-[#faf8f9]' : 'border-transparent text-slate-400 hover:text-slate-200'
              }`}
            >
              {label}
            </button>
          ))}
        </div>

        <div className="flex-1 overflow-y-auto p-3.5 sm:p-5 space-y-4 sm:space-y-5 min-w-0">
          {tab === 'overview' && dev && (
            <DeviceOverviewTab
              dev={dev}
              canEdit={canEdit}
              roomRacks={roomRacksData?.items ?? []}
              editName={editName}
              editAsset={editAsset}
              editSerial={editSerial}
              editIP={editIP}
              editRackId={editRackId}
              editUPos={editUPos}
              editFace={editFace}
              editStatus={editStatus}
              editAttrs={editAttrs}
              confirmDelete={confirmDelete}
              saveMsg={saveMsg}
              isSaving={patchMut.isPending}
              onChangeName={setEditName}
              onChangeAsset={setEditAsset}
              onChangeSerial={setEditSerial}
              onChangeIP={setEditIP}
              onChangeRackId={setEditRackId}
              onChangeUPos={setEditUPos}
              onChangeFace={setEditFace}
              onChangeStatus={setEditStatus}
              onChangeAttrs={setEditAttrs}
              onChangeConfirmDelete={setConfirmDelete}
              onSave={() => patchMut.mutate()}
              onDelete={() => deleteDevMut.mutate()}
            />
          )}

          {tab === 'ports' && (
            <DevicePortsTab
              dev={dev}
              interfaces={interfaces}
              stackMembers={stackMembers}
              stackGroup={stackGroup}
              stackProtocol={stackProtocol}
              stackUnifiedView={stackUnifiedView}
              activeIf={activeIf}
              peerDev={peerDev}
              peerInterfaces={peerInterfaces}
              peerStackMembers={peerStackMembers}
              ifTel={ifTel}
              telMinutes={telMinutes}
              telStepSec={telStepSec}
              isDark={isDark}
              canEdit={canEdit}
              telemetryEnabled={telemetryEnabled}
              isPatchingIf={patchIfMut.isPending}
              onToggleStackUnified={() => setStackUnifiedView((v) => !v)}
              onSelectDevice={onSelectDevice}
              onSelectPort={onSelectPort}
              onChangeTelMinutes={setTelMinutes}
              onChangeTelStepSec={setTelStepSec}
              onPatchInterface={async (p) => {
                await patchIfMut.mutateAsync(p)
              }}
              onSyncMissingPorts={
                canEdit && dev
                  ? async () => {
                      const res = await api.syncDevicePorts(dev.id)
                      await qc.invalidateQueries({ queryKey: ['device-view', deviceId] })
                      return res
                    }
                  : undefined
              }
            />
          )}

          {tab === 'timeline' && (
            <DeviceTimelineTab
              items={timelineData?.items ?? []}
              isLoading={timelineLoading}
              onRefresh={() => void refetchTimeline()}
            />
          )}

          {tab === 'events' && (
            <DeviceEventsTab
              events={events}
              canEdit={canEdit}
              onAck={(id) => ackEvMut.mutate(id)}
              onResolve={(id) => resolveEvMut.mutate(id)}
            />
          )}

          {activeIf && canEdit && <EntityAttrsEditor key={activeIf.id} attrs={activeIf.attrs ?? {}} onSave={async (attrs) => { await api.updateInterface(activeIf.id, { attrs }); await qc.invalidateQueries({ queryKey: ['device-view', deviceId] }) }}/> }

          {tab === 'config' && (
            <DeviceConfigTab
              canEdit={canEdit}
              hasMgmtIp={Boolean(dev?.mgmt_ip)}
              cfgSubTab={cfgSubTab}
              collectBusy={collectBusy}
              collectMsg={collectMsg}
              copiedKey={copiedKey}
              latestCfg={latestCfg}
              prevCfg={prevCfg}
              diffLines={diffLines}
              telegrafToml={telegrafData?.telegraf_toml}
              onChangeSubTab={setCfgSubTab}
              onCollectConfig={async () => {
                setCollectBusy(true)
                setCollectMsg('')
                try {
                  const res = await api.collectDeviceConfig(deviceId)
                  setCollectMsg(res.changed ? '已采集并保存新版本快照' : '配置无变更（仅核对校验和）')
                  void qc.invalidateQueries({ queryKey: ['device-view', deviceId] })
                } catch (err) {
                  setCollectMsg(err instanceof Error ? err.message : 'SSH 只读采集失败')
                } finally {
                  setCollectBusy(false)
                }
              }}
              onCopyText={copyText}
            />
          )}
        </div>
      </div>

      {dev && (
        <QrLabelModal
          open={qrOpen}
          onClose={() => setQrOpen(false)}
          code={dev.asset_tag || dev.name}
          title={dev.name}
          subtitle={`${dev.vendor} · ${dev.model}`}
          deepLinkPath={`/rooms/${encodeURIComponent(dev.room_id)}?rack=${encodeURIComponent(dev.rack_id || '')}&device=${encodeURIComponent(dev.id)}&scan=1`}
          metaLines={[
            currentRack ? `${currentRack.code} · ${uLabel}` : uLabel,
            dev.mgmt_ip ? `IP: ${dev.mgmt_ip}` : '无管理 IP',
          ]}
        />
      )}
    </div>
  )
}
