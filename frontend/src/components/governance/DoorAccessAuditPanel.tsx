import { useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { api } from '../../api/client'
import type { AccessAuditResult } from '../../api/types'

interface Props {
  canWrite: boolean
  targetRoomId: string
  onOpenRectifications: () => void
}

export function DoorAccessAuditPanel({ canWrite, targetRoomId, onOpenRectifications }: Props) {
  const qc = useQueryClient()
  const [badgeText, setBadgeText] = useState('张伟, IT运维\n李强, 行政\n陈明, 外包施工')
  const [departedText, setDepartedText] = useState('陈明\n王五')
  const [auditRes, setAuditRes] = useState<AccessAuditResult | null>(null)

  return (
    <div className="dcim-card p-5 space-y-3 text-xs">
      <div className="font-semibold">门禁权限与离职名单交叉核对</div>
      <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
        <label className="space-y-1">
          <div className="flex items-center justify-between">
            <span style={{ color: 'var(--text-3)' }}>门禁导出名单（每行：姓名, 部门）</span>
            <label className="text-[11px] cursor-pointer hover:underline" style={{ color: 'var(--accent-2)' }}>
              导入 CSV
              <input
                type="file"
                accept=".csv,.txt"
                className="hidden"
                onChange={async (e) => {
                  const f = e.target.files?.[0]
                  if (f) setBadgeText(await f.text())
                }}
              />
            </label>
          </div>
          <textarea
            rows={4}
            value={badgeText}
            onChange={(e) => setBadgeText(e.target.value)}
            className="w-full dcim-subcard p-2.5 font-mono"
            style={{ color: 'var(--text)' }}
          />
        </label>
        <label className="space-y-1">
          <div className="flex items-center justify-between">
            <span style={{ color: 'var(--text-3)' }}>离职 / 转岗名单（每行一人）</span>
            <label className="text-[11px] cursor-pointer hover:underline" style={{ color: 'var(--accent-2)' }}>
              导入 CSV
              <input
                type="file"
                accept=".csv,.txt"
                className="hidden"
                onChange={async (e) => {
                  const f = e.target.files?.[0]
                  if (f) setDepartedText(await f.text())
                }}
              />
            </label>
          </div>
          <textarea
            rows={4}
            value={departedText}
            onChange={(e) => setDepartedText(e.target.value)}
            className="w-full dcim-subcard p-2.5 font-mono"
            style={{ color: 'var(--text)' }}
          />
        </label>
      </div>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <button onClick={async () => setAuditRes(await api.accessAudit(badgeText, departedText))} className="sw-btn">
          交叉比对
        </button>
        {auditRes && (
          <span className={`font-mono ${auditRes.violation_count > 0 ? 'text-rose-500 font-semibold' : 'text-emerald-500'}`}>
            核对 {auditRes.total_badge_holders} 人 · 异常 {auditRes.violation_count} 人
          </span>
        )}
      </div>
      {auditRes && auditRes.violations.length > 0 && (
        <div className="space-y-1.5">
          {auditRes.violations.map((v, idx) => (
            <div key={idx} className="px-3 py-2 border border-rose-500/40 bg-rose-500/12 text-rose-400 flex justify-between font-mono">
              <span>
                ◆ {v.badge_holder} ({v.department || '未知部门'})
              </span>
              <span>{v.reason}</span>
            </div>
          ))}
          {canWrite && (
            <button
              onClick={async () => {
                if (!targetRoomId) return
                await api.createRectification({
                  location_id: targetRoomId,
                  title: `门禁权限未及时回收（${auditRes.violations.length} 人）`,
                  description: auditRes.violations.map((v) => `${v.badge_holder}(${v.department})`).join('、'),
                  impact_scope: '弱电间物理门禁安全',
                  risk_level: 'high',
                  owner_name: '行政/安防负责人',
                  due_date: new Date(Date.now() + 3 * 86400_000).toISOString().slice(0, 10),
                  verify_criteria: '删除异常人员门禁卡权限并导出新名单复核',
                })
                void qc.invalidateQueries({ queryKey: ['gov-rectifications'] })
                onOpenRectifications()
              }}
              className="sw-btn border-rose-500/45 text-rose-400"
            >
              生成门禁清理整改单 →
            </button>
          )}
        </div>
      )}
    </div>
  )
}
