import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { api } from '../api/client'
import { EChartsAreaChart } from '../components/telemetry/EChartsAreaChart'
import { RadialGauge } from '../components/telemetry/RadialGauge'
import { StatusBadge } from '../components/ui/StatusBadge'

interface Props {
  isDark: boolean
  onSelectRoom: (roomId: string) => void
  onOpenDevice: (deviceId: string) => void
  onOpenClusterView: () => void
  onOpenAlarms: () => void
}

export function DashboardPage({ isDark, onSelectRoom, onOpenDevice, onOpenClusterView, onOpenAlarms }: Props) {
  const [showAllRooms, setShowAllRooms] = useState(false)
  const { data, isLoading } = useQuery({
    queryKey: ['overview'],
    queryFn: api.overviewView,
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
  const powerPct = data.rated_power_kw > 0 ? Math.min(100, Math.round((data.total_power_kw / data.rated_power_kw) * 100)) : 42

  // Sort rooms worst-first so faults surface in <3s
  const sortedRooms = [...data.rooms].sort((a, b) => (b.alert_count ?? 0) - (a.alert_count ?? 0))

  return (
    <div className="space-y-6">
      {/* Row 1: 4 Crisp KPI Hero Cards */}
      <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-5">
        <div className="dcim-card p-5 flex items-center justify-between gap-4">
          <div>
            <div className="text-xs font-medium" style={{ color: 'var(--text-2)' }}>
              基础设施健康度
            </div>
            <div className="text-2xl font-semibold tracking-tight tabular-nums mt-1.5">
              {healthPct.toFixed(1)}
              <span className="text-sm font-normal ml-0.5" style={{ color: 'var(--text-3)' }}>
                %
              </span>
            </div>
            <div className="text-xs font-mono mt-1.5" style={{ color: 'var(--text-3)' }}>
              {data.online_devices} / {data.total_devices} 设备在线 · {data.rack_count} 机柜
            </div>
          </div>
          <svg width="56" height="56" viewBox="0 0 56 56" className="shrink-0">
            <circle cx="28" cy="28" r="22" fill="none" stroke="var(--chart-grid)" strokeWidth="5" />
            <circle
              cx="28"
              cy="28"
              r="22"
              fill="none"
              stroke={data.critical_alerts > 0 ? '#f43f5e' : '#10b981'}
              strokeWidth="5"
              strokeLinecap="butt"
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
              全网实时总吞吐
            </span>
            <span className="text-[11px] font-mono text-sky-400">{data.total_interfaces} 接口</span>
          </div>
          <div className="text-2xl font-semibold tracking-tight tabular-nums mt-1.5">
            {data.total_throughput_gbps.toFixed(2)}
            <span className="text-sm font-normal ml-1" style={{ color: 'var(--text-3)' }}>
              Gbps
            </span>
          </div>
          <div className="text-xs font-mono mt-1.5" style={{ color: 'var(--text-3)' }}>
            实时速率汇总
          </div>
        </div>

        <div className="dcim-card p-5 flex flex-col justify-between">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium" style={{ color: 'var(--text-2)' }}>
              总供电负载（IT 实测）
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
              <span>U 位 {uPct}% ({data.used_u}/{data.total_u}U)</span>
              <span>{powerPct}% 电力</span>
            </div>
          </div>
        </div>

        <div className={`dcim-card p-5 flex flex-col justify-between ${data.water_leak_alerts > 0 ? 'siteward-glow-stage border-rose-500/60' : ''}`}>
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium" style={{ color: 'var(--text-2)' }}>
              动环温湿度 & 水浸
            </span>
            <StatusBadge
              status={data.water_leak_alerts > 0 ? 'critical' : 'online'}
              label={data.water_leak_alerts > 0 ? `水浸 (${data.water_leak_alerts})` : '干燥安全'}
              pulse={data.water_leak_alerts > 0}
            />
          </div>
          <div className="flex items-baseline gap-3 mt-1.5 tabular-nums">
            <div className="text-2xl font-semibold tracking-tight">
              {(data.avg_temp_c || 23.8).toFixed(1)}
              <span className="text-sm font-normal" style={{ color: 'var(--text-3)' }}>
                °C
              </span>
            </div>
            <div className="text-base font-medium" style={{ color: 'var(--text-2)' }}>
              {(data.avg_humi_pct || 47.5).toFixed(0)}
              <span className="text-xs" style={{ color: 'var(--text-3)' }}>
                %RH
              </span>
            </div>
          </div>
          <div className="text-xs font-mono mt-1.5" style={{ color: 'var(--text-3)' }}>
            {data.collector_online}/{data.collector_total} 采集器 · {data.cluster_healthy}/{data.cluster_total} 节点
          </div>
        </div>
      </div>

      {/* Row 2: Site Matrix (8 cols) + Live Alarm Feed (4 cols) */}
      <div className="grid grid-cols-1 xl:grid-cols-12 gap-5">
        <div className="xl:col-span-8 space-y-3">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold">各机房态势 ({sortedRooms.length})</h2>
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
              const temp = rm.avg_temp_c ?? 23.5
              const pwr = rm.total_power_kw ?? 8.2
              const st = (rm.alert_count ?? 0) > 0 ? 'critical' : temp > 27 ? 'warning' : 'online'
              return (
                <button
                  key={rm.id}
                  onClick={() => onSelectRoom(rm.id)}
                  className="dcim-card p-4 text-left transition cursor-pointer hover:border-indigo-500/50 group"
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
                        机柜/设备
                      </div>
                      <div className="mt-0.5">
                        {rm.rack_count}柜·{rm.device_count}台
                      </div>
                    </div>
                    <div>
                      <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                        温度
                      </div>
                      <div className={`mt-0.5 ${temp > 27 ? 'text-amber-500' : 'text-emerald-500'}`}>{temp.toFixed(1)}°C</div>
                    </div>
                    <div>
                      <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                        功耗
                      </div>
                      <div className="mt-0.5">{pwr.toFixed(1)}kW</div>
                    </div>
                  </div>
                </button>
              )
            })}
          </div>
        </div>

        {/* Right 4 Cols: Live Event Stream -> Click opens right-hand Device Inspector */}
        <div className="xl:col-span-4 dcim-card p-5 flex flex-col justify-between gap-3">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold">实时波动与告警流</h2>
            <button onClick={onOpenAlarms} className="text-xs cursor-pointer hover:underline" style={{ color: 'var(--accent-2)' }}>
              全部 ({data.active_alerts}) →
            </button>
          </div>
          <div className="space-y-2 overflow-y-auto max-h-[290px] text-xs">
            {data.recent_events.slice(0, 8).map((ev) => (
              <button
                key={ev.id}
                onClick={() => (ev.device_id ? onOpenDevice(ev.device_id) : onOpenAlarms())}
                className="w-full dcim-subcard p-2.5 text-left cursor-pointer hover:border-indigo-500/40 transition space-y-1"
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
          </div>
        </div>
      </div>

      {/* Row 3: Traffic Curve + Precision UPS Gauges */}
      <div className="grid grid-cols-1 xl:grid-cols-12 gap-5">
        <div className="xl:col-span-7 dcim-card p-6 flex flex-col justify-between gap-3">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold">汇聚流量与异常监测</h2>
          </div>
          <EChartsAreaChart series={data.traffic_series} events={data.recent_events} height={210} isDark={isDark} />
        </div>

        <div className="xl:col-span-5 dcim-card p-6 flex flex-col justify-between gap-4">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold">UPS 精密仪表</h2>
            <button onClick={onOpenClusterView} className="sw-btn-ghost py-1 px-2.5 font-mono">
              {data.cluster_healthy}/{data.cluster_total} 节点
            </button>
          </div>
          <div className="grid grid-cols-2 gap-4">
            <RadialGauge value={data.avg_ups_load_pct || 42} label="UPS 负载" sublabel="输出负载率" color="#6366f1" />
            <RadialGauge
              value={data.avg_ups_battery_pct || 100}
              label="UPS 电池电量"
              sublabel={data.avg_ups_battery_pct > 0 && data.avg_ups_battery_pct < 95 ? '电池放电中!' : '市电正常在线'}
              color={data.avg_ups_battery_pct > 0 && data.avg_ups_battery_pct < 95 ? '#f43f5e' : '#10b981'}
            />
          </div>
        </div>
      </div>
    </div>
  )
}
