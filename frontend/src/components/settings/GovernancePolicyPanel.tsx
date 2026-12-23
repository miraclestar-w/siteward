import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Download, PackageCheck, ShieldAlert, Upload } from 'lucide-react'
import { api } from '../../api/client'
import type { ProvisioningBundle } from '../../api/types'

export function GovernancePolicyPanel({ isAdmin }: { isAdmin: boolean }) {
  const qc = useQueryClient()
  const [msg, setMsg] = useState('')
  const [err, setErr] = useState('')

  const { data: policy } = useQuery({
    queryKey: ['gov-escalation-policy'],
    queryFn: api.escalationPolicy,
  })
  const { data: presetsData } = useQuery({
    queryKey: ['gov-provisioning-presets'],
    queryFn: api.provisioningPresets,
  })

  const [enabled, setEnabled] = useState(true)
  const [l1Days, setL1Days] = useState(1)
  const [l2Days, setL2Days] = useState(3)
  const [ccRole, setCcRole] = useState('reviewer')
  const [respectSilence, setRespectSilence] = useState(true)

  useEffect(() => {
    if (!policy) return
    setEnabled(policy.enabled)
    setL1Days(policy.l1_overdue_days)
    setL2Days(policy.l2_overdue_days)
    setCcRole(policy.l2_cc_role || 'reviewer')
    setRespectSilence(policy.respect_maintenance_silence)
  }, [policy])

  const savePolicyMut = useMutation({
    mutationFn: () =>
      api.saveEscalationPolicy({
        enabled,
        l1_overdue_days: l1Days,
        l2_overdue_days: l2Days,
        l2_cc_role: ccRole,
        respect_maintenance_silence: respectSilence,
      }),
    onSuccess: () => {
      setErr('')
      setMsg('整改分级升级与静默路由策略已保存')
      void qc.invalidateQueries({ queryKey: ['gov-escalation-policy'] })
      void qc.invalidateQueries({ queryKey: ['gov-escalations'] })
      void qc.invalidateQueries({ queryKey: ['gov-analytics'] })
    },
    onError: (e: Error) => setErr(e.message),
  })

  const importPresetMut = useMutation({
    mutationFn: (presetId: string) => api.importProvisioning({ preset_id: presetId }),
    onSuccess: (res) => {
      setErr('')
      setMsg(`已套用规则包「${res.pack_name}」：导入 ${res.imported_checklists} 套验收标准模板`)
      void qc.invalidateQueries({ queryKey: ['gov-checklists'] })
      void qc.invalidateQueries({ queryKey: ['gov-escalation-policy'] })
    },
    onError: (e: Error) => setErr(e.message),
  })

  const importBundleMut = useMutation({
    mutationFn: (bundle: ProvisioningBundle) => api.importProvisioning({ bundle }),
    onSuccess: (res) => {
      setErr('')
      setMsg(`已导入声明式规则包「${res.pack_name}」：写入 ${res.imported_checklists} 套模板`)
      void qc.invalidateQueries({ queryKey: ['gov-checklists'] })
      void qc.invalidateQueries({ queryKey: ['gov-escalation-policy'] })
    },
    onError: (e: Error) => setErr(e.message),
  })

  const handleExportJSON = async () => {
    try {
      const bundle = await api.exportProvisioning()
      const blob = new Blob([JSON.stringify(bundle, null, 2)], { type: 'application/json' })
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = `siteward-provisioning-${new Date().toISOString().slice(0, 10)}.json`
      a.click()
      URL.revokeObjectURL(url)
      setMsg('已导出声明式治理规则包 JSON（可用于 GitOps / 新分公司一键初始化）')
    } catch (e) {
      setErr(e instanceof Error ? e.message : '导出失败')
    }
  }

  return (
    <div className="space-y-5 text-xs">
      {msg && <div className="px-3 py-2 border border-emerald-500/40 bg-emerald-500/12 text-emerald-400">{msg}</div>}
      {err && <div className="px-3 py-2 border border-rose-500/40 bg-rose-500/12 text-rose-400">{err}</div>}

      {/* Tiered Escalation & Silence Routing */}
      <div className="dcim-card p-6 space-y-4">
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div>
            <h2 className="text-sm font-semibold flex items-center gap-2">
              <ShieldAlert size={15} className="text-rose-400" />
              <span>整改逾期分级升级与维护静默策略</span>
            </h2>
            <p className="text-[11px] font-mono mt-1" style={{ color: 'var(--text-3)' }}>
              借鉴 Grafana Notification Policies & Silences：按超期天数自动区分 L1 催办与 L2 抄送升级，且维护窗口期间自动抑制催办噪音
            </p>
          </div>
          {policy?.updated_by && (
            <span className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
              最近更新: {policy.updated_by}
            </span>
          )}
        </div>

        <div className="grid grid-cols-1 md:grid-cols-4 gap-3">
          <label className="dcim-subcard p-3 flex items-center justify-between gap-2 cursor-pointer">
            <span>启用自动分级升级</span>
            <input
              type="checkbox"
              checked={enabled}
              disabled={!isAdmin}
              onChange={(e) => setEnabled(e.target.checked)}
            />
          </label>
          <div className="dcim-subcard p-3 space-y-1">
            <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>L1 催办阈值（逾期天数）</div>
            <input
              type="number"
              min={1}
              max={30}
              disabled={!isAdmin}
              value={l1Days}
              onChange={(e) => setL1Days(Math.max(1, Number(e.target.value) || 1))}
              className="sw-input w-full font-mono"
            />
          </div>
          <div className="dcim-subcard p-3 space-y-1">
            <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>L2 升级本部阈值（逾期天数）</div>
            <input
              type="number"
              min={l1Days}
              max={60}
              disabled={!isAdmin}
              value={l2Days}
              onChange={(e) => setL2Days(Math.max(l1Days, Number(e.target.value) || l1Days))}
              className="sw-input w-full font-mono"
            />
          </div>
          <div className="dcim-subcard p-3 space-y-1">
            <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>L2 抄送审批角色</div>
            <select
              disabled={!isAdmin}
              value={ccRole}
              onChange={(e) => setCcRole(e.target.value)}
              className="sw-input w-full"
            >
              <option value="reviewer">本部复核员 (reviewer)</option>
              <option value="admin">系统管理员 (admin)</option>
            </select>
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
          <label className="inline-flex items-center gap-2 cursor-pointer">
            <input
              type="checkbox"
              checked={respectSilence}
              disabled={!isAdmin}
              onChange={(e) => setRespectSilence(e.target.checked)}
            />
            <span>维护窗口期间自动静默该职场整改催办（割接/改造免打扰）</span>
          </label>
          {isAdmin && (
            <button
              disabled={savePolicyMut.isPending}
              onClick={() => savePolicyMut.mutate()}
              className="sw-btn py-1.5 px-4"
            >
              {savePolicyMut.isPending ? '保存中...' : '保存升级策略'}
            </button>
          )}
        </div>
      </div>

      {/* Declarative Provisioning Packs (Governance as Code) */}
      <div className="dcim-card p-6 space-y-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h2 className="text-sm font-semibold flex items-center gap-2">
              <PackageCheck size={15} className="text-sky-400" />
              <span>声明式治理规则包（Governance as Code / Provisioning）</span>
            </h2>
            <p className="text-[11px] font-mono mt-1" style={{ color: 'var(--text-3)' }}>
              像 Grafana Provisioning 一样，将行业弱电间验收标准 + 逾期升级策略打包为 JSON，一键套用或跨分公司复用
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <button onClick={handleExportJSON} className="sw-btn-ghost py-1.5 px-3 inline-flex items-center gap-1.5">
              <Download size={13} />
              <span>导出当前规则包 JSON</span>
            </button>
            {isAdmin && (
              <label className="sw-btn py-1.5 px-3 inline-flex items-center gap-1.5 cursor-pointer">
                <Upload size={13} />
                <span>导入规则包 JSON</span>
                <input
                  type="file"
                  accept=".json,application/json"
                  className="hidden"
                  onChange={async (e) => {
                    const f = e.target.files?.[0]
                    if (!f) return
                    try {
                      const text = await f.text()
                      const parsed = JSON.parse(text) as ProvisioningBundle
                      importBundleMut.mutate(parsed)
                    } catch {
                      setErr('JSON 格式解析失败，请确认是 SiteWard 规则包文件')
                    } finally {
                      e.target.value = ''
                    }
                  }}
                />
              </label>
            )}
          </div>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
          {(presetsData?.items ?? []).map((pack) => (
            <div key={pack.pack_id || pack.pack_name} className="dcim-subcard p-4 flex flex-col justify-between gap-3">
              <div className="space-y-1.5">
                <div className="flex items-center justify-between gap-2">
                  <span className="font-semibold text-sm">{pack.pack_name}</span>
                  {pack.industry && (
                    <span className="px-1.5 py-0.5 text-[10px] font-mono border border-sky-500/35 bg-sky-500/10 text-sky-400">
                      {pack.industry}
                    </span>
                  )}
                </div>
                <p className="text-[11px] leading-relaxed" style={{ color: 'var(--text-2)' }}>
                  {pack.description}
                </p>
                <div className="text-[11px] font-mono pt-1" style={{ color: 'var(--text-3)' }}>
                  包含 {pack.checklists?.length ?? 0} 套检查表 · 策略 L1={pack.escalation_policy?.l1_overdue_days ?? 1}d / L2=
                  {pack.escalation_policy?.l2_overdue_days ?? 3}d
                </div>
              </div>
              {isAdmin && pack.pack_id && (
                <button
                  disabled={importPresetMut.isPending}
                  onClick={() => importPresetMut.mutate(pack.pack_id!)}
                  className="sw-btn-ghost py-1.5 w-full"
                >
                  {importPresetMut.isPending ? '套用中...' : '一键套用此行业规则包'}
                </button>
              )}
            </div>
          ))}
        </div>
      </div>
    </div>
  )
}
