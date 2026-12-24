import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { ArrowRight, CheckCircle2, ClipboardCheck, Download, Rocket, Server, X } from 'lucide-react'
import { api } from '../../api/client'

interface Props {
  roomCount: number
  approvedChecklistCount: number
  inspectionCount: number
  canWrite: boolean
  canApprove: boolean
  onOpenRooms: () => void
  onOpenInspections: () => void
}

export function QuickStartOnboardingCard({
  roomCount,
  approvedChecklistCount,
  inspectionCount,
  canWrite,
  canApprove,
  onOpenRooms,
  onOpenInspections,
}: Props) {
  const qc = useQueryClient()
  const [dismissed, setDismissed] = useState(false)
  const [showRoomForm, setShowRoomForm] = useState(false)
  const [roomCode, setRoomCode] = useState('ROOM-HQ-01')
  const [roomName, setRoomName] = useState('总部核心机房')
  const [roomCity, setRoomCity] = useState('上海')
  const [notice, setNotice] = useState('')
  const [errMsg, setErrMsg] = useState('')

  const step1Done = roomCount > 0
  const step2Done = approvedChecklistCount > 0
  const step3Done = inspectionCount > 0
  const completedCount = Number(step1Done) + Number(step2Done) + Number(step3Done)

  const createRoomMut = useMutation({
    mutationFn: () =>
      api.createLocation({
        type: 'room',
        code: roomCode.trim(),
        name: roomName.trim(),
        attrs: roomCity.trim() ? { city: roomCity.trim() } : {},
      }),
    onSuccess: () => {
      setShowRoomForm(false)
      setErrMsg('')
      setNotice(`已创建首个机房「${roomName.trim()}」`)
      void qc.invalidateQueries({ queryKey: ['locations'] })
      void qc.invalidateQueries({ queryKey: ['gov-overview'] })
    },
    onError: (e: Error) => {
      setNotice('')
      setErrMsg(e.message || '创建机房失败')
    },
  })

  const importTplMut = useMutation({
    mutationFn: api.importBuiltinChecklists,
    onSuccess: (res) => {
      setErrMsg('')
      setNotice(
        res.inserted_count > 0
          ? `已一键导入 ${res.inserted_count} 套内置标准验收模板（已自动发布可用）`
          : `4 套内置标准验收模板均已存在（跳过 ${res.skipped_count} 套）`,
      )
      void qc.invalidateQueries({ queryKey: ['gov-checklists'] })
      void qc.invalidateQueries({ queryKey: ['gov-overview'] })
    },
    onError: (e: Error) => {
      setNotice('')
      setErrMsg(e.message || '导入标准模板失败')
    },
  })

  // Auto-hide once both foundational steps (room + approved checklist) are ready or user dismissed
  if (dismissed || (step1Done && step2Done)) {
    return null
  }

  return (
    <section
      aria-label="3 步快速起步引导"
      className="dcim-card p-4 sm:p-5 space-y-4 border-sky-500/35"
      style={{ background: 'linear-gradient(135deg, rgba(14,165,233,0.08), rgba(16,185,129,0.04))' }}
    >
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex items-start gap-2.5 min-w-0">
          <span className="p-2 border border-sky-500/35 bg-sky-500/15 text-sky-400 shrink-0">
            <Rocket size={15} />
          </span>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-sm font-semibold">欢迎使用 SiteWard · 3 步快速起步</h2>
              <span className="px-2 py-0.5 text-[10px] font-mono border border-sky-500/35 bg-sky-500/10 text-sky-400">
                已完成 {completedCount} / 3 步
              </span>
            </div>
            <p className="text-xs mt-0.5 leading-relaxed" style={{ color: 'var(--text-2)' }}>
              当前为干净生产环境（未自动写入演示数据）。按下方 3 步操作，5 分钟内即可跑通多城市职场治理与机房 DCIM 闭环。
            </p>
          </div>
        </div>
        <button
          type="button"
          onClick={() => setDismissed(true)}
          className="sw-btn-ghost py-1 px-2 text-[11px] inline-flex items-center gap-1"
          title="本次会话暂不显示"
        >
          <X size={12} />
          <span>暂不显示</span>
        </button>
      </div>

      {(notice || errMsg) && (
        <div
          className={`px-3 py-2 text-xs font-mono border ${
            errMsg
              ? 'border-rose-500/40 bg-rose-500/10 text-rose-400'
              : 'border-emerald-500/40 bg-emerald-500/10 text-emerald-400'
          }`}
        >
          {errMsg || notice}
        </div>
      )}

      <div className="grid grid-cols-1 md:grid-cols-3 gap-3 text-xs">
        {/* Step 1 */}
        <div className="dcim-subcard p-3.5 flex flex-col justify-between gap-3">
          <div className="space-y-1.5">
            <div className="flex items-center justify-between gap-2">
              <span className="inline-flex items-center gap-1.5 font-semibold">
                {step1Done ? (
                  <CheckCircle2 size={14} className="text-emerald-400 shrink-0" />
                ) : (
                  <span className="w-4 h-4 rounded-full border border-sky-400 text-sky-400 text-[10px] font-mono inline-flex items-center justify-center shrink-0">
                    1
                  </span>
                )}
                <span>创建首个职场与机房</span>
              </span>
              <Server size={13} style={{ color: 'var(--text-3)' }} />
            </div>
            <p className="text-[11px] leading-relaxed" style={{ color: 'var(--text-3)' }}>
              {step1Done
                ? `已录入 ${roomCount} 个机房/职场，可随时继续扩展多城市拓扑。`
                : '录入您的第一个办公职场机房或弱电间，建立物理空间基准。'}
            </p>
          </div>
          {!step1Done && (
            <div className="flex flex-wrap items-center gap-2">
              {canWrite && (
                <button
                  type="button"
                  onClick={() => setShowRoomForm((v) => !v)}
                  className="sw-btn py-1.5 px-2.5 text-[11px]"
                >
                  {showRoomForm ? '收起快速建房' : '快速创建机房'}
                </button>
              )}
              <button type="button" onClick={onOpenRooms} className="sw-btn-ghost py-1.5 px-2.5 text-[11px]">
                前往机房 DCIM
              </button>
            </div>
          )}
        </div>

        {/* Step 2 */}
        <div className="dcim-subcard p-3.5 flex flex-col justify-between gap-3">
          <div className="space-y-1.5">
            <div className="flex items-center justify-between gap-2">
              <span className="inline-flex items-center gap-1.5 font-semibold">
                {step2Done ? (
                  <CheckCircle2 size={14} className="text-emerald-400 shrink-0" />
                ) : (
                  <span className="w-4 h-4 rounded-full border border-sky-400 text-sky-400 text-[10px] font-mono inline-flex items-center justify-center shrink-0">
                    2
                  </span>
                )}
                <span>导入标准验收模板包</span>
              </span>
              <Download size={13} style={{ color: 'var(--text-3)' }} />
            </div>
            <p className="text-[11px] leading-relaxed" style={{ color: 'var(--text-3)' }}>
              {step2Done
                ? `已有 ${approvedChecklistCount} 套已发布验收标准，可直接用于现场飞检。`
                : '一键导入 4 套内置标准（网络专线 / 供电 UPS / 门禁安防 / 综合布线），幂等安全不重复。'}
            </p>
          </div>
          {!step2Done && (
            <div>
              {canApprove ? (
                <button
                  type="button"
                  disabled={importTplMut.isPending}
                  onClick={() => importTplMut.mutate()}
                  className="sw-btn py-1.5 px-2.5 text-[11px] inline-flex items-center gap-1.5"
                >
                  <Download size={12} />
                  <span>{importTplMut.isPending ? '正在导入...' : '一键导入 4 套标准模板'}</span>
                </button>
              ) : (
                <span className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
                  需管理员或复核人权限导入标准模板
                </span>
              )}
            </div>
          )}
        </div>

        {/* Step 3 */}
        <div className="dcim-subcard p-3.5 flex flex-col justify-between gap-3">
          <div className="space-y-1.5">
            <div className="flex items-center justify-between gap-2">
              <span className="inline-flex items-center gap-1.5 font-semibold">
                {step3Done ? (
                  <CheckCircle2 size={14} className="text-emerald-400 shrink-0" />
                ) : (
                  <span className="w-4 h-4 rounded-full border border-sky-400 text-sky-400 text-[10px] font-mono inline-flex items-center justify-center shrink-0">
                    3
                  </span>
                )}
                <span>发起首次现场飞检</span>
              </span>
              <ClipboardCheck size={13} style={{ color: 'var(--text-3)' }} />
            </div>
            <p className="text-[11px] leading-relaxed" style={{ color: 'var(--text-3)' }}>
              {step3Done
                ? `已累计开展 ${inspectionCount} 次现场检查，后续整改与月报将自动汇聚。`
                : '完成前两步后，前往「现场飞检」发起首轮逐项打卡与拍照留证。'}
            </p>
          </div>
          <div>
            <button
              type="button"
              onClick={onOpenInspections}
              className={`${step1Done && step2Done ? 'sw-btn' : 'sw-btn-ghost'} py-1.5 px-2.5 text-[11px] inline-flex items-center gap-1`}
            >
              <span>前往现场飞检</span>
              <ArrowRight size={12} />
            </button>
          </div>
        </div>
      </div>

      {showRoomForm && !step1Done && canWrite && (
        <div className="dcim-subcard p-3.5 space-y-2.5 text-xs">
          <div className="font-semibold">快速创建首个机房 / 职场</div>
          <div className="grid grid-cols-1 sm:grid-cols-4 gap-2.5 items-end">
            <label className="space-y-1">
              <span className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                机房编码
              </span>
              <input
                value={roomCode}
                onChange={(e) => setRoomCode(e.target.value)}
                placeholder="如 ROOM-SH-01"
                className="w-full dcim-card px-2.5 py-1.5 font-mono"
                style={{ color: 'var(--text)' }}
              />
            </label>
            <label className="space-y-1">
              <span className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                机房名称
              </span>
              <input
                value={roomName}
                onChange={(e) => setRoomName(e.target.value)}
                placeholder="如 总部核心机房"
                className="w-full dcim-card px-2.5 py-1.5"
                style={{ color: 'var(--text)' }}
              />
            </label>
            <label className="space-y-1">
              <span className="text-[11px]" style={{ color: 'var(--text-3)' }}>
                所属城市（可选）
              </span>
              <input
                value={roomCity}
                onChange={(e) => setRoomCity(e.target.value)}
                placeholder="如 上海"
                className="w-full dcim-card px-2.5 py-1.5"
                style={{ color: 'var(--text)' }}
              />
            </label>
            <button
              type="button"
              disabled={createRoomMut.isPending || !roomCode.trim() || !roomName.trim()}
              onClick={() => createRoomMut.mutate()}
              className="sw-btn py-1.5 px-3"
            >
              {createRoomMut.isPending ? '创建中...' : '确认创建'}
            </button>
          </div>
        </div>
      )}
    </section>
  )
}
