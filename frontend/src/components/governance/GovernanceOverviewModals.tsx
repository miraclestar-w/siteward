import { Check, Copy, Trash2, X } from 'lucide-react'
import type { GovernanceSnapshot, InspectionPlan } from '../../api/types'

export interface PulseModalPayload {
  title: string
  badge: string
  detail: string
  locationId?: string
  deviceId?: string
}

export function GovernancePulseModal({
  pulse,
  onClose,
  onOpenDevice,
  onOpenRoom,
}: {
  pulse: PulseModalPayload
  onClose: () => void
  onOpenDevice: (deviceId: string) => void
  onOpenRoom: (roomId: string) => void
}) {
  return (
    <div className="fixed inset-0 z-50 bg-black/75 flex items-center justify-center p-4" onClick={onClose}>
      <div className="dcim-card p-5 w-full max-w-md space-y-3 text-xs" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-center justify-between">
          <span className="px-2 py-0.5 border border-sky-500/40 bg-sky-500/12 text-sky-400 font-mono">{pulse.badge}</span>
          <button onClick={onClose} className="sw-btn-ghost p-1"><X size={14} /></button>
        </div>
        <div className="text-sm font-semibold">{pulse.title}</div>
        <div className="font-mono" style={{ color: 'var(--text-3)' }}>{pulse.detail}</div>
        <div className="flex justify-end gap-2 pt-2">
          {pulse.deviceId && (
            <button onClick={() => { onClose(); onOpenDevice(pulse.deviceId!) }} className="sw-btn">
              查看关联设备
            </button>
          )}
          {pulse.locationId && (
            <button onClick={() => { onClose(); onOpenRoom(pulse.locationId!) }} className="sw-btn-ghost">
              进入机房平面图 →
            </button>
          )}
        </div>
      </div>
    </div>
  )
}

export function GovernanceSnapshotModal({
  cityFilter,
  windowDays,
  snapshotTitle,
  snapshotExpireDays,
  copiedId,
  snapshots,
  creating,
  onTitleChange,
  onExpireDaysChange,
  onCreate,
  onCopyUrl,
  onPreview,
  onDelete,
  onClose,
}: {
  cityFilter: string
  windowDays: number
  snapshotTitle: string
  snapshotExpireDays: number
  copiedId: string
  snapshots: GovernanceSnapshot[]
  creating: boolean
  onTitleChange: (v: string) => void
  onExpireDaysChange: (v: number) => void
  onCreate: () => void
  onCopyUrl: (snap: GovernanceSnapshot) => void
  onPreview: (token: string) => void
  onDelete: (id: string) => void
  onClose: () => void
}) {
  return (
    <div className="fixed inset-0 z-50 bg-black/75 flex items-center justify-center p-4" onClick={onClose}>
      <div className="dcim-card p-5 w-full max-w-2xl space-y-4 text-xs max-h-[85vh] overflow-y-auto" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-start justify-between gap-2">
          <div>
            <div className="text-sm font-semibold">治理视图只读快照（Grafana Snapshot）</div>
            <div className="text-[11px] font-mono mt-0.5" style={{ color: 'var(--text-3)' }}>
              将当前筛选条件（城市：{cityFilter === 'all' ? '全部' : cityFilter} / 窗口：{windowDays}天）固化为不可篡改的公开只读链接，便于汇报与审计
            </div>
          </div>
          <button onClick={onClose} className="sw-btn-ghost p-1"><X size={14} /></button>
        </div>

        <div className="dcim-subcard p-3.5 grid grid-cols-1 sm:grid-cols-12 gap-2.5 items-end">
          <div className="sm:col-span-6 space-y-1">
            <label className="text-[11px]" style={{ color: 'var(--text-3)' }}>快照标题</label>
            <input
              value={snapshotTitle}
              onChange={(e) => onTitleChange(e.target.value)}
              placeholder={`${cityFilter === 'all' ? '全国' : cityFilter}弱电间治理周报快照`}
              className="sw-input w-full"
            />
          </div>
          <div className="sm:col-span-3 space-y-1">
            <label className="text-[11px]" style={{ color: 'var(--text-3)' }}>有效期（天）</label>
            <select
              value={snapshotExpireDays}
              onChange={(e) => onExpireDaysChange(Number(e.target.value))}
              className="sw-input w-full"
            >
              <option value={7}>7 天</option>
              <option value={30}>30 天</option>
              <option value={90}>90 天</option>
              <option value={0}>永久有效</option>
            </select>
          </div>
          <div className="sm:col-span-3">
            <button disabled={creating} onClick={onCreate} className="sw-btn w-full py-1.5">
              {creating ? '生成中...' : '生成只读快照'}
            </button>
          </div>
        </div>

        <div className="space-y-2">
          <div className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
            已生成快照 ({snapshots.length})
          </div>
          {snapshots.length === 0 ? (
            <div className="dcim-subcard p-6 text-center" style={{ color: 'var(--text-3)' }}>
              暂无已固化快照，点击上方按钮生成第一份汇报链接
            </div>
          ) : (
            snapshots.map((snap) => (
              <div key={snap.id} className="dcim-subcard px-3 py-2.5 flex flex-wrap items-center justify-between gap-2">
                <div className="min-w-0">
                  <div className="font-semibold truncate">{snap.title}</div>
                  <div className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
                    范围: {snap.scope_city || '全部'} · {snap.window_days}天 · 创建人: {snap.created_by} ·{' '}
                    {new Date(snap.created_at).toLocaleString()}
                  </div>
                </div>
                <div className="flex items-center gap-1.5 shrink-0">
                  <button onClick={() => onCopyUrl(snap)} className="sw-btn-ghost py-1 px-2 inline-flex items-center gap-1">
                    {copiedId === snap.id ? <Check size={12} className="text-emerald-400" /> : <Copy size={12} />}
                    <span>{copiedId === snap.id ? '已复制' : '复制链接'}</span>
                  </button>
                  <button
                    onClick={() => {
                      onClose()
                      onPreview(snap.share_token)
                    }}
                    className="sw-btn py-1 px-2"
                  >
                    预览
                  </button>
                  <button onClick={() => onDelete(snap.id)} className="sw-btn-ghost py-1 px-1.5 text-rose-400" title="删除快照">
                    <Trash2 size={12} />
                  </button>
                </div>
              </div>
            ))
          )}
        </div>
      </div>
    </div>
  )
}

