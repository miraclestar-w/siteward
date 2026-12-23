import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowRight, Check, ChevronLeft, ChevronRight, Copy, Layers, MapPin, Network, Pencil, Plus, X } from 'lucide-react'
import { api, formatBps } from '../../api/client'
import type { InterfaceItem, JSONMap } from '../../api/types'
import { DeviceCategoryIcon, categoryMeta } from '../rack/DeviceCategoryIcon'
import { InteractiveSwitchFaceplate, isStackInterface } from './InteractiveSwitchFaceplate'
import { EChartsAreaChart } from '../telemetry/EChartsAreaChart'
import { StatusBadge } from '../ui/StatusBadge'

interface Props {
  deviceId: string
  selectedPortId: string
  initialTab?: 'ports' | 'overview'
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
  isDark,
  canEdit,
  telemetryEnabled = false,
  onSelectDevice,
  onSelectPort,
  onClose,
  onLocateRoom,
}: Props) {
  const qc = useQueryClient()
  const [tab, setTab] = useState<'overview' | 'ports' | 'events' | 'config'>('overview')
  const [portViewMode, setPortViewMode] = useState<'grid' | 'table'>('grid')
  const [portFilter, setPortFilter] = useState<'all' | 'up' | 'down' | 'uplink'>('all')
  const [portColorMode, setPortColorMode] = useState<'status' | 'util'>('status')
  const [cfgSubTab, setCfgSubTab] = useState<'diff' | 'telegraf'>('diff')
  const [copiedKey, setCopiedKey] = useState('')
  const [stackCfgOpen, setStackCfgOpen] = useState(false)
  const [customAttrsOpen, setCustomAttrsOpen] = useState(false)
  const [collectBusy, setCollectBusy] = useState(false)
  const [collectMsg, setCollectMsg] = useState('')
  const [telMinutes, setTelMinutes] = useState<15 | 45 | 180>(45)
  const [telStepSec, setTelStepSec] = useState<5 | 15 | 60>(60)

  // Single BFF request for device + live interfaces + configs + recent events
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

  // Fetch room racks for sibling quick-switch & rack reassignment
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

  const [stackUnifiedView, setStackUnifiedView] = useState(false)

  // Local stack group info (from backend attrs.stack_group -> stack_members)
  const stackMembers = data?.stack_members ?? []
  const devAttrs = (dev?.attrs || {}) as Record<string, unknown>
  const stackGroup = typeof devAttrs.stack_group === 'string' ? devAttrs.stack_group : ''
  const stackMemberId = devAttrs.stack_member_id !== undefined && devAttrs.stack_member_id !== null ? Number(devAttrs.stack_member_id) : undefined
  const stackRole = typeof devAttrs.stack_role === 'string' ? devAttrs.stack_role : ''
  const stackProtocol = typeof devAttrs.stack_protocol === 'string' ? devAttrs.stack_protocol : '堆叠系统'

  const allLocalIfaces = stackUnifiedView && stackMembers.length > 1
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

  // Fetch connected peer switch full profile + SVG faceplate + ports + peer stack members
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
  const [newAttrKey, setNewAttrKey] = useState('')
  const [newAttrVal, setNewAttrVal] = useState('')
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [saveMsg, setSaveMsg] = useState('')

  // Interface inline editor state
  const [editingIf, setEditingIf] = useState(false)
  const [ifDesc, setIfDesc] = useState('')
  const [ifPeer, setIfPeer] = useState('')
  const [ifAdmin, setIfAdmin] = useState<'up' | 'down'>('up')

  useEffect(() => {
    if (dev) {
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
      } = { version: dev.version }
      if (editName !== dev.name) body.name = editName
      if (editAsset !== dev.asset_tag) body.asset_tag = editAsset
      if (editSerial !== (dev.serial_number || '')) body.serial_number = editSerial
      if (editIP !== dev.mgmt_ip) body.mgmt_ip = editIP
      if (editRackId !== (dev.rack_id || '')) body.rack_id = editRackId
      if (editUPos !== (dev.u_position ?? 1)) body.u_position = editUPos
      if (editFace !== dev.mount_face) body.mount_face = editFace
      if (editStatus !== dev.status) body.status = editStatus
      body.attrs = editAttrs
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
    mutationFn: () =>
      api.updateInterface(activeIf!.id, {
        description: ifDesc,
        peer_label: ifPeer,
        admin_status: ifAdmin,
      }),
    onSuccess: () => {
      setEditingIf(false)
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

  if (!deviceId) return null

  const copyText = (key: string, text: string) => {
    void navigator.clipboard.writeText(text)
    setCopiedKey(key)
    setTimeout(() => setCopiedKey(''), 1200)
  }

  const filterIface = (i: InterfaceItem) => {
    if (portFilter === 'up') return i.oper_status === 'up'
    if (portFilter === 'down') return i.oper_status === 'down'
    if (portFilter === 'uplink') return i.port_category !== 'ethernet' && i.port_category !== 'mgmt'
    return true
  }

  const filteredIfaces = allLocalIfaces.filter(filterIface)

  const latestCfg = configs[0]
  const prevCfg = configs[1]
  const diffLines = (() => {
    if (!latestCfg) return []
    const prevSet = new Set((prevCfg?.content ?? '').split('\n'))
    const curLines = latestCfg.content.split('\n')
    const curSet = new Set(curLines)
    const out: { sign: '+' | '-' | ' '; text: string }[] = []
    if (prevCfg) {
      for (const l of prevCfg.content.split('\n')) {
        if (!curSet.has(l) && l.trim() !== '') out.push({ sign: '-', text: l })
      }
    }
    for (const l of curLines) {
      out.push({ sign: prevCfg && !prevSet.has(l) ? '+' : ' ', text: l })
    }
    return out
  })()

  const catInfo = categoryMeta(dev?.category)
  const uSpan = Math.max(1, Math.round(dev?.u_size || 1))
  const uLabel = dev?.u_position ? (uSpan > 1 ? `${dev.u_position + uSpan - 1}-${dev.u_position}U` : `${dev.u_position}U`) : '未固定槽位'
  const openEventsCnt = events.filter((e) => !e.resolved_at).length

  const ifAttrs = (activeIf?.attrs || {}) as Record<string, unknown>
  const vlanMode = String((activeIf?.vlan_info as Record<string, unknown>)?.mode || '-')
  const vlanPvid = (activeIf?.vlan_info as Record<string, unknown>)?.pvid
  const vlanAllowed = String((activeIf?.vlan_info as Record<string, unknown>)?.allowed || '-')
  const rxOptDbm = activeIf?.optical_rx_dbm ?? (typeof ifAttrs.optical_rx_dbm === 'number' && ifAttrs.optical_rx_dbm !== 0 ? ifAttrs.optical_rx_dbm : undefined)
  const txOptDbm = typeof ifAttrs.optical_tx_dbm === 'number' && ifAttrs.optical_tx_dbm !== 0 ? ifAttrs.optical_tx_dbm : undefined
  const refInMbps = typeof ifAttrs.ref_in_mbps === 'number' ? ifAttrs.ref_in_mbps : undefined
  const refOutMbps = typeof ifAttrs.ref_out_mbps === 'number' ? ifAttrs.ref_out_mbps : undefined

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
        style={{
          background: 'var(--rail)',
          borderColor: 'var(--border-strong)',
        }}
      >
        {/* Top Identity Header + Same-Rack Prev/Next Switcher */}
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
                    <span className="text-sky-400">
                      {currentRack ? `${currentRack.code} · ${uLabel}` : uLabel}
                    </span>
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

          {/* Same-Rack Fast Device Switcher & Copyable Key Strip */}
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
                        {sd.u_position ? `${sd.u_position}U · ` : ''}{sd.name}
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

        {/* Static Faceplate Showcase for Non-Switch Devices (Servers / UPS / Sensors / Security / AP / Battery) */}
        {dev?.front_image_url && (interfaces.length === 0 || ['camera', 'access_control', 'ap', 'ups_battery'].includes(dev.category ?? '')) && (
          <div className="px-5 py-2 border-b flex items-center justify-between gap-3 shrink-0" style={{ background: '#090b0f', borderColor: 'var(--border)' }}>
            <img src={dev.front_image_url} alt={dev.model} className="h-10 flex-1 min-w-0 object-contain" />
            <span className="text-[10px] font-mono shrink-0" style={{ color: 'var(--text-3)' }}>
              {uSpan > 0 ? `${uSpan}U 物理面板` : '独立安装组件'}
            </span>
          </div>
        )}

        {/* 4 Clean Primary Tabs */}
        <div className="px-3.5 sm:px-5 pt-2 border-b sw-scroll-tabs shrink-0 text-xs" style={{ borderColor: 'var(--border)' }}>
          {(
            [
              ['ports', `端口与对端 (${interfaces.length})`],
              ['overview', '设备概览与编辑'],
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

        {/* Scrollable Modal Body */}
        <div className="flex-1 overflow-y-auto p-3.5 sm:p-5 space-y-4 sm:space-y-5 min-w-0">
          {tab === 'overview' && dev && (() => {
            const domainCards: Record<string, { label: string; value: string; cls: string }[]> = {
              access_control: [
                { label: '门禁管控区', value: String(devAttrs.door_zone || devAttrs.role || '-'), cls: 'text-slate-100' },
                { label: '实时门锁状态', value: String(devAttrs.lock_state || 'closed'), cls: String(devAttrs.lock_state) === 'alarm' ? 'text-amber-400' : 'text-emerald-400' },
                { label: '合规留存周期', value: `${String(devAttrs.log_retention_days ?? 180)} 天`, cls: 'text-sky-400' },
              ],
              camera: [
                { label: '监控视角区域', value: String(devAttrs.watch_zone || devAttrs.role || '-'), cls: 'text-slate-100' },
                { label: '实时录像状态', value: String(devAttrs.record_status || 'recording'), cls: 'text-emerald-400' },
                { label: '编码码流分辨率', value: String(devAttrs.stream_res || '2560×1440 @25fps'), cls: 'text-sky-400' },
              ],
              nvr: [
                { label: '磁盘阵列架构', value: String(devAttrs.raid_level || 'RAID5'), cls: 'text-slate-100' },
                { label: '已接入通道', value: `${String(devAttrs.active_channels ?? 16)} 路在线`, cls: 'text-emerald-400' },
                { label: '合规留存周期', value: `${String(devAttrs.retention_days ?? 90)} 天`, cls: 'text-sky-400' },
              ],
              ups: [
                { label: 'UPS 主机容量', value: `${String(devAttrs.capacity_kva ?? 10)} kVA`, cls: 'text-slate-100' },
                { label: '输入供电回路', value: String(devAttrs.input_phase || '双路市电输入'), cls: 'text-emerald-400' },
                { label: '配对电池扩展柜', value: String(devAttrs.paired_battery_name || '内置电池组'), cls: 'text-sky-400' },
              ],
              ups_battery: [
                { label: '配对 UPS 主机', value: String(devAttrs.paired_ups_name || '-'), cls: 'text-slate-100' },
                { label: '健康度 SOH', value: `${String(devAttrs.battery_soh_pct ?? 98)} %`, cls: 'text-emerald-400' },
                { label: '直流母线 / 续航', value: `${String(devAttrs.battery_voltage_v ?? 192)}V DC · ${String(devAttrs.autonomy_min ?? 45)}m`, cls: 'text-sky-400' },
              ],
              ap: [
                { label: '广播 SSID', value: String(devAttrs.ssid || 'SiteWard-Corp-5G'), cls: 'text-slate-100' },
                { label: '射频 / 在线终端', value: `${String(devAttrs.channel || 'CH 149')} · ${String(devAttrs.connected_clients ?? 18)} 台`, cls: 'text-emerald-400' },
                { label: '归属控制器 AC', value: String(devAttrs.ac_controller || '本地自治'), cls: 'text-sky-400' },
              ],
              ac: [
                { label: '纳管 AP 规模', value: `${String(devAttrs.online_aps ?? 12)} / ${String(devAttrs.managed_aps ?? 12)} 在线`, cls: 'text-emerald-400' },
                { label: '热备模式', value: String(devAttrs.ha_mode || '主备 VRRP'), cls: 'text-slate-100' },
                { label: '协议', value: 'CAPWAP + SNMP', cls: 'text-sky-400' },
              ],
              odf: [
                { label: '主干光缆编号', value: String(devAttrs.trunk_cable || '-'), cls: 'text-slate-100' },
                { label: '已熔接芯数', value: `${String(devAttrs.used_cores ?? 24)} / 48 芯`, cls: 'text-emerald-400' },
                { label: '对端引接去向', value: String(devAttrs.destination || '弱电井主干'), cls: 'text-sky-400' },
              ],
              firewall: [
                { label: '双机热备组', value: String(devAttrs.ha_group || '主备集群'), cls: 'text-slate-100' },
                { label: '安全策略状态', value: 'IPS/VPN 运行中', cls: 'text-emerald-400' },
                { label: '安全责任人', value: String(devAttrs.owner || '安全运维组'), cls: 'text-sky-400' },
              ],
            }
            const cards: { label: string; value: string; cls: string }[] | undefined = dev.category ? domainCards[dev.category] : undefined
            return (
            <div className="space-y-4 text-xs">
              {cards && (
                <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 font-mono">
                  {cards.map((c) => (
                    <div key={c.label} className="dcim-card p-3">
                      <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>{c.label}</div>
                      <div className={`font-semibold mt-1 truncate ${c.cls}`}>{c.value}</div>
                    </div>
                  ))}
                </div>
              )}

              <div className="dcim-card p-4 space-y-3">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex items-center gap-2">
                    <span className="font-semibold">核心台账与机柜槽位</span>
                    <span className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
                      v{dev.version}
                    </span>
                  </div>
                  {canEdit && (
                    <div className="flex items-center gap-2">
                      {saveMsg && (
                        <span className="text-[11px]" style={{ color: saveMsg.includes('失败') ? '#f43f5e' : '#10b981' }}>
                          {saveMsg}
                        </span>
                      )}
                      <button
                        type="button"
                        disabled={patchMut.isPending}
                        onClick={() => patchMut.mutate()}
                        className="sw-btn py-1 px-2.5"
                      >
                        {patchMut.isPending ? '保存中...' : '保存修改'}
                      </button>
                    </div>
                  )}
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
                  <label className="space-y-1">
                    <span style={{ color: 'var(--text-3)' }}>设备名称</span>
                    <input
                      value={editName}
                      disabled={!canEdit}
                      onChange={(e) => setEditName(e.target.value)}
                      className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
                      style={{ color: 'var(--text)' }}
                    />
                  </label>
                  <label className="space-y-1">
                    <span style={{ color: 'var(--text-3)' }}>运行状态</span>
                    <select
                      value={editStatus}
                      disabled={!canEdit}
                      onChange={(e) => setEditStatus(e.target.value as typeof editStatus)}
                      className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
                      style={{ color: 'var(--text)' }}
                    >
                      <option value="online">online（正常）</option>
                      <option value="warning">warning（告警）</option>
                      <option value="critical">critical（严重故障）</option>
                      <option value="maintenance">maintenance（维护中）</option>
                      <option value="offline">offline（离线）</option>
                    </select>
                  </label>
                  <label className="space-y-1">
                    <span style={{ color: 'var(--text-3)' }}>管理 IP</span>
                    <input
                      value={editIP}
                      disabled={!canEdit}
                      onChange={(e) => setEditIP(e.target.value)}
                      className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
                      style={{ color: 'var(--text)' }}
                    />
                  </label>
                  <label className="space-y-1">
                    <span style={{ color: 'var(--text-3)' }}>资产编号</span>
                    <input
                      value={editAsset}
                      disabled={!canEdit}
                      onChange={(e) => setEditAsset(e.target.value)}
                      className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
                      style={{ color: 'var(--text)' }}
                    />
                  </label>
                  <label className="space-y-1">
                    <span style={{ color: 'var(--text-3)' }}>设备序列号</span>
                    <input
                      value={editSerial}
                      disabled={!canEdit}
                      onChange={(e) => setEditSerial(e.target.value)}
                      className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
                      style={{ color: 'var(--text)' }}
                    />
                  </label>
                  <label className="space-y-1">
                    <span style={{ color: 'var(--text-3)' }}>所属机柜</span>
                    <select
                      value={editRackId}
                      disabled={!canEdit}
                      onChange={(e) => setEditRackId(e.target.value)}
                      className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
                      style={{ color: 'var(--text)' }}
                    >
                      <option value="">暂存未上架</option>
                      {(roomRacksData?.items ?? []).map((rk) => (
                        <option key={rk.id} value={rk.id}>
                          {rk.code} · {rk.name}
                        </option>
                      ))}
                    </select>
                  </label>
                  <label className="space-y-1">
                    <span style={{ color: 'var(--text-3)' }}>起始 U 位</span>
                    <input
                      type="number"
                      min={1}
                      max={48}
                      disabled={!canEdit || !editRackId}
                      value={editUPos}
                      onChange={(e) => setEditUPos(Number(e.target.value))}
                      className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
                      style={{ color: 'var(--text)' }}
                    />
                  </label>
                  <label className="space-y-1">
                    <span style={{ color: 'var(--text-3)' }}>安装面</span>
                    <select
                      value={editFace}
                      disabled={!canEdit}
                      onChange={(e) => setEditFace(e.target.value as typeof editFace)}
                      className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
                      style={{ color: 'var(--text)' }}
                    >
                      <option value="front">前面板 (front)</option>
                      <option value="rear">后面板 (rear)</option>
                      <option value="side">侧装 PDU (side)</option>
                      <option value="room">机房独立安装 (room)</option>
                    </select>
                  </label>
                  <label className="space-y-1">
                    <span className="flex items-center justify-between gap-1" style={{ color: 'var(--text-3)' }}>
                      <span>维保到期日</span>
                      {typeof editAttrs.warranty_expire === 'string' && editAttrs.warranty_expire && (
                        <span
                          className={`font-mono text-[10px] ${
                            new Date(editAttrs.warranty_expire).getTime() < Date.now()
                              ? 'text-rose-400'
                              : new Date(editAttrs.warranty_expire).getTime() - Date.now() < 60 * 86400 * 1000
                                ? 'text-amber-400'
                                : 'text-emerald-400'
                          }`}
                        >
                          {new Date(editAttrs.warranty_expire).getTime() < Date.now() ? '已过保' : '在保'}
                        </span>
                      )}
                    </span>
                    <input
                      type="date"
                      disabled={!canEdit}
                      value={typeof editAttrs.warranty_expire === 'string' ? editAttrs.warranty_expire : ''}
                      onChange={(e) => setEditAttrs((prev) => ({ ...prev, warranty_expire: e.target.value }))}
                      className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
                      style={{ color: 'var(--text)' }}
                    />
                  </label>
                </div>
              </div>

              {(dev?.category === 'switch' || Boolean(editAttrs.stack_group)) && (
                <div className="dcim-card p-4 space-y-3">
                  <button
                    type="button"
                    onClick={() => setStackCfgOpen((v) => !v)}
                    className="w-full flex items-center justify-between text-left cursor-pointer"
                  >
                    <div className="font-semibold flex items-center gap-1.5">
                      <ChevronRight size={13} className={`transition-transform ${stackCfgOpen ? 'rotate-90' : ''}`} />
                      <Layers size={13} className="text-violet-400" />
                      <span>交换机堆叠配置</span>
                    </div>
                    <span className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
                      {editAttrs.stack_group ? `${String(editAttrs.stack_group)} · #${String(editAttrs.stack_member_id ?? '-')}` : '点击展开编辑'}
                    </span>
                  </button>
                  {stackCfgOpen && (
                  <div className="grid grid-cols-1 sm:grid-cols-4 gap-3 pt-1">
                    <label className="space-y-1">
                      <span style={{ color: 'var(--text-3)' }}>堆叠组标识</span>
                      <input
                        value={String(editAttrs.stack_group ?? '')}
                        disabled={!canEdit}
                        placeholder="如 BJ-A3F-CORE-CSS"
                        onChange={(e) => {
                          const next = { ...editAttrs }
                          if (e.target.value.trim()) next.stack_group = e.target.value.trim()
                          else delete next.stack_group
                          setEditAttrs(next)
                        }}
                        className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
                        style={{ color: 'var(--text)' }}
                      />
                    </label>
                    <label className="space-y-1">
                      <span style={{ color: 'var(--text-3)' }}>堆叠槽位号</span>
                      <input
                        type="number"
                        min={1}
                        max={16}
                        value={editAttrs.stack_member_id !== undefined ? String(editAttrs.stack_member_id) : ''}
                        disabled={!canEdit}
                        placeholder="1"
                        onChange={(e) => {
                          const next = { ...editAttrs }
                          if (e.target.value) next.stack_member_id = Number(e.target.value)
                          else delete next.stack_member_id
                          setEditAttrs(next)
                        }}
                        className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
                        style={{ color: 'var(--text)' }}
                      />
                    </label>
                    <label className="space-y-1">
                      <span style={{ color: 'var(--text-3)' }}>堆叠角色</span>
                      <select
                        value={String(editAttrs.stack_role ?? '')}
                        disabled={!canEdit}
                        onChange={(e) => {
                          const next = { ...editAttrs }
                          if (e.target.value) next.stack_role = e.target.value
                          else delete next.stack_role
                          setEditAttrs(next)
                        }}
                        className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
                        style={{ color: 'var(--text)' }}
                      >
                        <option value="">独立单机</option>
                        <option value="master">主控框 (Master)</option>
                        <option value="standby">备控框 (Standby)</option>
                        <option value="member">扩展成员 (Member)</option>
                      </select>
                    </label>
                    <label className="space-y-1">
                      <span style={{ color: 'var(--text-3)' }}>堆叠协议</span>
                      <input
                        value={String(editAttrs.stack_protocol ?? '')}
                        disabled={!canEdit}
                        placeholder="Huawei CSS / iStack / IRF"
                        onChange={(e) => {
                          const next = { ...editAttrs }
                          if (e.target.value.trim()) next.stack_protocol = e.target.value.trim()
                          else delete next.stack_protocol
                          setEditAttrs(next)
                        }}
                        className="w-full dcim-subcard px-2.5 py-2 font-mono disabled:opacity-65"
                        style={{ color: 'var(--text)' }}
                      />
                    </label>
                  </div>
                  )}
                </div>
              )}

              <div className="dcim-card p-4 space-y-3">
                <button
                  type="button"
                  onClick={() => setCustomAttrsOpen((v) => !v)}
                  className="w-full flex items-center justify-between text-left cursor-pointer"
                >
                  <div className="font-semibold flex items-center gap-1.5">
                    <ChevronRight size={13} className={`transition-transform ${customAttrsOpen ? 'rotate-90' : ''}`} />
                    <span>自定义扩展属性</span>
                  </div>
                  <span className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
                    {Object.keys(editAttrs).filter((k) => !['stack_group', 'stack_member_id', 'stack_role', 'stack_protocol'].includes(k)).length} 项
                  </span>
                </button>
                {customAttrsOpen && (
                <>
                <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 pt-1">
                  {Object.entries(editAttrs)
                    .filter(([k]) => !['stack_group', 'stack_member_id', 'stack_role', 'stack_protocol'].includes(k))
                    .map(([k, v]) => (
                    <label key={k} className="space-y-1">
                      <span style={{ color: 'var(--text-3)' }}>{k}</span>
                      <input
                        value={String(v ?? '')}
                        disabled={!canEdit}
                        onChange={(e) => setEditAttrs({ ...editAttrs, [k]: e.target.value })}
                        className="w-full dcim-subcard px-2.5 py-2 disabled:opacity-65"
                        style={{ color: 'var(--text)' }}
                      />
                    </label>
                  ))}
                </div>
                {canEdit && (
                  <div className="dcim-subcard p-2.5 flex flex-wrap sm:flex-nowrap gap-2 items-center">
                    <input
                      value={newAttrKey}
                      onChange={(e) => setNewAttrKey(e.target.value)}
                      placeholder="新增字段名（如 维保厂商）"
                      className="flex-1 dcim-card px-2 py-1.5"
                      style={{ color: 'var(--text)' }}
                    />
                    <input
                      value={newAttrVal}
                      onChange={(e) => setNewAttrVal(e.target.value)}
                      placeholder="字段值"
                      className="flex-1 dcim-card px-2 py-1.5"
                      style={{ color: 'var(--text)' }}
                    />
                    <button
                      type="button"
                      onClick={() => {
                        if (!newAttrKey.trim()) return
                        setEditAttrs({ ...editAttrs, [newAttrKey.trim()]: newAttrVal })
                        setNewAttrKey('')
                        setNewAttrVal('')
                      }}
                      className="sw-btn-ghost py-1.5 px-2.5 inline-flex items-center gap-1"
                    >
                      <Plus size={12} />
                      <span>添加</span>
                    </button>
                  </div>
                )}
                </>
                )}
              </div>

              {canEdit && (
                <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
                  {confirmDelete ? (
                    <div className="flex items-center gap-2">
                      <button onClick={() => deleteDevMut.mutate()} className="sw-btn border-rose-500 text-rose-400">
                        确认删除设备
                      </button>
                      <button onClick={() => setConfirmDelete(false)} className="sw-btn-ghost">
                        取消
                      </button>
                    </div>
                  ) : (
                    <button onClick={() => setConfirmDelete(true)} className="sw-btn-ghost text-rose-400">
                      下架删除设备
                    </button>
                  )}

                  <div className="flex items-center gap-3">
                    {saveMsg && (
                      <span className="text-[11px]" style={{ color: saveMsg.includes('失败') ? '#f43f5e' : '#10b981' }}>
                        {saveMsg}
                      </span>
                    )}
                    <button disabled={patchMut.isPending} onClick={() => patchMut.mutate()} className="sw-btn">
                      {patchMut.isPending ? '保存中...' : '保存修改'}
                    </button>
                  </div>
                </div>
              )}
            </div>
            )
          })()}

          {tab === 'ports' && (
            <>
              {interfaces.length > 0 ? (
                <>
                  {stackMembers.length > 1 && (
                    <div className="dcim-subcard p-3 flex flex-wrap items-center justify-between gap-2.5 border-violet-500/40 bg-violet-500/5">
                      <div className="flex flex-wrap items-center gap-2 text-xs">
                        <span className="inline-flex items-center gap-1.5 font-semibold text-violet-200">
                          <Layers size={13} className="text-violet-400" />
                          <span>{stackProtocol}</span>
                        </span>
                        <span className="text-[11px] font-mono text-slate-400">
                          组 {stackGroup} · {stackMembers.length} 台堆叠成员:
                        </span>
                        <div className="flex flex-wrap gap-1.5">
                          {stackMembers.map((m) => {
                            const ma = (m.attrs || {}) as Record<string, unknown>
                            const mSlot = ma.stack_member_id ?? '-'
                            const mRole = ma.stack_role === 'master' ? '主' : ma.stack_role === 'standby' ? '备' : '成员'
                            const isCur = m.id === dev?.id
                            return (
                              <button
                                key={m.id}
                                type="button"
                                onClick={() => !isCur && onSelectDevice?.(m.id)}
                                className={`px-2 py-1 text-[11px] font-mono border transition cursor-pointer ${
                                  isCur
                                    ? 'bg-violet-500/25 border-violet-400 text-violet-100 font-semibold'
                                    : 'bg-[#12151c] border-[#2d323e] text-slate-300 hover:border-violet-400/60'
                                }`}
                              >
                                #{String(mSlot)} {m.name} ({mRole})
                              </button>
                            )
                          })}
                        </div>
                      </div>
                      <button
                        type="button"
                        onClick={() => setStackUnifiedView((v) => !v)}
                        className={`px-2.5 py-1 text-[11px] font-mono border cursor-pointer transition ${
                          stackUnifiedView
                            ? 'bg-violet-500/25 border-violet-400 text-violet-100'
                            : 'bg-[#12151c] border-[#2d323e] text-slate-300 hover:border-violet-400/60'
                        }`}
                      >
                        {stackUnifiedView ? '✓ 联合全堆叠端口视图' : '展开全堆叠联合视图'}
                      </button>
                    </div>
                  )}

                  <div className="dcim-card p-4 space-y-3">
                    <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                      <div className="flex flex-wrap items-center gap-1">
                        {(
                          [
                            ['all', '全部'],
                            ['up', '在线 up'],
                            ['down', '异常/down'],
                            ['uplink', '高速/堆叠口'],
                          ] as const
                        ).map(([k, lbl]) => (
                          <button
                            key={k}
                            onClick={() => setPortFilter(k)}
                            className={`sw-tab py-1 px-2 text-[11px] ${portFilter === k ? 'sw-tab-active' : ''}`}
                          >
                            {lbl}
                          </button>
                        ))}
                      </div>
                      <div className="flex items-center gap-1">
                        {portViewMode === 'grid' && (
                          <>
                            <button
                              onClick={() => setPortColorMode('status')}
                              className={`sw-tab py-1 px-2 text-[11px] ${portColorMode === 'status' ? 'sw-tab-active' : ''}`}
                            >
                              状态
                            </button>
                            <button
                              onClick={() => setPortColorMode('util')}
                              className={`sw-tab py-1 px-2 text-[11px] ${portColorMode === 'util' ? 'sw-tab-active' : ''}`}
                            >
                              利用率
                            </button>
                          </>
                        )}
                        <button
                          onClick={() => setPortViewMode(portViewMode === 'grid' ? 'table' : 'grid')}
                          className="sw-btn-ghost py-1 px-2 text-[11px]"
                        >
                          {portViewMode === 'grid' ? '切明细列表' : '切面板视图'}
                        </button>
                      </div>
                    </div>

                    {portViewMode === 'grid' ? (
                      stackUnifiedView && stackMembers.length > 1 ? (
                        <div className="space-y-2.5">
                          {stackMembers.map((member) => {
                            const ma = (member.attrs || {}) as Record<string, unknown>
                            const mSlot = ma.stack_member_id ?? '-'
                            const mRole = ma.stack_role === 'master' ? '主控' : ma.stack_role === 'standby' ? '备控' : '成员'
                            const mIfaces = (member.interfaces ?? []).filter(filterIface)
                            return (
                              <div key={member.id} className="p-2.5 border space-y-1.5" style={{ background: '#080a0f', borderColor: member.id === dev?.id ? 'rgba(139,92,246,0.55)' : 'var(--border)' }}>
                                <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] font-mono">
                                  <div className="flex items-center gap-2">
                                    <span className="px-1.5 py-0.5 bg-violet-500/20 border border-violet-400/50 text-violet-200">
                                      Slot #{String(mSlot)} · {mRole}
                                    </span>
                                    <span className="font-semibold text-slate-100">{member.name}</span>
                                    <span style={{ color: 'var(--text-3)' }}>{member.mgmt_ip}</span>
                                  </div>
                                  <span style={{ color: 'var(--text-3)' }}>{mIfaces.length} 端口 · 点击图片接口切换</span>
                                </div>
                                <InteractiveSwitchFaceplate
                                  device={member}
                                  interfaces={mIfaces}
                                  selectedPortId={activeIf?.id}
                                  colorMode={portColorMode}
                                  onSelectPort={(ifc) => onSelectPort(ifc.id)}
                                />
                              </div>
                            )
                          })}
                        </div>
                      ) : (
                        <div className="p-2.5 border space-y-1.5" style={{ background: '#080a0f', borderColor: 'var(--border)' }}>
                          {dev && (
                            <InteractiveSwitchFaceplate
                              device={dev}
                              interfaces={filteredIfaces}
                              selectedPortId={activeIf?.id}
                              colorMode={portColorMode}
                              onSelectPort={(ifc) => onSelectPort(ifc.id)}
                            />
                          )}
                          <div className="flex items-center justify-between text-[10px] font-mono px-1" style={{ color: 'var(--text-3)' }}>
                            <span>直接点击面板 SVG 中的电口 / 光口 / 堆叠插槽查看明细与对端</span>
                            <div className="flex items-center gap-3">
                              <span className="inline-flex items-center gap-1"><span className="w-2 h-2 bg-emerald-500 inline-block" /> up</span>
                              <span className="inline-flex items-center gap-1"><span className="w-2 h-2 bg-violet-400 inline-block" /> 堆叠</span>
                              <span className="inline-flex items-center gap-1"><span className="w-2 h-2 bg-rose-500 inline-block" /> down</span>
                              <span className="inline-flex items-center gap-1"><span className="w-2 h-2 bg-sky-400 inline-block" /> 当前选中</span>
                            </div>
                          </div>
                        </div>
                      )
                    ) : (
                      <div className="max-h-56 overflow-y-auto border" style={{ borderColor: 'var(--border)' }}>
                        <table className="w-full text-[11px] text-left font-mono">
                          <thead>
                            <tr style={{ color: 'var(--text-3)' }}>
                              <th className="p-2">端口</th>
                              <th className="p-2">状态</th>
                              <th className="p-2">速率</th>
                              <th className="p-2">VLAN</th>
                              <th className="p-2">对端设备与端口</th>
                            </tr>
                          </thead>
                          <tbody>
                            {filteredIfaces.map((ifc) => (
                              <tr
                                key={ifc.id}
                                onClick={() => onSelectPort(ifc.id)}
                                className={`cursor-pointer ${activeIf?.id === ifc.id ? 'bg-white/10' : ''}`}
                              >
                                <td className="p-2 font-semibold">{ifc.name}</td>
                                <td className={`p-2 ${ifc.oper_status === 'up' ? 'text-emerald-400' : 'text-rose-400'}`}>
                                  {ifc.oper_status}
                                </td>
                                <td className="p-2">{ifc.speed_mbps ? `${ifc.speed_mbps}M` : '-'}</td>
                                <td className="p-2">{String((ifc.vlan_info as Record<string, unknown>)?.pvid || '-')}</td>
                                <td className="p-2 font-sans">
                                  {ifc.peer_device_name ? `${ifc.peer_device_name} · ${ifc.peer_port_name}` : ifc.peer_label || '-'}
                                </td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      </div>
                    )}
                  </div>

                  {/* Selected Port 2-Column Detailed Telemetry & Peer Switch Card */}
                  {activeIf && (
                    <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
                      {/* Left 7 Cols: Port L1/L2 Specs & Traffic */}
                      <div className="lg:col-span-7 dcim-card p-4 space-y-3">
                        <div className="flex items-start justify-between gap-2">
                          <div>
                            <div className="flex items-center gap-2">
                              <span className="text-xs font-mono font-semibold">{activeIf.name}</span>
                              <span className={`px-1.5 py-0.5 text-[10px] font-mono border ${activeIf.oper_status === 'up' ? 'border-emerald-500/40 text-emerald-400' : 'border-rose-500/40 text-rose-400'}`}>
                                {activeIf.oper_status.toUpperCase()}
                              </span>
                              {canEdit && (
                                <button
                                  onClick={() => {
                                    setIfDesc(activeIf.description || '')
                                    setIfPeer(activeIf.peer_label || '')
                                    setIfAdmin((activeIf.admin_status as 'up' | 'down') || 'up')
                                    setEditingIf((v) => !v)
                                  }}
                                  className="sw-btn-ghost py-0.5 px-2 text-[11px]"
                                >
                                  {editingIf ? '收起编辑' : '编辑端口'}
                                </button>
                              )}
                            </div>
                            <div className="text-[11px] font-mono mt-1" style={{ color: 'var(--text-3)' }}>
                              {activeIf.description || '通用业务端口'}
                            </div>
                          </div>
                          <div className="text-right font-mono tabular-nums text-xs">
                            <div className="text-sky-400 font-semibold">
                              {telemetryEnabled
                                ? `${formatBps(activeIf.in_bps)} / ${formatBps(activeIf.out_bps)}`
                                : refInMbps !== undefined
                                  ? `${refInMbps.toFixed(0)} / ${(refOutMbps ?? 0).toFixed(0)} Mbps`
                                  : `${activeIf.speed_mbps} Mbps`}
                            </div>
                            <div className="text-[10px]" style={{ color: 'var(--text-3)' }}>
                              {telemetryEnabled ? '实时 Rx / Tx' : '基线入 / 出参考速率'}
                            </div>
                          </div>
                        </div>

                        {/* Detailed L1/L2 Metrics Grid */}
                        <div className="grid grid-cols-2 sm:grid-cols-3 gap-2 text-[11px] font-mono">
                          <div className="dcim-subcard p-2">
                            <div style={{ color: 'var(--text-3)' }}>协商速率 / 双工</div>
                            <div className="font-semibold mt-0.5">
                              {activeIf.speed_mbps ? `${activeIf.speed_mbps}M` : '-'} · {String(ifAttrs.duplex || 'full')}
                            </div>
                          </div>
                          <div className="dcim-subcard p-2">
                            <div style={{ color: 'var(--text-3)' }}>VLAN 划分</div>
                            <div className="font-semibold mt-0.5 truncate" title={vlanAllowed}>
                              {vlanMode} (PVID {String(vlanPvid ?? '-')})
                            </div>
                          </div>
                          <div className="dcim-subcard p-2">
                            <div style={{ color: 'var(--text-3)' }}>MTU / CRC 误码</div>
                            <div className="font-semibold mt-0.5">
                              {String(ifAttrs.mtu || 9216)} / {String(ifAttrs.crc_errors ?? 0)}
                            </div>
                          </div>
                          <div className="dcim-subcard p-2">
                            <div style={{ color: 'var(--text-3)' }}>MAC 地址</div>
                            <div className="font-semibold mt-0.5">{activeIf.mac_address || '-'}</div>
                          </div>
                          <div className="dcim-subcard p-2">
                            <div style={{ color: 'var(--text-3)' }}>光模块 / 媒介</div>
                            <div className="font-semibold mt-0.5 truncate" title={String(ifAttrs.sfp_module || activeIf.cable_type)}>
                              {String(ifAttrs.sfp_module || activeIf.cable_type || 'cat6a')}
                            </div>
                          </div>
                          <div className="dcim-subcard p-2">
                            <div style={{ color: 'var(--text-3)' }}>收 / 发光功率</div>
                            <div className="font-semibold mt-0.5 text-emerald-400">
                              {rxOptDbm !== undefined
                                ? `${rxOptDbm.toFixed(1)} / ${txOptDbm !== undefined ? txOptDbm.toFixed(1) : '-'} dBm`
                                : '电口无光功率'}
                            </div>
                          </div>
                        </div>

                        {editingIf && canEdit && (
                          <div className="dcim-subcard p-3 grid grid-cols-1 sm:grid-cols-3 gap-2 text-xs items-end">
                            <input
                              value={ifPeer}
                              onChange={(e) => setIfPeer(e.target.value)}
                              placeholder="对端设备与端口"
                              className="dcim-card px-2 py-1.5 font-mono"
                              style={{ color: 'var(--text)' }}
                            />
                            <input
                              value={ifDesc}
                              onChange={(e) => setIfDesc(e.target.value)}
                              placeholder="端口用途说明"
                              className="dcim-card px-2 py-1.5"
                              style={{ color: 'var(--text)' }}
                            />
                            <div className="flex gap-1.5">
                              <select
                                value={ifAdmin}
                                onChange={(e) => setIfAdmin(e.target.value as 'up' | 'down')}
                                className="flex-1 dcim-card px-2 py-1.5 font-mono"
                                style={{ color: 'var(--text)' }}
                              >
                                <option value="up">up</option>
                                <option value="down">down</option>
                              </select>
                              <button disabled={patchIfMut.isPending} onClick={() => patchIfMut.mutate()} className="sw-btn py-1.5 px-2.5">
                                保存
                              </button>
                            </div>
                          </div>
                        )}

                        {telemetryEnabled && (
                          <div className="space-y-1.5">
                            <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] font-mono">
                              <span style={{ color: 'var(--text-3)' }}>
                                速率粒度 ({ifTel?.granularity_sec ?? telStepSec}s/点)
                              </span>
                              <div className="flex items-center gap-2">
                                <div className="inline-flex items-center gap-0.5">
                                  {([5, 15, 60] as const).map((s) => (
                                    <button
                                      key={s}
                                      onClick={() => setTelStepSec(s)}
                                      className={`sw-tab py-0.5 px-1.5 ${telStepSec === s ? 'sw-tab-active' : ''}`}
                                    >
                                      {s}s
                                    </button>
                                  ))}
                                </div>
                                <div className="inline-flex items-center gap-0.5">
                                  {([15, 45, 180] as const).map((m) => (
                                    <button
                                      key={m}
                                      onClick={() => setTelMinutes(m)}
                                      className={`sw-tab py-0.5 px-1.5 ${telMinutes === m ? 'sw-tab-active' : ''}`}
                                    >
                                      {m >= 60 ? `${m / 60}h` : `${m}m`}
                                    </button>
                                  ))}
                                </div>
                              </div>
                            </div>
                            <EChartsAreaChart series={ifTel?.series ?? []} events={ifTel?.events ?? []} height={160} isDark={isDark} />
                          </div>
                        )}
                      </div>

                      {/* Right 5 Cols: Peer Switch / Stack Group Interactive SVG & Highlighted Port */}
                      <div className="lg:col-span-5 dcim-card p-4 flex flex-col justify-between gap-3">
                        <div className="space-y-3">
                          <div className="flex items-center justify-between">
                            <span className="text-xs font-semibold flex items-center gap-1.5">
                              <Network size={13} className={isStackInterface(activeIf) ? 'text-violet-400' : 'text-sky-400'} />
                              <span>{peerStackMembers.length > 1 ? '对端堆叠集群与端口' : '对端互联设备与端口'}</span>
                            </span>
                            <span className={`text-[10px] font-mono ${isStackInterface(activeIf) ? 'text-violet-300' : 'text-sky-400'}`}>
                              {isStackInterface(activeIf) ? '物理堆叠直连' : activeIf.cable_type || '物理直连'}
                            </span>
                          </div>

                          {activeIf.peer_device_id ? (
                            <div className="dcim-subcard p-3 space-y-3 text-xs">
                              {isStackInterface(activeIf) && (
                                <div className="px-2 py-1.5 border border-violet-500/45 bg-violet-500/10 text-[11px] font-mono text-violet-200 flex items-center justify-between gap-2">
                                  <span>物理堆叠线缆 (Stack Cable)</span>
                                  <span>{String(ifAttrs.stack_link || stackGroup || '集群直连')}</span>
                                </div>
                              )}

                              {peerStackMembers.length > 1 ? (
                                <div className="space-y-2">
                                  <div className="flex items-center justify-between text-[10px] font-mono px-2 py-1 border border-violet-500/35 bg-violet-500/10 text-violet-200">
                                    <span>
                                      对端堆叠 · {String((peerDev?.attrs as Record<string, unknown> | undefined)?.stack_protocol || '堆叠')}
                                    </span>
                                    <span>{peerStackMembers.length} 台成员 · 高亮 {activeIf.peer_port_name}</span>
                                  </div>
                                  {peerStackMembers.map((pm) => {
                                    const isTargetChassis = pm.id === activeIf.peer_device_id
                                    const pmIfs = pm.interfaces ?? []
                                    return (
                                      <div
                                        key={pm.id}
                                        className={`p-2 border space-y-1.5 ${
                                          isTargetChassis ? 'border-sky-400/75 bg-sky-500/5' : 'border-[#252a36] bg-[#0a0c12]'
                                        }`}
                                      >
                                        <div className="flex items-center justify-between gap-2">
                                          <button
                                            type="button"
                                            onClick={() => onSelectDevice?.(pm.id)}
                                            className="font-semibold text-xs truncate hover:text-sky-300 cursor-pointer"
                                          >
                                            {pm.name}
                                          </button>
                                          <StatusBadge status={pm.status} />
                                        </div>
                                        <InteractiveSwitchFaceplate
                                          compact
                                          device={pm}
                                          interfaces={pmIfs}
                                          matchedPortId={isTargetChassis ? activeIf.peer_interface_id : undefined}
                                          matchedPortName={isTargetChassis ? activeIf.peer_port_name : undefined}
                                          onSelectPort={(pif) => onSelectDevice?.(pm.id, pif.id)}
                                        />
                                      </div>
                                    )
                                  })}
                                </div>
                              ) : (
                                <>
                                  <div className="flex items-start justify-between gap-2">
                                    <div className="flex items-center gap-2 min-w-0">
                                      <DeviceCategoryIcon category={peerDev?.category || 'switch'} size={15} />
                                      <div className="min-w-0">
                                        <div className="font-semibold text-sm truncate">{activeIf.peer_device_name}</div>
                                        <div className="text-[11px] font-mono truncate" style={{ color: 'var(--text-3)' }}>
                                          {activeIf.peer_device_model || peerDev?.model || '网络设备'} · {activeIf.peer_device_ip || '-'}
                                        </div>
                                      </div>
                                    </div>
                                    {peerDev && <StatusBadge status={peerDev.status} />}
                                  </div>

                                  {peerInterfaces.length > 0 ? (
                                    <div className="p-1.5 border" style={{ background: '#080a0f', borderColor: 'var(--border)' }}>
                                      <InteractiveSwitchFaceplate
                                        compact
                                        device={
                                          peerDev || {
                                            id: activeIf.peer_device_id!,
                                            name: activeIf.peer_device_name || '对端设备',
                                            model: activeIf.peer_device_model,
                                            mgmt_ip: activeIf.peer_device_ip,
                                          }
                                        }
                                        interfaces={peerInterfaces}
                                        matchedPortId={activeIf.peer_interface_id}
                                        matchedPortName={activeIf.peer_port_name}
                                        onSelectPort={(pif) => onSelectDevice?.(activeIf.peer_device_id!, pif.id)}
                                      />
                                    </div>
                                  ) : (
                                    peerDev?.front_image_url && (
                                      <div className="p-1.5 border" style={{ background: '#090b0f', borderColor: 'var(--border)' }}>
                                        <img src={peerDev.front_image_url} alt={peerDev.model} className="h-8 w-full min-w-0 object-contain" />
                                      </div>
                                    )
                                  )}
                                </>
                              )}

                              {/* Bidirectional Link Bridge Summary */}
                              <div className={`px-2.5 py-2 border text-[11px] font-mono flex items-center justify-between gap-2 ${
                                isStackInterface(activeIf) ? 'border-violet-500/40 bg-violet-500/10' : 'border-sky-500/35 bg-sky-500/10'
                              }`}>
                                <span className="truncate text-slate-200">{activeIf.name.replace(/.*[/\-]/, '')}</span>
                                <span className={`${isStackInterface(activeIf) ? 'text-violet-300' : 'text-sky-400'} shrink-0`}>
                                  ◀━━ {activeIf.speed_mbps >= 1000 ? `${activeIf.speed_mbps / 1000}G` : `${activeIf.speed_mbps}M`} ━━▶
                                </span>
                                <span className={`truncate font-semibold ${isStackInterface(activeIf) ? 'text-violet-200' : 'text-sky-300'}`}>
                                  {activeIf.peer_port_name || '-'}
                                </span>
                              </div>
                            </div>
                          ) : (
                            <div className="dcim-subcard p-4 text-xs space-y-1.5">
                              <div className="font-mono" style={{ color: 'var(--text-2)' }}>
                                标识：{activeIf.peer_label || '未接线 / 预留端口'}
                              </div>
                              <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                                可在「专线与供应商 → 线缆与双路供电」中添加物理跳线以绑定对端交换机。
                              </div>
                            </div>
                          )}
                        </div>

                        {activeIf.peer_device_id && onSelectDevice && (
                          <button
                            onClick={() => onSelectDevice(activeIf.peer_device_id!, activeIf.peer_interface_id)}
                            className="sw-btn w-full justify-between"
                          >
                            <span>切入对端设备：{activeIf.peer_device_name}</span>
                            <ArrowRight size={13} />
                          </button>
                        )}
                      </div>
                    </div>
                  )}
                </>
              ) : (
                <div className="dcim-subcard p-5 text-xs text-center" style={{ color: 'var(--text-3)' }}>
                  此设备无网络交换端口，请在「设备概览与编辑」中维护参数或查看事件。
                </div>
              )}
            </>
          )}

          {tab === 'events' && (
            <div className="space-y-2.5 text-xs">
              {events.length === 0 ? (
                <div className="dcim-subcard p-5 text-center" style={{ color: 'var(--text-3)' }}>
                  近期无异常波动或告警事件。
                </div>
              ) : (
                events.map((ev) => (
                  <div key={ev.id} className="dcim-subcard p-3 space-y-2">
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex items-center gap-2">
                        <StatusBadge
                          status={ev.resolved_at ? 'online' : ev.severity === 'critical' ? 'critical' : 'warning'}
                          label={ev.event_type}
                        />
                        {ev.if_name && <span className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>{ev.if_name}</span>}
                      </div>
                      <span className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                        {new Date(ev.occurred_at).toLocaleString()}
                      </span>
                    </div>
                    <div>{ev.summary}</div>
                    {canEdit && !ev.resolved_at && (
                      <div className="flex items-center justify-end gap-2 pt-1">
                        {!ev.acked_by && (
                          <button onClick={() => ackEvMut.mutate(ev.id)} className="sw-btn-ghost py-1 px-2">
                            确认告警
                          </button>
                        )}
                        <button onClick={() => resolveEvMut.mutate(ev.id)} className="sw-btn py-1 px-2">
                          标为已恢复
                        </button>
                      </div>
                    )}
                  </div>
                ))
              )}
            </div>
          )}

          {tab === 'config' && (
            <div className="space-y-3 text-xs">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-1">
                  <button
                    onClick={() => setCfgSubTab('diff')}
                    className={`sw-tab py-1 px-2.5 ${cfgSubTab === 'diff' ? 'sw-tab-active' : ''}`}
                  >
                    配置版本对比
                  </button>
                  {canEdit && (
                    <button
                      onClick={() => setCfgSubTab('telegraf')}
                      className={`sw-tab py-1 px-2.5 ${cfgSubTab === 'telegraf' ? 'sw-tab-active' : ''}`}
                    >
                      采集模板
                    </button>
                  )}
                </div>
                <div className="flex items-center gap-1.5">
                  {canEdit && dev?.mgmt_ip && (
                    <button
                      disabled={collectBusy}
                      onClick={async () => {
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
                      className="sw-btn-ghost py-1 px-2"
                    >
                      {collectBusy ? '采集中...' : 'SSH 只读抓配置'}
                    </button>
                  )}
                  {cfgSubTab === 'telegraf' && telegrafData?.telegraf_toml && (
                    <button
                      onClick={() => copyText('toml', telegrafData.telegraf_toml)}
                      className="sw-btn-ghost py-1 px-2 inline-flex items-center gap-1"
                    >
                      {copiedKey === 'toml' ? <Check size={11} className="text-emerald-400" /> : <Copy size={11} />}
                      <span>复制配置</span>
                    </button>
                  )}
                </div>
              </div>
              {collectMsg && (
                <div className="dcim-subcard px-3 py-1.5 font-mono text-[11px]" style={{ color: 'var(--text-2)' }}>
                  {collectMsg}
                </div>
              )}

              {cfgSubTab === 'diff' && (
                latestCfg ? (
                  <>
                    <div className="flex items-center justify-between font-mono text-[11px]" style={{ color: 'var(--text-2)' }}>
                      <span>
                        {prevCfg ? `${prevCfg.version_ref} → ` : ''}
                        {latestCfg.version_ref}
                      </span>
                      <span className="text-amber-500">只读审计快照</span>
                    </div>
                    <pre className="dcim-subcard p-3.5 text-[11px] font-mono leading-relaxed overflow-x-auto m-0">
                      {diffLines.map((l, idx) => (
                        <div
                          key={idx}
                          className={
                            l.sign === '+'
                              ? 'bg-emerald-500/12 text-emerald-400 px-1'
                              : l.sign === '-'
                                ? 'bg-rose-500/12 text-rose-400 px-1'
                                : ''
                          }
                        >
                          {l.sign} {l.text}
                        </div>
                      ))}
                    </pre>
                  </>
                ) : (
                  <div className="dcim-subcard p-5 text-center" style={{ color: 'var(--text-3)' }}>
                    暂无配置备份快照（选择核心/汇聚交换机可查看真实配置变更 Diff）。
                  </div>
                )
              )}

              {cfgSubTab === 'telegraf' && (
                <pre className="dcim-subcard p-3.5 text-[11px] font-mono leading-relaxed overflow-x-auto m-0">
                  {telegrafData?.telegraf_toml ?? '# 编译采集模板中...'}
                </pre>
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  )
}
