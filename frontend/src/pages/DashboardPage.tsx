import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, ChevronRight, Radio, X } from 'lucide-react'
import { api } from '../api/client'
import type { EventItem, Location } from '../api/types'
import { EChartsAreaChart } from '../components/telemetry/EChartsAreaChart'
import { StatusBadge } from '../components/ui/StatusBadge'

interface Props {
  isDark: boolean
  telemetryEnabled?: boolean
  onSelectRoom: (roomId: string) => void
  onOpenDevice: (deviceId: string, initialTab?: 'ports' | 'overview') => void
  onOpenClusterView: () => void
  onOpenAlarms: () => void
  onOpenGovernance?: () => void
}

export function DashboardPage({
  isDark,
  telemetryEnabled = false,
  onSelectRoom,
  onOpenDevice,
  onOpenClusterView,
  onOpenAlarms,
  onOpenGovernance,
}: Props) {
  const qc = useQueryClient()
  const [showAllRooms, setShowAllRooms] = useState(false)
  const [cityFilter, setCityFilter] = useState('all')
  const [roomSnapshot, setRoomSnapshot] = useState<Location | null>(null)
  const [eventModal, setEventModal] = useState<EventItem | null>(null)
  const [clusterModalOpen, setClusterModalOpen] = useState(false)

  const { data, isLoading, isError, refetch } = useQuery({
    queryKey: ['overview'],
    queryFn: api.overviewView,
    refetchInterval: 15000,
  })
  const { data: allDevicesData } = useQuery({
    queryKey: ['devices-all'],
    queryFn: () => api.devices(),
    refetchInterval: 30000,
  })
  const { data: ispData } = useQuery({
    queryKey: ['monitoring-isp-summaries'],
    queryFn: api.ispSummaries,
    refetchInterval: 15000,
  })
  const { data: clusterData } = useQuery({
    queryKey: ['cluster-status-snapshot'],
    queryFn: api.clusterStatus,
    enabled: clusterModalOpen,
  })

  const ackMut = useMutation({
    mutationFn: (id: number) => api.ackEvent(id),
    onSuccess: () => {
      setEventModal(null)
      void qc.invalidateQueries({ queryKey: ['overview'] })
    },
  })
  const resolveMut = useMutation({
    mutationFn: (id: number) => api.resolveEvent(id),
    onSuccess: () => {
      setEventModal(null)
      void qc.invalidateQueries({ queryKey: ['overview'] })
    },
  })

  if (isError && !data) return <div role="alert" className="dcim-card p-5">加载失败，请重试。<button className="sw-btn" onClick={() => void refetch()}>重试</button></div>

  if (isLoading || !data) {
    return (
      <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-5">
        {[1, 2, 3, 4].map((n) => (
          <div key={n} className="dcim-card p-5 h-32 animate-pulse" />
        ))}
      </div>
    )
  }

  const healthPct = data.total_devices > 0 ? (data.online_devices / data.total_devices) * 100 : 100
  const uPct = data.total_u > 0 ? Math.round((data.used_u / data.total_u) * 100) : 0
  const powerPct = data.rated_power_kw > 0 ? Math.min(100, Math.round((data.total_power_kw / data.rated_power_kw) * 100)) : 0

  // Sort rooms worst-first & group concisely into compact table rows (saves ~65% vertical space vs 16-card grid)
  const sortedRooms = [...data.rooms].sort((a, b) => (b.alert_count ?? 0) - (a.alert_count ?? 0))
  const roomCities = Array.from(new Set(sortedRooms.map((r) => r.code.split('-')[1] || '其他')))
  const filteredRooms = sortedRooms.filter((r) => cityFilter === 'all' || (r.code.split('-')[1] || '其他') === cityFilter)

  const ispAnomalies = (ispData?.items ?? []).filter((s) => s.is_anomaly)
  const allDevs = allDevicesData?.items ?? []
  const upsHosts = allDevs.filter((d) => d.category === 'ups').slice(0, 8)
  const upsBats = allDevs.filter((d) => d.category === 'ups_battery')
  const batByHost = new Map<string, (typeof upsBats)[number]>()
  for (const b of upsBats) {
    const paired = String((b.attrs as Record<string, unknown>)?.paired_ups_name || '')
    if (paired) batByHost.set(paired, b)
  }
  const hasLiveTemp = telemetryEnabled && data.avg_temp_c > 0

  return (
    <div className="space-y-5">
      {/* Focused Monitoring Header Bar */}
      <div className="dcim-card px-4 py-3 flex flex-wrap items-center justify-between gap-3 text-xs">
        <div className="space-y-0.5">
          <div className="text-sm font-semibold">监控总览 · 基础设施运行与采集态势</div>
          <div className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
            点击机房或告警默认先弹出运行快照卡片；仅点击卡片内明确跳转按钮时切换页面
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <span
            className={`px-2.5 py-1 border font-mono text-[11px] inline-flex items-center gap-1.5 ${
              telemetryEnabled
                ? 'border-emerald-500/40 bg-emerald-500/12 text-emerald-400'
                : 'border-sky-500/40 bg-sky-500/10 text-sky-400'
            }`}
          >
            <Radio size={11} />
            <span>{telemetryEnabled ? 'VictoriaMetrics 实时遥测已接入' : '静态台账估算模式（遥测未开启）'}</span>
          </span>
          {onOpenGovernance && (
            <button onClick={onOpenGovernance} className="sw-btn-ghost py-1 px-2.5 inline-flex items-center gap-1">
              <ArrowLeft size={12} />
              <span>返回风险总览</span>
            </button>
          )}
        </div>
      </div>

      {/* Row 1: 4 Operational Metrics */}
      <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-5">
        <div className="dcim-card p-5 flex items-center justify-between gap-4">
          <div>
            <div className="text-xs font-medium" style={{ color: 'var(--text-2)' }}>
              全网设备在线率
            </div>
            <div className="text-2xl font-semibold tracking-tight tabular-nums mt-1.5">
              {healthPct.toFixed(1)}
              <span className="text-sm font-normal ml-0.5" style={{ color: 'var(--text-3)' }}>
                %
              </span>
            </div>
            <div className="text-xs font-mono mt-1.5" style={{ color: 'var(--text-3)' }}>
              {data.online_devices} / {data.total_devices} 台正常 · {data.rack_count} 机柜
            </div>
          </div>
          <svg width="54" height="54" viewBox="0 0 56 56" className="shrink-0">
            <circle cx="28" cy="28" r="22" fill="none" stroke="var(--chart-grid)" strokeWidth="5" />
            <circle
              cx="28"
              cy="28"
              r="22"
              fill="none"
              stroke={data.critical_alerts > 0 ? '#f43f5e' : '#10b981'}
              strokeWidth="5"
              strokeDasharray="138.2"
              strokeDashoffset={138.2 * (1 - healthPct / 100)}
              transform="rotate(-90 28 28)"
            />
            <text x="28" y="32" textAnchor="middle" fill="var(--text)" fontSize="11" fontFamily="ui-monospace,monospace" fontWeight="600">
              {data.critical_alerts > 0 ? 'ALT' : 'OK'}
            </text>
          </svg>
        </div>

        <div className="dcim-card p-5 flex flex-col justify-between">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium" style={{ color: 'var(--text-2)' }}>
              {telemetryEnabled ? '全网实测供电负载' : '全网额定估算负荷'}
            </span>
            <span className="text-[11px] font-mono" style={{ color: 'var(--text-2)' }}>
              额定 {data.rated_power_kw.toFixed(0)} kW
            </span>
          </div>
          <div className="text-2xl font-semibold tracking-tight tabular-nums mt-1.5">
            {data.total_power_kw.toFixed(1)}
            <span className="text-sm font-normal ml-1" style={{ color: 'var(--text-3)' }}>
              kW
            </span>
          </div>
          <div className="mt-2.5 space-y-1">
            <div className="w-full h-1.5 overflow-hidden" style={{ background: 'var(--chart-grid)' }}>
              <div className="h-full bg-sky-400" style={{ width: `${powerPct}%` }} />
            </div>
            <div className="flex justify-between text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
              <span>U位 {uPct}% ({data.used_u}/{data.total_u}U)</span>
              <span>{powerPct}% 电力占比</span>
            </div>
          </div>
        </div>

        <div className={`dcim-card p-5 flex flex-col justify-between ${data.water_leak_alerts > 0 ? 'siteward-glow-stage border-rose-500/60' : ''}`}>
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium" style={{ color: 'var(--text-2)' }}>
              动环温湿度 &amp; 水浸
            </span>
            <StatusBadge
              status={data.water_leak_alerts > 0 ? 'critical' : 'online'}
              label={data.water_leak_alerts > 0 ? `水浸 (${data.water_leak_alerts})` : '干燥安全'}
              pulse={data.water_leak_alerts > 0}
            />
          </div>
          <div className="flex items-baseline gap-3 mt-1.5 tabular-nums">
            <div className="text-2xl font-semibold tracking-tight">
              {hasLiveTemp ? data.avg_temp_c.toFixed(1) : '—'}
              <span className="text-sm font-normal ml-0.5" style={{ color: 'var(--text-3)' }}>
                °C
              </span>
            </div>
            <div className="text-base font-medium" style={{ color: 'var(--text-2)' }}>
              {hasLiveTemp && data.avg_humi_pct > 0 ? data.avg_humi_pct.toFixed(0) : '—'}
              <span className="text-xs ml-0.5" style={{ color: 'var(--text-3)' }}>
                %RH
              </span>
            </div>
          </div>
          <div className="text-xs font-mono mt-1.5" style={{ color: 'var(--text-3)' }}>
            {hasLiveTemp ? '温湿度传感器实时回传' : '未开启实时遥测，显示最新水浸状态'}
          </div>
        </div>

        {/* Opens Popover Card instead of jumping immediately */}
        <button
          onClick={() => setClusterModalOpen(true)}
          className="dcim-card p-5 text-left flex flex-col justify-between cursor-pointer hover:border-[#4a4c52] transition"
        >
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium" style={{ color: 'var(--text-2)' }}>
              全网吞吐与集群采集
            </span>
            <span className="text-[11px] font-mono text-sky-400">点击看节点卡片</span>
          </div>
          <div className="text-2xl font-semibold tracking-tight tabular-nums mt-1.5">
            {telemetryEnabled ? data.total_throughput_gbps.toFixed(2) : '—'}
            <span className="text-sm font-normal ml-1" style={{ color: 'var(--text-3)' }}>
              Gbps
            </span>
          </div>
          <div className="text-xs font-mono mt-1.5" style={{ color: 'var(--text-3)' }}>
            {data.collector_online}/{data.collector_total} 采集器 · {data.cluster_healthy}/{data.cluster_total} HA 节点
          </div>
        </button>
      </div>

      {/* Row 2: Compact High-Density Room Table (8 cols) + Event/ISP Feed (4 cols) */}
      <div className="grid grid-cols-1 xl:grid-cols-12 gap-5">
        <div className="xl:col-span-8 dcim-card p-4 sm:p-5 space-y-3 min-w-0">
          <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2">
            <div>
              <h2 className="text-sm font-semibold">各机房运行压缩清单 ({sortedRooms.length})</h2>
              <div className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
                点击行弹出机房运行快照卡片，不直接离开总览页
              </div>
            </div>
            <div className="flex items-center gap-2 text-xs">
              <select
                value={cityFilter}
                onChange={(e) => setCityFilter(e.target.value)}
                className="dcim-subcard px-2 py-1 text-[11px]"
                style={{ color: 'var(--text-2)' }}
              >
                <option value="all">全部区域</option>
                {roomCities.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </select>
              {filteredRooms.length > 6 && (
                <button
                  type="button"
                  onClick={() => setShowAllRooms((v) => !v)}
                  className="sw-btn-ghost py-1 px-2.5 text-xs"
                >
                  {showAllRooms ? '收起仅看前 6 行' : `展开全部 ${filteredRooms.length} 行`}
                </button>
              )}
            </div>
          </div>

          {/* Mobile Room Cards */}
          <div className="md:hidden space-y-2">
            {filteredRooms.slice(0, showAllRooms ? filteredRooms.length : 6).map((rm) => {
              const temp = rm.avg_temp_c
              const pwr = rm.total_power_kw
              const st = (rm.alert_count ?? 0) > 0 ? 'critical' : temp && temp > 27 ? 'warning' : 'online'
              return (
                <button
                  key={rm.id}
                  type="button"
                  onClick={() => setRoomSnapshot(rm)}
                  className="w-full dcim-subcard p-3 text-left flex items-center justify-between gap-2 cursor-pointer"
                >
                  <div className="min-w-0 space-y-1">
                    <div className="font-semibold text-xs truncate">
                      {rm.name} <span className="font-mono font-normal text-[11px]" style={{ color: 'var(--text-3)' }}>({rm.code})</span>
                    </div>
                    <div className="font-mono text-[11px] flex flex-wrap gap-2" style={{ color: 'var(--text-2)' }}>
                      <span>{rm.rack_count}柜·{rm.device_count}台</span>
                      <span className={temp && temp > 27 ? 'text-amber-500' : 'text-emerald-500'}>
                        {temp !== undefined && telemetryEnabled ? `${temp.toFixed(1)}°C` : '—'}
                      </span>
                      <span>{pwr !== undefined ? `${pwr.toFixed(1)}kW` : '—'}</span>
                    </div>
                  </div>
                  <div className="flex items-center gap-1.5 shrink-0">
                    <StatusBadge status={st} label={(rm.alert_count ?? 0) > 0 ? `${rm.alert_count} 告警` : undefined} />
                    <ChevronRight size={14} style={{ color: 'var(--text-3)' }} />
                  </div>
                </button>
              )
            })}
          </div>

          <div className="hidden md:block overflow-x-auto">
          <table className="w-full text-xs text-left border-collapse">
            <thead>
              <tr className="border-b font-mono" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                <th className="py-2 pr-3">机房编号 / 名称</th>
                <th className="py-2 pr-3">规模</th>
                <th className="py-2 pr-3">环境温度</th>
                <th className="py-2 pr-3">负荷估算</th>
                <th className="py-2 pr-3">告警态</th>
                <th className="py-2 text-right">快捷</th>
              </tr>
            </thead>
            <tbody className="font-mono tabular-nums">
              {filteredRooms.slice(0, showAllRooms ? filteredRooms.length : 6).map((rm, idx) => {
                const temp = rm.avg_temp_c
                const pwr = rm.total_power_kw
                const st = (rm.alert_count ?? 0) > 0 ? 'critical' : temp && temp > 27 ? 'warning' : 'online'
                return (
                  <tr
                    key={rm.id}
                    onClick={() => setRoomSnapshot(rm)}
                    className="cursor-pointer hover:opacity-90"
                    style={{ background: idx % 2 === 0 ? 'rgba(255,255,255,0.015)' : 'rgba(255,255,255,0.035)' }}
                  >
                    <td className="py-2 px-2 font-sans">
                      <span className="font-semibold">{rm.name}</span>
                      <span className="ml-2 font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                        {rm.code}
                      </span>
                    </td>
                    <td className="py-2 pr-3 text-[11px]">
                      {rm.rack_count}柜 · {rm.device_count}台
                    </td>
                    <td className={`py-2 pr-3 text-[11px] ${temp && temp > 27 ? 'text-amber-500' : 'text-emerald-500'}`}>
                      {temp !== undefined && telemetryEnabled ? `${temp.toFixed(1)}°C` : '—'}
                    </td>
                    <td className="py-2 pr-3 text-[11px]">{pwr !== undefined ? `${pwr.toFixed(1)} kW` : '—'}</td>
                    <td className="py-2 pr-3">
                      <StatusBadge status={st} label={(rm.alert_count ?? 0) > 0 ? `${rm.alert_count} 告警` : undefined} />
                    </td>
                    <td className="py-2 pr-2 text-right">
                      <ChevronRight size={13} className="inline" style={{ color: 'var(--text-3)' }} />
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
          </div>
        </div>

        <div className="xl:col-span-4 dcim-card p-4 sm:p-5 flex flex-col justify-between gap-3 min-w-0">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold">实时告警与链路波动流</h2>
            <button onClick={onOpenAlarms} className="text-xs cursor-pointer hover:underline text-sky-400">
              全部告警 →
            </button>
          </div>
          <div className="space-y-2 overflow-y-auto max-h-[290px] text-xs">
            {ispAnomalies.slice(0, 3).map((isp) => (
              <button
                key={`isp-${isp.id}`}
                onClick={() => {
                  const hit = sortedRooms.find((r) => r.id === isp.location_id)
                  if (hit) setRoomSnapshot(hit)
                }}
                className="w-full dcim-subcard p-2.5 text-left cursor-pointer hover:border-sky-500/40 transition space-y-1"
              >
                <div className="flex items-center justify-between gap-2">
                  <StatusBadge status={isp.loss_pct >= 3 ? 'critical' : 'warning'} label="ISP 波动" />
                  <span className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                    {new Date(isp.bucket_minute).toLocaleTimeString()}
                  </span>
                </div>
                <div className="leading-snug truncate">
                  {isp.location_name || '专线'} → {isp.target} 延迟 {isp.max_latency_ms.toFixed(0)}ms / 丢包 {isp.loss_pct.toFixed(1)}%
                </div>
              </button>
            ))}
            {data.recent_events.slice(0, 6).map((ev) => (
              <button
                key={ev.id}
                onClick={() => setEventModal(ev)}
                className="w-full dcim-subcard p-2.5 text-left cursor-pointer hover:border-sky-500/40 transition space-y-1"
              >
                <div className="flex items-center justify-between gap-2">
                  <StatusBadge
                    status={ev.severity === 'critical' ? 'critical' : ev.severity === 'warning' ? 'warning' : 'online'}
                    label={ev.event_type}
                    pulse={ev.severity === 'critical' && !ev.acked_at && !ev.resolved_at}
                  />
                  <span className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                    {new Date(ev.occurred_at).toLocaleTimeString()}
                  </span>
                </div>
                <div className="line-clamp-2 leading-snug">{ev.summary}</div>
              </button>
            ))}
            {ispAnomalies.length === 0 && data.recent_events.length === 0 && (
              <div className="dcim-subcard p-6 text-center text-xs" style={{ color: 'var(--text-3)' }}>
                暂无未闭环告警或异常波动
              </div>
            )}
          </div>
        </div>
      </div>

      {/* Row 3: Traffic Curve + Real UPS Host & Battery Bank Health Matrix */}
      <div className="grid grid-cols-1 xl:grid-cols-12 gap-5 items-stretch">
        <div className="xl:col-span-6 dcim-card p-4 sm:p-5 flex flex-col gap-3 min-w-0">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold">全网汇聚流量与波动标记</h2>
            <span className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
              {telemetryEnabled ? '64位 IF-MIB 实测' : '需启用 VictoriaMetrics 采集实时曲线'}
            </span>
          </div>
          {telemetryEnabled && data.traffic_series.length > 0 && (() => {
            const inVals = (data.traffic_series[0]?.points ?? []).map((p) => p.value)
            const outVals = (data.traffic_series[1]?.points ?? []).map((p) => p.value)
            const peakIn = inVals.length > 0 ? Math.max(...inVals) : 0
            const peakOut = outVals.length > 0 ? Math.max(...outVals) : 0
            const spikeCount = data.recent_events.filter((e) => e.severity === 'critical' || e.severity === 'warning').length
            return (
              <div className="grid grid-cols-2 sm:grid-cols-4 gap-2 text-[11px] font-mono tabular-nums">
                <div className="dcim-subcard px-2.5 py-1.5">
                  <div style={{ color: 'var(--text-3)' }}>入向峰值</div>
                  <div className="font-semibold text-indigo-400 mt-0.5">{peakIn.toFixed(2)} Gbps</div>
                </div>
                <div className="dcim-subcard px-2.5 py-1.5">
                  <div style={{ color: 'var(--text-3)' }}>出向峰值</div>
                  <div className="font-semibold text-sky-400 mt-0.5">{peakOut.toFixed(2)} Gbps</div>
                </div>
                <div className="dcim-subcard px-2.5 py-1.5">
                  <div style={{ color: 'var(--text-3)' }}>UPS 均载</div>
                  <div className="font-semibold text-emerald-400 mt-0.5">{data.avg_ups_load_pct.toFixed(1)}%</div>
                </div>
                <div className="dcim-subcard px-2.5 py-1.5">
                  <div style={{ color: 'var(--text-3)' }}>波动标记</div>
                  <div className="font-semibold text-amber-400 mt-0.5">{spikeCount} 次异常</div>
                </div>
              </div>
            )
          })()}
          {telemetryEnabled ? (
            <div className="flex-1 min-h-[280px] flex items-center">
              <EChartsAreaChart series={data.traffic_series} events={data.recent_events} height={290} isDark={isDark} />
            </div>
          ) : (
            <div className="dcim-subcard p-8 text-center text-xs space-y-2" style={{ color: 'var(--text-3)' }}>
              <div>当前处于治理优先轻量运行模式（未连接时序数据库）</div>
              <div className="font-mono text-[11px]">启用 VM_URL 后将自动绘制骨干端口流量与异常区间标点</div>
            </div>
          )}
        </div>

        <div className="xl:col-span-6 dcim-card p-4 sm:p-5 space-y-3 min-w-0">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-sm font-semibold">UPS 主机与电池健康矩阵</h2>
            <span className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
              点击主机弹出设备编辑卡片
            </span>
          </div>
          {/* Mobile UPS Cards */}
          <div className="md:hidden space-y-2">
            {upsHosts.map((u) => {
              const bat = batByHost.get(u.name)
              const bAttrs = (bat?.attrs || {}) as Record<string, unknown>
              const uAttrs = (u.attrs || {}) as Record<string, unknown>
              return (
                <button
                  key={u.id}
                  type="button"
                  onClick={() => onOpenDevice(u.id, 'overview')}
                  className="w-full dcim-subcard p-3 text-left flex items-center justify-between gap-2 cursor-pointer"
                >
                  <div className="min-w-0 space-y-0.5 font-mono text-[11px]">
                    <div className="text-xs font-semibold truncate" style={{ color: 'var(--text)' }}>
                      {u.name} · {u.vendor} {String(uAttrs.capacity_kva ?? 10)}kVA
                    </div>
                    <div className="truncate" style={{ color: 'var(--text-3)' }}>
                      {bat ? bat.name : '内置电池组'} · {bat
                        ? `${String(bAttrs.battery_voltage_v ?? 72)}V · SOH ${String(bAttrs.battery_soh_pct ?? 98)}% · ${String(bAttrs.autonomy_min ?? 45)}m`
                        : String(uAttrs.input_phase || '双路供电')}
                    </div>
                  </div>
                  <StatusBadge status={u.status} />
                </button>
              )
            })}
          </div>

          <div className="hidden md:block overflow-x-auto">
          <table className="w-full text-xs text-left border-collapse">
            <thead>
              <tr className="border-b font-mono" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                <th className="py-2 pr-3">UPS 主机</th>
                <th className="py-2 pr-3">配对电池柜</th>
                <th className="py-2 pr-3">健康/续航</th>
                <th className="py-2 text-right">状态</th>
              </tr>
            </thead>
            <tbody className="font-mono tabular-nums">
              {upsHosts.map((u, idx) => {
                const bat = batByHost.get(u.name)
                const bAttrs = (bat?.attrs || {}) as Record<string, unknown>
                const uAttrs = (u.attrs || {}) as Record<string, unknown>
                return (
                  <tr
                    key={u.id}
                    onClick={() => onOpenDevice(u.id, 'overview')}
                    className="cursor-pointer hover:opacity-90"
                    style={{ background: idx % 2 === 0 ? 'rgba(255,255,255,0.015)' : 'rgba(255,255,255,0.035)' }}
                  >
                    <td className="py-2 px-2">
                      <div className="font-semibold">{u.name}</div>
                      <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                        {u.vendor} · {String(uAttrs.capacity_kva ?? 10)}kVA
                      </div>
                    </td>
                    <td className="py-2 pr-3 text-[11px]">{bat ? bat.name : '内置电池组'}</td>
                    <td className="py-2 pr-3 text-[11px]">
                      {bat
                        ? `${String(bAttrs.battery_voltage_v ?? 72)}V · SOH ${String(bAttrs.battery_soh_pct ?? 98)}% · ${String(bAttrs.autonomy_min ?? 45)}m`
                        : String(uAttrs.input_phase || '双路供电')}
                    </td>
                    <td className="py-2 pr-2 text-right">
                      <StatusBadge status={u.status} />
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
          </div>
        </div>
      </div>

      {/* Modal 1: Room Runtime Snapshot (Pop-up card instead of jumping away) */}
      {roomSnapshot && (
        <div className="fixed inset-0 z-50 bg-black/75 flex items-center justify-center p-4" onClick={() => setRoomSnapshot(null)}>
          <div className="dcim-card p-5 w-full max-w-md space-y-4 text-xs" onClick={(e) => e.stopPropagation()}>
            <div className="flex items-center justify-between">
              <div>
                <div className="text-sm font-semibold">{roomSnapshot.name}</div>
                <div className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                  {roomSnapshot.code}
                </div>
              </div>
              <button onClick={() => setRoomSnapshot(null)} className="sw-btn-ghost p-1"><X size={14} /></button>
            </div>
            <div className="grid grid-cols-3 gap-2 font-mono">
              <div className="dcim-subcard p-2.5">
                <div style={{ color: 'var(--text-3)' }}>机柜/设备</div>
                <div className="mt-1 font-semibold">{roomSnapshot.rack_count}柜 · {roomSnapshot.device_count}台</div>
              </div>
              <div className="dcim-subcard p-2.5">
                <div style={{ color: 'var(--text-3)' }}>功耗</div>
                <div className="mt-1 font-semibold">{roomSnapshot.total_power_kw?.toFixed(1) ?? '—'} kW</div>
              </div>
              <div className="dcim-subcard p-2.5">
                <div style={{ color: 'var(--text-3)' }}>未闭环告警</div>
                <div className={`mt-1 font-semibold ${(roomSnapshot.alert_count ?? 0) > 0 ? 'text-rose-400' : 'text-emerald-400'}`}>
                  {roomSnapshot.alert_count ?? 0} 起
                </div>
              </div>
            </div>
            <div className="flex justify-end gap-2 pt-1">
              <button onClick={() => setRoomSnapshot(null)} className="sw-btn-ghost">关闭</button>
              <button
                onClick={() => {
                  const id = roomSnapshot.id
                  setRoomSnapshot(null)
                  onSelectRoom(id)
                }}
                className="sw-btn"
              >
                进入机房平面图 →
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Modal 2: Event Snapshot Popover */}
      {eventModal && (
        <div className="fixed inset-0 z-50 bg-black/75 flex items-center justify-center p-4" onClick={() => setEventModal(null)}>
          <div className="dcim-card p-5 w-full max-w-md space-y-3 text-xs" onClick={(e) => e.stopPropagation()}>
            <div className="flex items-center justify-between">
              <StatusBadge status={eventModal.severity === 'critical' ? 'critical' : 'warning'} label={eventModal.event_type} />
              <button onClick={() => setEventModal(null)} className="sw-btn-ghost p-1"><X size={14} /></button>
            </div>
            <div className="text-sm font-semibold">{eventModal.summary}</div>
            <div className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
              设备: {eventModal.device_name || '系统级'} · 发生时间: {new Date(eventModal.occurred_at).toLocaleString()}
            </div>
            <div className="flex flex-wrap justify-end gap-2 pt-2">
              {!eventModal.acked_at && (
                <button disabled={ackMut.isPending} onClick={() => ackMut.mutate(eventModal.id)} className="sw-btn-ghost">
                  确认知悉
                </button>
              )}
              {!eventModal.resolved_at && (
                <button disabled={resolveMut.isPending} onClick={() => resolveMut.mutate(eventModal.id)} className="sw-btn border-emerald-500/45 text-emerald-400">
                  标记恢复
                </button>
              )}
              {eventModal.device_id && (
                <button
                  onClick={() => {
                    const did = eventModal.device_id!
                    setEventModal(null)
                    onOpenDevice(did)
                  }}
                  className="sw-btn"
                >
                  打开设备卡片 →
                </button>
              )}
            </div>
          </div>
        </div>
      )}

      {/* Modal 3: Cluster & Collector Snapshot Popover */}
      {clusterModalOpen && (
        <div className="fixed inset-0 z-50 bg-black/75 flex items-center justify-center p-4" onClick={() => setClusterModalOpen(false)}>
          <div className="dcim-card p-5 w-full max-w-lg space-y-3 text-xs" onClick={(e) => e.stopPropagation()}>
            <div className="flex items-center justify-between">
              <div className="text-sm font-semibold">集群节点与采集器状态卡片</div>
              <button onClick={() => setClusterModalOpen(false)} className="sw-btn-ghost p-1"><X size={14} /></button>
            </div>
            <div className="space-y-2 font-mono">
              {(clusterData?.nodes ?? []).map((n) => (
                <div key={n.node_id} className="dcim-subcard px-3 py-2 flex items-center justify-between">
                  <span>{n.node_id} ({n.role})</span>
                  <StatusBadge status={n.status === 'healthy' ? 'online' : 'critical'} label={n.status} />
                </div>
              ))}
            </div>
            <div className="flex justify-end gap-2 pt-1">
              <button onClick={() => setClusterModalOpen(false)} className="sw-btn-ghost">关闭</button>
              <button
                onClick={() => {
                  setClusterModalOpen(false)
                  onOpenClusterView()
                }}
                className="sw-btn"
              >
                前往节点与互检页 →
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