export function GovernancePlanModal({
  latestPlan,
  canWrite,
  defaultTemplateId,
  generating,
  onGenerate,
  onQuickInspect,
  onClose,
}: {
  latestPlan?: InspectionPlan
  canWrite: boolean
  defaultTemplateId?: string
  generating: boolean
  onGenerate: () => void
  onQuickInspect: (locationId: string) => void
  onClose: () => void
}) {
  return (
    <div className="fixed inset-0 z-50 bg-black/75 flex items-center justify-center p-4" onClick={onClose}>
      <div className="dcim-card p-5 w-full max-w-2xl space-y-4 text-xs max-h-[85vh] overflow-y-auto" onClick={(e) => e.stopPropagation()}>
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div>
            <div className="text-sm font-semibold">月度飞检抽查计划（可审计随机种子）</div>
            <div className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
              先纳入必检（逾期/新改造/近期故障/单线），再从候选池按确定性随机种子抽样补足覆盖率
            </div>
          </div>
          <div className="flex items-center gap-2">
            {canWrite && (
              <button disabled={generating} onClick={onGenerate} className="sw-btn py-1 px-2.5">
                {generating ? '生成中...' : '重新抽签生成'}
              </button>
            )}
            <button onClick={onClose} className="sw-btn-ghost p-1"><X size={14} /></button>
          </div>
        </div>

        {latestPlan ? (
          <div className="space-y-3">
            <div className="dcim-subcard p-3 font-mono flex flex-wrap gap-4 text-[11px]">
              <span>计划单号: {latestPlan.code}</span>
              <span>月份: {latestPlan.month}</span>
              <span>目标覆盖: {latestPlan.target_coverage_pct}%</span>
              <span className="text-sky-400">随机种子: #{latestPlan.random_seed}</span>
            </div>
            <div className="space-y-1.5">
              {(latestPlan.items ?? []).map((it) => (
                <div key={it.id} className="dcim-subcard px-3 py-2 flex items-center justify-between gap-2">
                  <div>
                    <span className="font-semibold">{it.site_name}</span>
                    <span className="ml-2 font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                      风险 {it.risk_score} 分 · 原因: {it.selection_reason}
                    </span>
                  </div>
                  {canWrite && defaultTemplateId && (
                    <button
                      onClick={() => { onClose(); onQuickInspect(it.location_id) }}
                      className="sw-btn-ghost py-1 px-2"
                    >
                      执行飞检
                    </button>
                  )}
                </div>
              ))}
            </div>
          </div>
        ) : (
          <div className="dcim-subcard p-6 text-center" style={{ color: 'var(--text-3)' }}>
            暂未生成月度抽样计划
          </div>
        )}
      </div>
    </div>
  )
}
