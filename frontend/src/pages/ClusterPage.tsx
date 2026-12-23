import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '../api/client'
import { StatusBadge } from '../components/ui/StatusBadge'

interface Props {
  isAdmin: boolean
  simulatorEnabled: boolean
}

export function ClusterPage({ isAdmin, simulatorEnabled }: Props) {
  const qc = useQueryClient()
  const { data: cluster } = useQuery({
    queryKey: ['cluster'],
    queryFn: api.clusterStatus,
    refetchInterval: 4000,
  })
  const { data: collectorsData } = useQuery({
    queryKey: ['collectors'],
    queryFn: api.collectors,
    refetchInterval: 10000,
  })
  const { data: alertCfg } = useQuery({
    queryKey: ['alert-config'],
    queryFn: api.alertConfig,
  })
  const [webhook, setWebhook] = useState('')
  const [dtEnabled, setDtEnabled] = useState(false)
  const [throttleMin, setThrottleMin] = useState(15)
  const [notifyRecover, setNotifyRecover] = useState(true)
  const [opMsg, setOpMsg] = useState('')

  useEffect(() => {
    if (alertCfg) {
      setWebhook(alertCfg.dingtalk_webhook)
      setDtEnabled(alertCfg.dingtalk_enabled)
      setThrottleMin(alertCfg.throttle_minutes)
      setNotifyRecover(alertCfg.notify_on_recover)
    }
  }, [alertCfg])

  const saveAlertMut = useMutation({
    mutationFn: () =>
      api.saveAlertConfig({
        dingtalk_webhook: webhook,
        dingtalk_enabled: dtEnabled,
        wecom_webhook: alertCfg?.wecom_webhook ?? '',
        wecom_enabled: alertCfg?.wecom_enabled ?? false,
        feishu_webhook: alertCfg?.feishu_webhook ?? '',
        feishu_enabled: alertCfg?.feishu_enabled ?? false,
        throttle_minutes: throttleMin,
        notify_on_recover: notifyRecover,
      }),
    onSuccess: () => {
      setOpMsg('钉钉配置已保存')
      void qc.invalidateQueries({ queryKey: ['alert-config'] })
    },
  })

  const drillMut = useMutation({
    mutationFn: (kind: 'water_leak' | 'link_flap' | 'ups_battery' | 'traffic_spike' | 'reset') => api.triggerDrill(kind),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['overview'] })
      void qc.invalidateQueries({ queryKey: ['events'] })
      void qc.invalidateQueries({ queryKey: ['room-view'] })
      void qc.invalidateQueries({ queryKey: ['device-view'] })
    },
  })

  const nodes = cluster?.nodes ?? []
  const checks = cluster?.peer_checks ?? []
  const leases = cluster?.leases ?? []
  const collectors = collectorsData?.items ?? []

  return (
    <div className="space-y-6">
      {/* Cluster Overview Header */}
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-5">
        <div className="dcim-card p-5">
          <div className="text-xs" style={{ color: 'var(--text-2)' }}>
            主控节点
          </div>
          <div className="text-xl font-semibold font-mono mt-1.5 text-indigo-400">{cluster?.leader_node || '选举中...'}</div>
          <div className="text-xs font-mono mt-1" style={{ color: 'var(--text-3)' }}>
            当前响应: {cluster?.self_node_id}
          </div>
        </div>
        <div className="dcim-card p-5">
          <div className="text-xs" style={{ color: 'var(--text-2)' }}>
            集群仲裁
          </div>
          <div className={`text-xl font-semibold mt-1.5 ${cluster?.quorum_ok ? 'text-emerald-500' : 'text-rose-500'}`}>
            {cluster?.quorum_ok ? '正常' : '异常'}
          </div>
          <div className="text-xs font-mono mt-1" style={{ color: 'var(--text-3)' }}>
            节点 {nodes.filter((n) => n.status === 'healthy').length} / {nodes.length} 在线
          </div>
        </div>
        <div className="dcim-card p-5">
          <div className="text-xs" style={{ color: 'var(--text-2)' }}>
            边缘采集器
          </div>
          <div className="text-xl font-semibold font-mono mt-1.5 text-emerald-500">
            {collectors.filter((c) => c.status === 'online').length} / {collectors.length}
          </div>
          <div className="text-xs font-mono mt-1" style={{ color: 'var(--text-3)' }}>
            双机热备
          </div>
        </div>
      </div>

      {/* Control Plane Nodes */}
      <div className="dcim-card p-6 space-y-4">
        <div className="flex items-center justify-between">
          <h2 className="text-sm font-semibold">服务节点</h2>
        </div>
        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
          {nodes.map((n) => (
            <div key={n.node_id} className="dcim-subcard p-4 space-y-3">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-2">
                  <StatusBadge status={n.status} label={n.node_id} />
                </div>
                <span
                  className={`px-2 py-0.5 border text-[11px] font-mono ${
                    n.role === 'leader' ? 'border-[#3a3c42] bg-[#16161a] text-[#faf8f9]' : 'border-[#222325] text-slate-400'
                  }`}
                >
                  {n.role.toUpperCase()}
                </span>
              </div>
              <div className="text-xs font-mono" style={{ color: 'var(--text-3)' }}>
                {n.advertise_url}
              </div>
              <div className="flex items-center gap-2 text-[11px] font-mono">
                <span className={`px-2 py-0.5 ${n.pg_ok ? 'bg-emerald-500/15 text-emerald-500' : 'bg-rose-500/15 text-rose-500'}`}>
                  PG {n.pg_ok ? 'OK' : 'ERR'}
                </span>
                <span className={`px-2 py-0.5 ${n.vm_ok ? 'bg-emerald-500/15 text-emerald-500' : 'bg-rose-500/15 text-rose-500'}`}>
                  VM {n.vm_ok ? 'OK' : 'ERR'}
                </span>
                <span className={`px-2 py-0.5 ${n.nats_ok ? 'bg-emerald-500/15 text-emerald-500' : 'bg-rose-500/15 text-rose-500'}`}>
                  NATS {n.nats_ok ? 'OK' : 'ERR'}
                </span>
              </div>
              <div className="flex justify-between text-[11px] font-mono pt-2 border-t" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                <span>Goroutines: {n.goroutines}</span>
                <span>Mem: {n.mem_alloc_mb.toFixed(1)} MB</span>
              </div>
            </div>
          ))}
        </div>
      </div>

      {/* Mutual Peer Health-Check Matrix */}
      <div className="grid grid-cols-1 xl:grid-cols-12 gap-6">
        <div className="xl:col-span-7 dcim-card p-6 space-y-4">
          <h2 className="text-sm font-semibold">节点互检</h2>
          {checks.length === 0 ? (
            <div className="dcim-subcard p-5 text-xs text-center" style={{ color: 'var(--text-3)' }}>
              单节点运行中，未配置对端节点
            </div>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-xs text-left">
                <thead>
                  <tr className="border-b font-mono" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                    <th className="py-2 pr-3">探测源节点</th>
                    <th className="py-2 pr-3">目标节点</th>
                    <th className="py-2 pr-3">状态</th>
                    <th className="py-2 pr-3">RTT 延迟</th>
                    <th className="py-2 pr-3">时钟偏差</th>
                    <th className="py-2">连续失败</th>
                  </tr>
                </thead>
                <tbody className="divide-y font-mono tabular-nums" style={{ borderColor: 'var(--border)' }}>
                  {checks.map((c) => (
                    <tr key={`${c.from_node}-${c.to_node}`}>
                      <td className="py-2.5 pr-3">{c.from_node}</td>
                      <td className="py-2.5 pr-3">{c.to_node}</td>
                      <td className="py-2.5 pr-3">
                        <span
                          className={`px-2 py-0.5 text-[11px] ${
                            c.status === 'healthy'
                              ? 'bg-emerald-500/15 text-emerald-500'
                              : c.status === 'degraded'
                                ? 'bg-amber-500/15 text-amber-500'
                                : 'bg-rose-500/15 text-rose-500'
                          }`}
                        >
                          {c.status}
                        </span>
                      </td>
                      <td className="py-2.5 pr-3">{c.rtt_ms.toFixed(2)} ms</td>
                      <td className="py-2.5 pr-3">{c.clock_skew_ms.toFixed(0)} ms</td>
                      <td className="py-2.5">{c.fail_streak}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>

        {/* Leases & HA Edge Collectors */}
        <div className="xl:col-span-5 dcim-card p-6 space-y-4">
          <h2 className="text-sm font-semibold">租约与采集器</h2>
          <div className="space-y-2 text-xs">
            {leases.map((l) => (
              <div key={l.lease_key} className="dcim-subcard p-3 flex items-center justify-between font-mono">
                <div>
                  <div className="font-semibold">{l.lease_key}</div>
                  <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                    Holder: {l.holder_node_id} · Term #{l.term}
                  </div>
                </div>
                <span className="text-emerald-500 text-[11px]">ACTIVE</span>
              </div>
            ))}
          </div>
          <div className="space-y-2 max-h-[240px] overflow-y-auto text-xs">
            {collectors.map((c) => (
              <div key={c.id} className="dcim-subcard px-3 py-2 flex items-center justify-between">
                <div>
                  <div className="font-medium">{c.name}</div>
                  <div className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
                    {c.code} · {c.mode}
                  </div>
                </div>
                <span
                  className={`px-2 py-0.5 border font-mono text-[11px] ${
                    c.ha_role === 'primary' ? 'border-[#3a3c42] bg-[#16161a] text-[#faf8f9]' : 'border-[#222325] text-slate-400'
                  }`}
                >
                  {c.ha_role.toUpperCase()}
                </span>
              </div>
            ))}
          </div>
        </div>
      </div>
      {/* Global DingTalk Routing + Event Archival */}
      {isAdmin && (
        <div className="dcim-card p-4 sm:p-6 space-y-4 text-xs">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-sm font-semibold">通知与历史数据维护</h2>
            {opMsg && <span className="text-emerald-500 font-mono">{opMsg}</span>}
          </div>
          <div className="grid grid-cols-1 md:grid-cols-4 gap-3 items-end">
            <label className="space-y-1 md:col-span-2">
              <span style={{ color: 'var(--text-3)' }}>钉钉机器人 Webhook</span>
              <input
                value={webhook}
                onChange={(e) => setWebhook(e.target.value)}
                placeholder="https://oapi.dingtalk.com/robot/send?access_token=..."
                className="w-full dcim-subcard px-3 py-2 font-mono"
                style={{ color: 'var(--text)' }}
              />
            </label>
            <label className="space-y-1">
              <span style={{ color: 'var(--text-3)' }}>重复通知节流(分钟)</span>
              <input
                type="number"
                value={throttleMin}
                onChange={(e) => setThrottleMin(Number(e.target.value))}
                className="w-full dcim-subcard px-3 py-2 font-mono"
                style={{ color: 'var(--text)' }}
              />
            </label>
            <div className="flex items-center gap-3 pb-1.5">
              <label className="flex items-center gap-1.5 cursor-pointer">
                <input type="checkbox" checked={dtEnabled} onChange={(e) => setDtEnabled(e.target.checked)} />
                <span>启用推送</span>
              </label>
              <label className="flex items-center gap-1.5 cursor-pointer">
                <input type="checkbox" checked={notifyRecover} onChange={(e) => setNotifyRecover(e.target.checked)} />
                <span>恢复通知</span>
              </label>
            </div>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-2 pt-2 border-t" style={{ borderColor: 'var(--border)' }}>
            <div className="flex flex-wrap items-center gap-2">
              <button onClick={() => saveAlertMut.mutate()} className="sw-btn">
                保存通知配置
              </button>
              <button
                onClick={async () => {
                  try {
                    await api.testDingTalk()
                    setOpMsg('测试消息已发送')
                  } catch (e) {
                    setOpMsg(e instanceof Error ? e.message : '发送失败')
                  }
                }}
                className="sw-btn-ghost"
              >
                发送测试消息
              </button>
            </div>
            <button
              onClick={async () => {
                const res = await api.archiveEvents(30)
                setOpMsg(`已归档 ${res.archived_count} 条 30 天前已恢复事件`)
              }}
              className="sw-btn-ghost"
            >
              归档 30 天前历史事件
            </button>
          </div>
        </div>
      )}

      {/* Admin-only Simulator Fault Drill Panel (hidden in prod / non-admin) */}
      {isAdmin && simulatorEnabled && (
        <div className="dcim-card p-6 space-y-3 border-amber-500/30">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-sm font-semibold">故障演练</h2>
            <div className="flex flex-wrap items-center gap-2 text-xs">
              <button onClick={() => drillMut.mutate('water_leak')} className="sw-btn border-rose-500/45 text-rose-400">
                触发水浸告警
              </button>
              <button onClick={() => drillMut.mutate('link_flap')} className="sw-btn border-amber-500/40 text-amber-400">
                触发端口闪断
              </button>
              <button onClick={() => drillMut.mutate('ups_battery')} className="sw-btn border-orange-500/40 text-orange-400">
                触发 UPS 切电池
              </button>
              <button onClick={() => drillMut.mutate('traffic_spike')} className="sw-btn">
                触发流量突增
              </button>
              <button onClick={() => drillMut.mutate('reset')} className="sw-btn-ghost">
                全部恢复正常
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
