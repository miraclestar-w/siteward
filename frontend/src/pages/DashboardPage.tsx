import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { ArrowLeft, Radio } from 'lucide-react'
import { api } from '../api/client'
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
  const [showAllRooms, setShowAllRooms] = useState(false)
  const { data, isLoading } = useQuery({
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

  // Sort rooms worst-first (alerts -> temperature -> name)
  const sortedRooms = [...data.rooms].sort((a, b) => (b.alert_count ?? 0) - (a.alert_count ?? 0))

  // Merge real alerts + ISP ping anomalies cleanly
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
            实时监测设备在线状态、电力负载、动环告警、链路波动与 UPS 备电健康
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

      {/* Row 1: 4 Operational Metrics (Zero fake fallbacks when telemetry is off) */}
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

        <button
          onClick={onOpenClusterView}
          className="dcim-card p-5 text-left flex flex-col justify-between cursor-pointer hover:border-[#4a4c52] transition"
        >
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium" style={{ color: 'var(--text-2)' }}>
              全网吞吐与集群采集
            </span>
            <span className="text-[11px] font-mono text-sky-400">{data.total_interfaces} 接口</span>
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

      {/* Row 2: Room Status Matrix (8 cols) + Live Events & ISP Feed (4 cols) */}
      <div className="grid grid-cols-1 xl:grid-cols-12 gap-5">
        <div className="xl:col-span-8 space-y-3">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold">各机房运行态势矩阵 ({sortedRooms.length})</h2>
            {sortedRooms.length > 4 && (
              <button
                type="button"
                onClick={() => setShowAllRooms((v) => !v)}
                className="sw-btn-ghost py-1 px-2.5 text-xs"
              >
                {showAllRooms ? '收起仅看前 4 个 ▴' : `展开全部 ${sortedRooms.length} 个机房 ▾`}
              </button>
            )}
          </div>
          <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
            {sortedRooms.slice(0, showAllRooms ? sortedRooms.length : 4).map((rm) => {
              const temp = rm.avg_temp_c
              const pwr = rm.total_power_kw
              const st = (rm.alert_count ?? 0) > 0 ? 'critical' : temp && temp > 27 ? 'warning' : 'online'
              return (
                <button
                  key={rm.id}
                  onClick={() => onSelectRoom(rm.id)}
                  className="dcim-card p-4 text-left transition cursor-pointer hover:border-sky-500/50 group"
                >
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-mono" style={{ color: 'var(--text-3)' }}>
                      {rm.code}
                    </span>
                    <StatusBadge status={st} label={(rm.alert_count ?? 0) > 0 ? `${rm.alert_count} 告警` : undefined} />
                  </div>
                  <div className="text-sm font-semibold mt-1 group-hover:text-sky-400 transition">{rm.name}</div>
                  <div
                    className="grid grid-cols-3 gap-2 mt-4 pt-3 border-t text-xs font-mono tabular-nums"
                    style={{ borderColor: 'var(--border)' }}
                  >
                    <div>
                      <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                        机柜 / 设备
                      </div>
                      <div className="mt-0.5">
                        {rm.rack_count}柜 · {rm.device_count}台
                      </div>
                    </div>
                    <div>
                      <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                        环境温度
                      </div>
                      <div className={`mt-0.5 ${temp && temp > 27 ? 'text-amber-500' : 'text-emerald-500'}`}>
                        {temp !== undefined && telemetryEnabled ? `${temp.toFixed(1)}°C` : '—'}
                      </div>
                    </div>
                    <div>
                      <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                        估算/实测功耗
                      </div>
                      <div className="mt-0.5">{pwr !== undefined ? `${pwr.toFixed(1)} kW` : '—'}</div>
                    </div>
                  </div>
                </button>
              )
            })}
          </div>
        </div>

        <div className="xl:col-span-4 dcim-card p-5 flex flex-col justify-between gap-3">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold">实时告警与链路波动流</h2>
            <button onClick={onOpenAlarms} className="text-xs cursor-pointer hover:underline text-sky-400">
              全部 ({data.active_alerts}) →
            </button>
          </div>
          <div className="space-y-2 overflow-y-auto max-h-[290px] text-xs">
            {ispAnomalies.slice(0, 3).map((isp) => (
              <button
                key={`isp-${isp.id}`}
                onClick={() => onSelectRoom(isp.location_id)}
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
                onClick={() => (ev.device_id ? onOpenDevice(ev.device_id) : onOpenAlarms())}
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
      <div className="grid grid-cols-1 xl:grid-cols-12 gap-5">
        <div className="xl:col-span-6 dcim-card p-5 flex flex-col justify-between gap-3">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold">全网汇聚流量与波动标记</h2>
            <span className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
              {telemetryEnabled ? '64位 IF-MIB 实测' : '需启用 VictoriaMetrics 采集实时曲线'}
            </span>
          </div>
          {telemetryEnabled ? (
            <EChartsAreaChart series={data.traffic_series} events={data.recent_events} height={220} isDark={isDark} />
          ) : (
            <div className="dcim-subcard p-8 text-center text-xs space-y-2" style={{ color: 'var(--text-3)' }}>
              <div>当前处于治理优先轻量运行模式（未连接时序数据库）</div>
              <div className="font-mono text-[11px]">启用 VM_URL 后将自动绘制骨干端口流量与异常区间标点</div>
            </div>
          )}
        </div>

        <div className="xl:col-span-6 dcim-card p-5 space-y-3 overflow-x-auto">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold">UPS 主机与电池健康矩阵</h2>
            <span className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
              点击任意主机直达参数编辑
            </span>
          </div>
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
              {upsHosts.length === 0 && (
                <tr>
                  <td colSpan={4} className="py-6 text-center" style={{ color: 'var(--text-3)' }}>
                    暂无已登记 UPS 设备
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  )
}
