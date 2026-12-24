import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { ArrowUpRight, Cpu, Gauge, RefreshCw, Sparkles, Zap } from 'lucide-react'
import { api, type RackCapacityItem } from '../../api/client'
import { ModalShell } from '../ui/ModalShell'

interface Props {
  activeRoomId?: string
  activeRoomName?: string
  onLocateRack: (roomId: string, rackId: string) => void
  onClose: () => void
}

function riskBadge(level: RackCapacityItem['risk_level']) {
  if (level === 'critical') {
    return (
      <span className="px-1.5 py-0.5 text-[10px] font-medium bg-red-500/15 text-red-400 border border-red-500/30">
        高危满载
      </span>
    )
  }
  if (level === 'warning') {
    return (
      <span className="px-1.5 py-0.5 text-[10px] font-medium bg-amber-500/15 text-amber-400 border border-amber-500/30">
        容量预警
      </span>
    )
  }
  return (
    <span className="px-1.5 py-0.5 text-[10px] font-medium bg-emerald-500/15 text-emerald-400 border border-emerald-500/30">
      健康余量
    </span>
  )
}

export function RackCapacityPlannerModal({
  activeRoomId,
  activeRoomName,
  onLocateRack,
  onClose,
}: Props) {
  const [scopeAllRooms, setScopeAllRooms] = useState(!activeRoomId)
  const roomParam = scopeAllRooms ? undefined : activeRoomId

  const [uHeight, setUHeight] = useState(2)
  const [powerW, setPowerW] = useState(800)
  const [weightKg, setWeightKg] = useState(25)
  const [mountFace, setMountFace] = useState<'front' | 'rear'>('front')
  const [fullDepth, setFullDepth] = useState(true)
  const [queryParams, setQueryParams] = useState({
    u_height: 2,
    power_w: 800,
    weight_kg: 25,
    mount_face: 'front' as 'front' | 'rear',
    full_depth: true,
  })

  const {
    data: summary,
    isLoading: summaryLoading,
    refetch: refetchSummary,
  } = useQuery({
    queryKey: ['capacity-summary', roomParam ?? 'all'],
    queryFn: () => api.capacitySummary(roomParam),
  })

  const {
    data: recData,
    isFetching: recLoading,
    refetch: refetchRec,
  } = useQuery({
    queryKey: ['capacity-recommend', roomParam ?? 'all', queryParams],
    queryFn: () =>
      api.capacityRecommend({
        ...queryParams,
        room_id: roomParam,
      }),
  })

  const runRecommend = () => {
    setQueryParams({
      u_height: Math.max(1, Math.min(48, Number(uHeight) || 1)),
      power_w: Math.max(0, Math.min(50000, Number(powerW) || 0)),
      weight_kg: Math.max(0, Math.min(5000, Number(weightKg) || 0)),
      mount_face: mountFace,
      full_depth: fullDepth,
    })
  }

  return (
    <ModalShell
      title={
        <span className="inline-flex items-center gap-2">
          <Gauge size={15} />
          机柜空间、电力与承重容量规划
        </span>
      }
      subtitle="实时计算前后双面连续空 U 槽位、电力余量、机柜承重及落地设备荷载，提供 Best-Fit 智能推荐"
      maxWidthClass="max-w-4xl"
      onClose={onClose}
    >
      <div className="space-y-4 text-xs">
        {/* Scope switcher */}
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="inline-flex border p-0.5" style={{ background: 'var(--surface)', borderColor: 'var(--border)' }}>
            {activeRoomId && (
              <button
                type="button"
                onClick={() => setScopeAllRooms(false)}
                className={`px-2.5 py-1 text-[11px] cursor-pointer ${
                  !scopeAllRooms ? 'bg-[#1f2430] text-slate-100 font-medium' : 'text-slate-400'
                }`}
              >
                仅当前机房{activeRoomName ? `（${activeRoomName}）` : ''}
              </button>
            )}
            <button
              type="button"
              onClick={() => setScopeAllRooms(true)}
              className={`px-2.5 py-1 text-[11px] cursor-pointer ${
                scopeAllRooms ? 'bg-[#1f2430] text-slate-100 font-medium' : 'text-slate-400'
              }`}
            >
              全管辖机房汇总
            </button>
          </div>
          <button
            type="button"
            onClick={() => {
              void refetchSummary()
              void refetchRec()
            }}
            className="sw-btn-ghost py-1 px-2 text-[11px] inline-flex items-center gap-1"
          >
            <RefreshCw size={12} /> 刷新测算
          </button>
        </div>

        {/* Totals KPI row */}
        {summaryLoading || !summary ? (
          <div className="dcim-subcard p-4 text-center" style={{ color: 'var(--text-3)' }}>
            正在计算空间与电力容量...
          </div>
        ) : (
          <div className="grid grid-cols-2 sm:grid-cols-5 gap-2.5">
            <div className="dcim-subcard p-3">
              <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                机柜总数 / 机房数
              </div>
              <div className="text-lg font-mono font-semibold mt-0.5">
                {summary.totals.rack_count}
                <span className="text-[11px] font-normal ml-1.5" style={{ color: 'var(--text-3)' }}>
                  / {summary.totals.room_count} 机房
                </span>
              </div>
              {(summary.totals.floor_device_count ?? 0) > 0 && (
                <div className="text-[10px] font-mono text-emerald-400">
                  落地/塔式 {summary.totals.floor_device_count} 台 ({Math.round(summary.totals.floor_weight_kg ?? 0)}kg)
                </div>
              )}
            </div>
            <div className="dcim-subcard p-3">
              <div className="text-[11px] inline-flex items-center gap-1" style={{ color: 'var(--text-3)' }}>
                <Cpu size={11} /> U 位利用率
              </div>
              <div className="text-lg font-mono font-semibold mt-0.5">
                {summary.totals.u_utilization_pct.toFixed(1)}%
              </div>
              <div className="text-[10px] font-mono" style={{ color: 'var(--text-3)' }}>
                已用 {summary.totals.used_u}U / 剩余 {summary.totals.free_u}U
              </div>
            </div>
            <div className="dcim-subcard p-3">
              <div className="text-[11px] inline-flex items-center gap-1" style={{ color: 'var(--text-3)' }}>
                <Zap size={11} /> 电力负载率
              </div>
              <div className="text-lg font-mono font-semibold mt-0.5">
                {summary.totals.power_utilization_pct.toFixed(1)}%
              </div>
              <div className="text-[10px] font-mono" style={{ color: 'var(--text-3)' }}>
                {summary.totals.used_power_w}W / {summary.totals.rated_power_w}W
              </div>
            </div>
            <div className="dcim-subcard p-3">
              <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                机柜承重负载率
              </div>
              <div className="text-lg font-mono font-semibold mt-0.5">
                {(
                  summary.totals.weight_utilization_pct ??
                  ((summary.totals.max_load_kg ?? 0) > 0
                    ? ((summary.totals.used_weight_kg ?? 0) / (summary.totals.max_load_kg ?? 1)) * 100
                    : 0)
                ).toFixed(1)}
                %
              </div>
              <div className="text-[10px] font-mono" style={{ color: 'var(--text-3)' }}>
                {Math.round(summary.totals.used_weight_kg ?? 0)}kg / {Math.round(summary.totals.max_load_kg ?? 0)}kg
              </div>
            </div>
            <div className="dcim-subcard p-3">
              <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                容量风险机柜
              </div>
              <div className="text-lg font-mono font-semibold mt-0.5 flex items-baseline gap-2">
                <span className="text-red-400">{summary.totals.critical_racks} 高危</span>
                <span className="text-xs text-amber-400">{summary.totals.warning_racks} 预警</span>
              </div>
            </div>
          </div>
        )}

        {/* Smart Placement Recommender */}
        <div className="dcim-subcard p-3.5 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="font-semibold inline-flex items-center gap-1.5">
              <Sparkles size={13} className="text-amber-400" />
              智能上架槽位推荐 (Best-Fit)
            </div>
            <span className="text-[11px]" style={{ color: 'var(--text-3)' }}>
              按电力均衡、空间余量与抗碎片化自动打分
            </span>
          </div>

          <div className="grid grid-cols-2 sm:grid-cols-6 gap-2 items-end">
            <label className="space-y-1">
              <span className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                设备高度 (U)
              </span>
              <input
                type="number"
                min={1}
                max={48}
                value={uHeight}
                onChange={(e) => setUHeight(Number(e.target.value))}
                className="w-full px-2 py-1.5 border text-xs font-mono"
                style={{ background: 'var(--surface)', borderColor: 'var(--border)' }}
              />
            </label>
            <label className="space-y-1">
              <span className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                额定功耗 (W)
              </span>
              <input
                type="number"
                min={0}
                max={50000}
                step={100}
                value={powerW}
                onChange={(e) => setPowerW(Number(e.target.value))}
                className="w-full px-2 py-1.5 border text-xs font-mono"
                style={{ background: 'var(--surface)', borderColor: 'var(--border)' }}
              />
            </label>
            <label className="space-y-1">
              <span className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                设备重量 (kg)
              </span>
              <input
                type="number"
                min={0}
                max={5000}
                step={5}
                value={weightKg}
                onChange={(e) => setWeightKg(Number(e.target.value))}
                className="w-full px-2 py-1.5 border text-xs font-mono"
                style={{ background: 'var(--surface)', borderColor: 'var(--border)' }}
              />
            </label>
            <label className="space-y-1">
              <span className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                安装面
              </span>
              <select
                value={mountFace}
                onChange={(e) => setMountFace(e.target.value as 'front' | 'rear')}
                className="w-full px-2 py-1.5 border text-xs"
                style={{ background: 'var(--surface)', borderColor: 'var(--border)' }}
              >
                <option value="front">正面安装 (front)</option>
                <option value="rear">背面安装 (rear)</option>
              </select>
            </label>
            <label className="flex items-center gap-1.5 pb-1.5 cursor-pointer select-none">
              <input
                type="checkbox"
                checked={fullDepth}
                onChange={(e) => setFullDepth(e.target.checked)}
              />
              <span>全深占用前后双面</span>
            </label>
            <button
              type="button"
              onClick={runRecommend}
              disabled={recLoading}
              className="sw-btn py-1.5 px-3 text-xs justify-center"
            >
              {recLoading ? '计算中...' : '计算推荐方案'}
            </button>
          </div>

          {recData && (
            <div className="space-y-2">
              <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                共匹配 <span className="font-mono text-slate-200">{recData.matched_count}</span> 个可用机柜
                {recData.recommendations.length > 0 ? '，展示综合评分 Top 方案：' : '（当前条件下无满足连续 U 位与电力预算的机柜）'}
              </div>
              {recData.recommendations.length > 0 && (
                <div className="space-y-1.5 max-h-48 overflow-y-auto pr-1">
                  {recData.recommendations.map((rec, idx) => (
                    <div
                      key={`${rec.rack_id}-${rec.suggested_start_u}`}
                      className="flex flex-wrap items-center justify-between gap-2 p-2.5 border"
                      style={{ background: 'var(--surface)', borderColor: 'var(--border)' }}
                    >
                      <div className="min-w-0 space-y-0.5">
                        <div className="flex items-center gap-2 flex-wrap">
                          <span className="font-mono text-[10px] px-1.5 py-0.5 bg-sky-500/15 text-sky-300 border border-sky-500/30">
                            #{idx + 1} · {rec.score}分
                          </span>
                          <span className="font-semibold">
                            {rec.room_name} / {rec.rack_code}（{rec.rack_name}）
                          </span>
                          <span className="font-mono text-emerald-400">
                            建议 U{rec.suggested_start_u}
                            {rec.suggested_end_u > rec.suggested_start_u ? `~U${rec.suggested_end_u}` : ''}
                          </span>
                        </div>
                        <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                          {rec.reason}，余电 {rec.remaining_power_after_w}W
                          {typeof rec.remaining_weight_after_kg === 'number'
                            ? `，余重 ${Math.round(rec.remaining_weight_after_kg)}kg`
                            : ''}
                        </div>
                      </div>
                      <button
                        type="button"
                        onClick={() => {
                          onLocateRack(rec.room_id, rec.rack_id)
                          onClose()
                        }}
                        className="sw-btn-ghost py-1 px-2 text-[11px] inline-flex items-center gap-1 shrink-0"
                      >
                        定位机柜 <ArrowUpRight size={12} />
                      </button>
                    </div>
                  ))}
                </div>
              )}
            </div>
          )}
        </div>

        {/* Rack Capacity Breakdown Table */}
        {summary && (
          <div className="space-y-1.5">
            <div className="font-semibold">机柜容量负载明细（按电力 / U 位负载降序）</div>
            <div className="border overflow-x-auto max-h-60 overflow-y-auto" style={{ borderColor: 'var(--border)' }}>
              <table className="w-full text-left border-collapse text-[11px]">
                <thead>
                  <tr className="border-b" style={{ background: 'var(--surface)', borderColor: 'var(--border)' }}>
                    <th className="py-2 px-2.5">机柜 / 机房</th>
                    <th className="py-2 px-2">U 位占用</th>
                    <th className="py-2 px-2">最大连续空 U</th>
                    <th className="py-2 px-2">电力负载</th>
                    <th className="py-2 px-2">承重负载</th>
                    <th className="py-2 px-2">状态</th>
                    <th className="py-2 px-2 text-right">操作</th>
                  </tr>
                </thead>
                <tbody>
                  {summary.racks.length === 0 ? (
                    <tr>
                      <td colSpan={7} className="py-5 text-center" style={{ color: 'var(--text-3)' }}>
                        当前范围内暂无机柜数据
                      </td>
                    </tr>
                  ) : (
                    summary.racks.map((rk) => (
                      <tr key={rk.rack_id} className="border-b last:border-b-0" style={{ borderColor: 'var(--border)' }}>
                        <td className="py-2 px-2.5">
                          <div className="font-medium">
                            {rk.rack_code} · {rk.rack_name}
                          </div>
                          <div className="text-[10px]" style={{ color: 'var(--text-3)' }}>
                            {rk.room_name} · {rk.device_count} 台设备
                          </div>
                        </td>
                        <td className="py-2 px-2 font-mono">
                          {rk.used_u}/{rk.u_height}U ({rk.u_utilization_pct.toFixed(1)}%)
                        </td>
                        <td className="py-2 px-2 font-mono">
                          全深 {rk.max_contiguous_free_u}U
                          <div className="text-[10px]" style={{ color: 'var(--text-3)' }}>
                            前 {rk.front_max_contiguous_u}U / 后 {rk.rear_max_contiguous_u}U
                          </div>
                        </td>
                        <td className="py-2 px-2 font-mono">
                          {rk.used_power_w}/{rk.rated_power_w}W ({rk.power_utilization_pct.toFixed(1)}%)
                        </td>
                        <td className="py-2 px-2 font-mono">
                          {Math.round(rk.used_weight_kg ?? 0)}/{Math.round(rk.max_load_kg ?? 1000)}kg (
                          {(rk.weight_utilization_pct ?? 0).toFixed(1)}%)
                        </td>
                        <td className="py-2 px-2">{riskBadge(rk.risk_level)}</td>
                        <td className="py-2 px-2 text-right">
                          <button
                            type="button"
                            onClick={() => {
                              onLocateRack(rk.room_id, rk.rack_id)
                              onClose()
                            }}
                            className="sw-btn-ghost py-0.5 px-2 text-[11px]"
                          >
                            查看立面
                          </button>
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </div>
        )}
      </div>
    </ModalShell>
  )
}
