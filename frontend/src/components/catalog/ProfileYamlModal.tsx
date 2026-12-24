import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { AlertTriangle, CheckCircle2, Eye, FileUp } from 'lucide-react'
import { ApiHttpError, api } from '../../api/client'
import type { DeviceProfile, ProfileUConflict } from '../../api/types'
import { DEVICE_CATEGORY_GROUPS, categoryMeta } from '../rack/DeviceCategoryIcon'
import { ModalShell } from '../ui/ModalShell'
import { DynamicFaceplateSVG } from './DynamicFaceplateSVG'

const NETBOX_SAMPLE = `manufacturer: Cisco
model: Catalyst 9200L-24P-4X
slug: cisco-c9200l-24p-4x
u_height: 1
is_full_depth: false
weight: 4.35
weight_unit: kg
airflow: front-to-rear
power-ports:
  - name: PSU-1
    maximum_draw: 600
interfaces:
  - name: GigabitEthernet1/0/1
    type: 1000base-t
  - name: GigabitEthernet1/0/2
    type: 1000base-t
  - name: TenGigabitEthernet1/1/1
    type: 10gbase-x-sfpp
  - name: TenGigabitEthernet1/1/2
    type: 10gbase-x-sfpp
`

export function ProfileYamlModal({
  isAdmin,
  onClose,
}: {
  isAdmin: boolean
  onClose: () => void
}) {
  const qc = useQueryClient()
  const [mode, setMode] = useState<'netbox' | 'siteward'>(isAdmin ? 'netbox' : 'siteward')
  const [yamlText, setYamlText] = useState('')
  const [category, setCategory] = useState('switch')
  const [previewProfile, setPreviewProfile] = useState<DeviceProfile | null>(null)
  const [errorMsg, setErrorMsg] = useState('')
  const [conflicts, setConflicts] = useState<ProfileUConflict[]>([])
  const [successMsg, setSuccessMsg] = useState('')

  const handleError = (err: unknown) => {
    setSuccessMsg('')
    if (err instanceof ApiHttpError) {
      setErrorMsg(err.message)
      if (err.status === 409 && Array.isArray(err.payload?.conflicts)) {
        setConflicts(err.payload.conflicts)
      } else {
        setConflicts([])
      }
    } else if (err instanceof Error) {
      setErrorMsg(err.message)
      setConflicts([])
    } else {
      setErrorMsg('操作失败')
    }
  }

  const previewMut = useMutation({
    mutationFn: () =>
      mode === 'netbox'
        ? api.importNetBoxProfile(yamlText, category, true)
        : api.importProfileYaml(yamlText, true),
    onSuccess: (res) => {
      setErrorMsg('')
      setConflicts([])
      setPreviewProfile(res.profile)
    },
    onError: handleError,
  })

  const importMut = useMutation({
    mutationFn: () =>
      mode === 'netbox'
        ? api.importNetBoxProfile(yamlText, category, false)
        : api.importProfileYaml(yamlText, false),
    onSuccess: (res) => {
      setErrorMsg('')
      setConflicts([])
      setPreviewProfile(res.profile)
      setSuccessMsg(`已${res.created ? '新增' : '更新'}设备型号：${res.profile.vendor} ${res.profile.model} (${res.slug})`)
      void qc.invalidateQueries({ queryKey: ['profiles'] })
    },
    onError: handleError,
  })

  const totalPreviewPorts = (previewProfile?.port_layout || []).reduce((acc, g) => acc + g.count, 0)

  return (
    <ModalShell
      onClose={onClose}
      title="导入设备型号 YAML"
      subtitle="支持 NetBox devicetype-library 社区标准 YAML 精准解析，以及 SiteWard 原生型号 YAML 团队共享导入"
      maxWidthClass="max-w-3xl"
    >
      <div className="space-y-4 text-xs">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-1.5">
            {isAdmin && (
              <button
                type="button"
                onClick={() => {
                  setMode('netbox')
                  setPreviewProfile(null)
                  setErrorMsg('')
                }}
                className={`sw-tab px-3 py-1.5 ${mode === 'netbox' ? 'sw-tab-active' : ''}`}
              >
                NetBox DeviceType YAML
              </button>
            )}
            <button
              type="button"
              onClick={() => {
                setMode('siteward')
                setPreviewProfile(null)
                setErrorMsg('')
              }}
              className={`sw-tab px-3 py-1.5 ${mode === 'siteward' ? 'sw-tab-active' : ''}`}
            >
              SiteWard 型号 YAML
            </button>
          </div>

          {mode === 'netbox' && (
            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={() => setYamlText(NETBOX_SAMPLE)}
                className="sw-btn-ghost px-2.5 py-1 text-[11px]"
              >
                填入示例
              </button>
              <select
                value={category}
                onChange={(e) => setCategory(e.target.value)}
                className="dcim-subcard px-2.5 py-1 text-xs"
                style={{ color: 'var(--text)' }}
              >
                {DEVICE_CATEGORY_GROUPS.map((grp) => (
                  <optgroup key={grp.group} label={grp.group}>
                    {grp.items.map((it) => (
                      <option key={it.value} value={it.value}>
                        {it.label}
                      </option>
                    ))}
                  </optgroup>
                ))}
              </select>
            </div>
          )}
        </div>

        <textarea
          rows={8}
          value={yamlText}
          onChange={(e) => setYamlText(e.target.value)}
          placeholder={
            mode === 'netbox'
              ? '粘贴 NetBox devicetype-library 的 YAML（自动识别 weight、airflow、power-ports 功耗/路数、interfaces/front-ports 连续端口分组）...'
              : '粘贴从其他 SiteWard 实例导出的标准设备型号 YAML...'
          }
          className="w-full dcim-subcard p-3 font-mono text-[11px]"
          style={{ color: 'var(--text)' }}
        />

        {errorMsg && (
          <div className="p-3 border border-rose-500/40 bg-rose-500/10 text-rose-300 space-y-1.5">
            <div className="flex items-center gap-1.5 font-semibold">
              <AlertTriangle size={13} />
              <span>{errorMsg}</span>
            </div>
            {conflicts.map((c, idx) => (
              <div key={idx} className="font-mono text-[11px]">
                · 机柜 {c.rack_code} U{c.u_position} {c.device_name}：{c.reason}
              </div>
            ))}
          </div>
        )}

        {successMsg && (
          <div className="p-3 border border-emerald-500/40 bg-emerald-500/10 text-emerald-300 flex items-center gap-2">
            <CheckCircle2 size={14} />
            <span>{successMsg}</span>
          </div>
        )}

        {previewProfile && (
          <div className="dcim-subcard p-3.5 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2 text-[11px] font-mono">
              <span className="font-semibold text-sky-400">
                解析预览：{previewProfile.vendor} {previewProfile.model} ({previewProfile.slug})
              </span>
              <span style={{ color: 'var(--text-2)' }}>
                {categoryMeta(previewProfile.category).label} · {previewProfile.u_size}U · {previewProfile.rated_power_w}W ·{' '}
                {previewProfile.weight_kg || 0}kg · {previewProfile.power_inputs || 0}路电源 · {totalPreviewPorts}口
              </span>
            </div>
            <div className="p-2.5 border h-[108px] flex items-center justify-center overflow-hidden" style={{ background: '#070b14', borderColor: 'var(--border)' }}>
              <DynamicFaceplateSVG
                category={previewProfile.category}
                vendor={previewProfile.vendor}
                model={previewProfile.model}
                uSize={previewProfile.u_size}
                formFactor={previewProfile.form_factor}
                portLayout={previewProfile.port_layout}
                powerInputs={previewProfile.power_inputs}
                className="w-full h-full"
              />
            </div>
            {(previewProfile.port_layout || []).length > 0 && (
              <div className="flex flex-wrap gap-1.5 font-mono text-[10px]">
                {previewProfile.port_layout.map((g, i) => (
                  <span key={i} className="px-2 py-0.5 dcim-card" style={{ color: 'var(--text-2)' }}>
                    {g.group}: {g.prefix}
                    {g.start}..{g.start + g.count - 1} ({g.count}×{g.port_category})
                  </span>
                ))}
              </div>
            )}
          </div>
        )}

        <div className="flex items-center justify-end gap-2 pt-2 border-t" style={{ borderColor: 'var(--border)' }}>
          <button type="button" onClick={onClose} className="sw-btn-ghost px-3.5 py-1.5">
            关闭
          </button>
          <button
            type="button"
            disabled={!yamlText.trim() || previewMut.isPending}
            onClick={() => previewMut.mutate()}
            className="sw-btn-ghost px-3.5 py-1.5 inline-flex items-center gap-1.5"
          >
            <Eye size={13} />
            <span>{previewMut.isPending ? '解析中...' : '解析预览'}</span>
          </button>
          <button
            type="button"
            disabled={!yamlText.trim() || importMut.isPending}
            onClick={() => importMut.mutate()}
            className="sw-btn px-4 py-1.5 inline-flex items-center gap-1.5"
          >
            <FileUp size={13} />
            <span>{importMut.isPending ? '入库中...' : '确认入库'}</span>
          </button>
        </div>
      </div>
    </ModalShell>
  )
}
