import { useMemo, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { AlertTriangle, ChevronDown, ChevronRight, ImagePlus, Plus, RefreshCw, Trash2, X } from 'lucide-react'
import { ApiHttpError, api } from '../../api/client'
import type { DeviceFormFactor, DeviceProfile, JSONMap, PortGroupSpec, ProfilePortSyncResult, ProfileUConflict } from '../../api/types'
import { DEVICE_CATEGORY_GROUPS, FORM_FACTOR_OPTIONS, isPassiveCategory } from '../rack/DeviceCategoryIcon'
import { ModalShell } from '../ui/ModalShell'
import { DynamicFaceplateSVG } from './DynamicFaceplateSVG'

const PORT_TEMPLATES: Array<{ label: string; spec: PortGroupSpec }> = [
  {
    label: '+ 24×1G 电口',
    spec: { group: '千兆电口', prefix: 'GE0/0/', start: 1, count: 24, rows: 2, port_category: 'ethernet', speed_mbps: 1000 },
  },
  {
    label: '+ 48×1G 电口',
    spec: { group: '千兆电口', prefix: 'GE0/0/', start: 1, count: 48, rows: 2, port_category: 'ethernet', speed_mbps: 1000 },
  },
  {
    label: '+ 4×10G SFP+',
    spec: { group: '万兆光口', prefix: 'XGE0/0/', start: 1, count: 4, rows: 1, port_category: 'sfp_plus', speed_mbps: 10000 },
  },
  {
    label: '+ 2×25G SFP28',
    spec: { group: '25G上行', prefix: '25GE0/0/', start: 1, count: 2, rows: 1, port_category: 'sfp28', speed_mbps: 25000 },
  },
  {
    label: '+ 24口光纤/配线',
    spec: { group: '配线口', prefix: 'P', start: 1, count: 24, rows: 1, port_category: 'fiber', speed_mbps: 10000 },
  },
  {
    label: '+ 管理口',
    spec: { group: '带外管理', prefix: 'MGMT', start: 0, count: 1, rows: 1, port_category: 'mgmt', speed_mbps: 1000 },
  },
]

const PORT_CATEGORIES = [
  { value: 'ethernet', label: '电口 RJ45' },
  { value: 'sfp', label: '1G SFP' },
  { value: 'sfp_plus', label: '10G SFP+' },
  { value: 'sfp28', label: '25G SFP28' },
  { value: 'qsfp28', label: '100G QSFP28' },
  { value: 'fiber', label: '光纤耦合' },
  { value: 'mgmt', label: '管理口 MGMT' },
  { value: 'console', label: 'Console' },
]

export interface ProfileEditorModalProps {
  profile: DeviceProfile | null // null = create mode
  onClose: () => void
  onSaved?: (saved: DeviceProfile) => void
}

function defaultFormFromProfile(p: DeviceProfile | null) {
  return {
    slug: p?.slug || '',
    category: p?.category || 'switch',
    vendor: p?.vendor || '',
    model: p?.model || '',
    u_size: p?.u_size ?? 1,
    form_factor: (p?.form_factor || ((p?.u_size ?? 1) > 0 ? 'rack' : 'tower')) as DeviceFormFactor,
    is_full_depth: p?.is_full_depth ?? true,
    rated_power_w: p?.rated_power_w ?? 120,
    weight_kg: p?.weight_kg ?? 4.5,
    airflow: p?.airflow || 'front_to_rear',
    power_inputs: p?.power_inputs ?? 1,
    eos_date: p?.eos_date || '',
    eol_date: p?.eol_date || '',
    front_image_url: p?.front_image_url || '',
    rear_image_url: p?.rear_image_url || '',
    port_layout: (p?.port_layout || []).map((g) => ({ ...g })),
    specsText: JSON.stringify(p?.specs || {}, null, 2),
    collectText: JSON.stringify(p?.collect_template || {}, null, 2),
  }
}

export function ProfileEditorModal({ profile, onClose, onSaved }: ProfileEditorModalProps) {
  const qc = useQueryClient()
  const isEdit = Boolean(profile)
  const [form, setForm] = useState(() => defaultFormFromProfile(profile))
  const [advancedOpen, setAdvancedOpen] = useState(false)
  const [errorMsg, setErrorMsg] = useState('')
  const [conflicts, setConflicts] = useState<ProfileUConflict[]>([])
  const [uploadingPhoto, setUploadingPhoto] = useState(false)
  const [savedForSync, setSavedForSync] = useState<DeviceProfile | null>(null)
  const [syncResult, setSyncResult] = useState<ProfilePortSyncResult | null>(null)

  const passive = isPassiveCategory(form.category)
  const totalPorts = useMemo(
    () => form.port_layout.reduce((acc, g) => acc + Math.max(0, Number(g.count) || 0), 0),
    [form.port_layout],
  )

  const portsChanged = useMemo(() => {
    if (!profile) return false
    return JSON.stringify(profile.port_layout || []) !== JSON.stringify(form.port_layout)
  }, [profile, form.port_layout])

  const saveMut = useMutation({
    mutationFn: async () => {
      setErrorMsg('')
      setConflicts([])
      let specsObj: JSONMap
      let collectObj: JSONMap
      try {
        specsObj = form.specsText.trim() ? (JSON.parse(form.specsText) as JSONMap) : {}
      } catch {
        throw new Error('高级参数中的「自定义规格 JSON」格式不合法')
      }
      try {
        collectObj = form.collectText.trim() ? (JSON.parse(form.collectText) as JSONMap) : {}
      } catch {
        throw new Error('高级参数中的「采集模板 JSON」格式不合法')
      }
      const payload: Partial<DeviceProfile> = {
        slug: form.slug.trim(),
        category: form.category,
        vendor: form.vendor.trim(),
        model: form.model.trim(),
        u_size: Number(form.u_size) || 0,
        form_factor: form.form_factor,
        is_full_depth: form.is_full_depth,
        rated_power_w: passive ? 0 : Math.max(0, Number(form.rated_power_w) || 0),
        weight_kg: Math.max(0, Number(form.weight_kg) || 0),
        airflow: (passive ? 'passive' : form.airflow) as DeviceProfile['airflow'],
        power_inputs: passive ? 0 : Math.max(0, Number(form.power_inputs) || 0),
        eos_date: form.eos_date.trim() || null,
        eol_date: form.eol_date.trim() || null,
        front_image_url: form.front_image_url.trim(),
        rear_image_url: form.rear_image_url.trim(),
        port_layout: form.port_layout
          .filter((g) => g.count > 0 && g.prefix.trim())
          .map((g) => ({
            ...g,
            group: g.group.trim() || g.prefix.trim(),
            prefix: g.prefix.trim(),
            start: Number(g.start) || 0,
            count: Math.max(1, Number(g.count) || 1),
            rows: g.rows === 2 ? 2 : 1,
            speed_mbps: Math.max(10, Number(g.speed_mbps) || 1000),
          })),
        specs: specsObj,
        collect_template: collectObj,
      }
      if (isEdit && profile) {
        return api.updateDeviceProfile(profile.id, payload)
      }
      return api.createProfile(payload)
    },
    onSuccess: (saved) => {
      void qc.invalidateQueries({ queryKey: ['profiles'] })
      onSaved?.(saved)
      if (isEdit && portsChanged && (saved.device_count || 0) > 0) {
        setSavedForSync(saved)
      } else {
        onClose()
      }
    },
    onError: (err: unknown) => {
      if (err instanceof ApiHttpError) {
        setErrorMsg(err.message)
        if (err.status === 409 && Array.isArray(err.payload?.conflicts)) {
          setConflicts(err.payload.conflicts)
        }
      } else if (err instanceof Error) {
        setErrorMsg(err.message)
      } else {
        setErrorMsg('保存失败')
      }
    },
  })

  const syncMut = useMutation({
    mutationFn: (id: string) => api.syncProfilePorts(id),
    onSuccess: (res) => {
      setSyncResult(res)
      void qc.invalidateQueries({ queryKey: ['devices'] })
    },
    onError: (e: Error) => setErrorMsg(`增量补口失败：${e.message}`),
  })

  const handleCategoryChange = (nextCat: string) => {
    const nextPassive = isPassiveCategory(nextCat)
    setForm((prev) => ({
      ...prev,
      category: nextCat,
      rated_power_w: nextPassive ? 0 : prev.rated_power_w === 0 ? 120 : prev.rated_power_w,
      power_inputs: nextPassive ? 0 : prev.power_inputs === 0 ? 1 : prev.power_inputs,
      airflow: nextPassive ? 'passive' : prev.airflow === 'passive' ? 'front_to_rear' : prev.airflow,
      is_full_depth: nextPassive ? false : prev.is_full_depth,
    }))
  }

  const handlePhotoUpload = async (file: File) => {
    setUploadingPhoto(true)
    setErrorMsg('')
    try {
      const res = await api.uploadAttachment(file, {
        entity_type: 'device_profile',
        entity_id: profile?.id || undefined,
      })
      setForm((prev) => ({ ...prev, front_image_url: `/api/v1/governance/attachments/${res.id}` }))
    } catch (e) {
      setErrorMsg(`面板图片上传失败：${e instanceof Error ? e.message : String(e)}`)
    } finally {
      setUploadingPhoto(false)
    }
  }

  const updatePortGroup = (idx: number, patch: Partial<PortGroupSpec>) => {
    setForm((prev) => ({
      ...prev,
      port_layout: prev.port_layout.map((g, i) => (i === idx ? { ...g, ...patch } : g)),
    }))
  }

  const removePortGroup = (idx: number) => {
    setForm((prev) => ({
      ...prev,
      port_layout: prev.port_layout.filter((_, i) => i !== idx),
    }))
  }

  return (
    <ModalShell
      onClose={onClose}
      title={isEdit ? `编辑设备型号 · ${profile?.vendor} ${profile?.model}` : '新建设备型号'}
      subtitle={
        isEdit && profile?.source === 'builtin'
          ? '内置标准型号支持在线改写（持久化至数据库，后续版本升级不覆盖，随时可一键恢复出厂默认）'
          : '定义物理规格、端口模板与生命周期参数，实时生成高拟真 SVG 前面板'
      }
      maxWidthClass="max-w-4xl"
    >
      <div className="space-y-4 text-xs">
        {/* Post-save additive port sync prompt */}
        {savedForSync && (
          <div className="dcim-subcard p-4 border-emerald-500/40 space-y-2.5">
            <div className="flex items-center justify-between gap-2">
              <div className="font-semibold text-emerald-400">
                型号已保存！检测到端口模板变更，该型号当前有 {savedForSync.device_count} 台在役设备
              </div>
              <button type="button" onClick={onClose} className="sw-btn-ghost px-2.5 py-1 text-[11px]">
                暂不同步，关闭
              </button>
            </div>
            <p className="text-[11px]" style={{ color: 'var(--text-2)' }}>
              为保护现场跳线和历史监控数据，修改型号端口不会删除已有端口。你可以一键执行「安全增量补口」，仅向在役设备追加新增的缺失端口。
            </p>
            {syncResult ? (
              <div className="font-mono text-[11px] text-emerald-400">
                增量补口完成：检查 {syncResult.devices_checked} 台设备，更新 {syncResult.devices_updated} 台，共安全新增 {syncResult.ports_added} 个端口。
              </div>
            ) : (
              <button
                type="button"
                disabled={syncMut.isPending}
                onClick={() => syncMut.mutate(savedForSync.id)}
                className="sw-btn px-3 py-1.5 inline-flex items-center gap-1.5"
              >
                <RefreshCw size={12} className={syncMut.isPending ? 'animate-spin' : ''} />
                <span>{syncMut.isPending ? '增量补口中...' : '安全增量补口到所有在役设备'}</span>
              </button>
            )}
          </div>
        )}

        {/* Live Parametric Faceplate Preview */}
        <div className="dcim-subcard p-3.5 space-y-2">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="font-semibold" style={{ color: 'var(--text-2)' }}>
              前面板实时预览 ({form.u_size}U · {totalPorts} 端口 · {passive ? '无源 0W' : `${form.rated_power_w}W`})
            </span>
            <div className="flex items-center gap-2">
              <label className="sw-btn-ghost px-2.5 py-1 text-[11px] inline-flex items-center gap-1 cursor-pointer">
                <ImagePlus size={12} />
                <span>{uploadingPhoto ? '上传中...' : '上传实拍面板图'}</span>
                <input
                  type="file"
                  accept="image/png,image/jpeg,image/webp"
                  className="hidden"
                  onChange={(e) => {
                    const f = e.target.files?.[0]
                    if (f) void handlePhotoUpload(f)
                    e.currentTarget.value = ''
                  }}
                />
              </label>
              {form.front_image_url && (
                <button
                  type="button"
                  onClick={() => setForm((prev) => ({ ...prev, front_image_url: '' }))}
                  className="sw-btn-ghost px-2 py-1 text-[11px] text-amber-400"
                >
                  恢复动态 SVG
                </button>
              )}
            </div>
          </div>
          <div
            className="p-3 border rounded-sm flex items-center justify-center h-[120px] overflow-hidden"
            style={{ background: '#070b14', borderColor: 'var(--border)' }}
          >
            <DynamicFaceplateSVG
              category={form.category}
              vendor={form.vendor || 'VENDOR'}
              model={form.model || 'MODEL'}
              uSize={form.u_size}
              formFactor={form.form_factor}
              portLayout={form.port_layout}
              frontImageUrl={form.front_image_url}
              powerInputs={form.power_inputs}
              className="w-full h-full"
            />
          </div>
        </div>

        {/* 409 U-Position Conflict Alert */}
        {conflicts.length > 0 && (
          <div className="p-3.5 border border-rose-500/50 bg-rose-500/10 space-y-2">
            <div className="flex items-center gap-2 text-rose-400 font-semibold">
              <AlertTriangle size={14} />
              <span>物理 U 位碰撞拦截：修改 U 高或深度将导致 {conflicts.length} 台在役设备冲突</span>
            </div>
            <div className="max-h-36 overflow-y-auto space-y-1 font-mono text-[11px]">
              {conflicts.map((c, idx) => (
                <div key={idx} className="flex flex-wrap justify-between gap-2 px-2 py-1 bg-black/30">
                  <span className="text-rose-200">
                    机柜 {c.rack_code} · U{c.u_position} · {c.device_name}
                  </span>
                  <span className="text-rose-300">{c.reason}</span>
                </div>
              ))}
            </div>
            <div className="text-[11px] text-rose-200/80">
              请先在机柜视图调整上述设备的 U 位，或点击「克隆为新型号」独立建档。
            </div>
          </div>
        )}

        {errorMsg && conflicts.length === 0 && (
          <div className="p-2.5 border border-rose-500/40 bg-rose-500/10 text-rose-300 font-mono text-[11px]">
            {errorMsg}
          </div>
        )}

        {/* Section 1: Basic & Physical Specs */}
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
          <label className="space-y-1">
            <span className="block text-[11px]" style={{ color: 'var(--text-3)' }}>
              设备分类 *
            </span>
            <select
              value={form.category}
              onChange={(e) => handleCategoryChange(e.target.value)}
              className="w-full dcim-subcard px-2.5 py-1.5"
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
          </label>

          <label className="space-y-1">
            <span className="block text-[11px]" style={{ color: 'var(--text-3)' }}>
              厂商 *
            </span>
            <input
              value={form.vendor}
              onChange={(e) => setForm((p) => ({ ...p, vendor: e.target.value }))}
              placeholder="如 Huawei / Cisco / 通用"
              className="w-full dcim-subcard px-2.5 py-1.5"
              style={{ color: 'var(--text)' }}
            />
          </label>

          <label className="space-y-1">
            <span className="block text-[11px]" style={{ color: 'var(--text-3)' }}>
              型号名称 *
            </span>
            <input
              value={form.model}
              onChange={(e) => setForm((p) => ({ ...p, model: e.target.value }))}
              placeholder="如 S5735-L48T4X-A1"
              className="w-full dcim-subcard px-2.5 py-1.5"
              style={{ color: 'var(--text)' }}
            />
          </label>

          <label className="space-y-1">
            <span className="block text-[11px]" style={{ color: 'var(--text-3)' }}>
              唯一标识 Slug {isEdit ? '(只读)' : '(留空自动生成)'}
            </span>
            <input
              value={form.slug}
              disabled={isEdit}
              onChange={(e) => setForm((p) => ({ ...p, slug: e.target.value }))}
              placeholder="huawei-s5735-l48t4x"
              className="w-full dcim-subcard px-2.5 py-1.5 font-mono disabled:opacity-60"
              style={{ color: 'var(--text)' }}
            />
          </label>

          <label className="space-y-1">
            <span className="block text-[11px]" style={{ color: 'var(--text-3)' }}>
              安装形态 (机架/塔式/落地柜)
            </span>
            <select
              value={form.form_factor}
              onChange={(e) => {
                const nextFF = e.target.value as DeviceFormFactor
                setForm((p) => ({
                  ...p,
                  form_factor: nextFF,
                  u_size: nextFF === 'rack' ? Math.max(1, p.u_size) : 0,
                }))
              }}
              className="w-full dcim-subcard px-2.5 py-1.5"
              style={{ color: 'var(--text)' }}
            >
              {FORM_FACTOR_OPTIONS.map((opt) => (
                <option key={opt.value} value={opt.value}>
                  {opt.label}
                </option>
              ))}
            </select>
          </label>

          <label className="space-y-1">
            <span className="block text-[11px]" style={{ color: 'var(--text-3)' }}>
              占用高度 (U，0=非机架/0U)
            </span>
            <input
              type="number"
              min={0}
              max={48}
              value={form.u_size}
              onChange={(e) => setForm((p) => ({ ...p, u_size: Number(e.target.value) }))}
              className="w-full dcim-subcard px-2.5 py-1.5 font-mono"
              style={{ color: 'var(--text)' }}
            />
          </label>

          <label className="space-y-1">
            <span className="block text-[11px]" style={{ color: 'var(--text-3)' }}>
              额定功耗 (W){passive ? ' · 无源自动 0W' : ''}
            </span>
            <input
              type="number"
              min={0}
              disabled={passive}
              value={passive ? 0 : form.rated_power_w}
              onChange={(e) => setForm((p) => ({ ...p, rated_power_w: Number(e.target.value) }))}
              className="w-full dcim-subcard px-2.5 py-1.5 font-mono disabled:opacity-50"
              style={{ color: 'var(--text)' }}
            />
          </label>

          <label className="space-y-1">
            <span className="block text-[11px]" style={{ color: 'var(--text-3)' }}>
              重量 (kg)
            </span>
            <input
              type="number"
              min={0}
              step={0.1}
              value={form.weight_kg}
              onChange={(e) => setForm((p) => ({ ...p, weight_kg: Number(e.target.value) }))}
              className="w-full dcim-subcard px-2.5 py-1.5 font-mono"
              style={{ color: 'var(--text)' }}
            />
          </label>

          <label className="space-y-1">
            <span className="block text-[11px]" style={{ color: 'var(--text-3)' }}>
              电源输入路数 (PSU)
            </span>
            <select
              disabled={passive}
              value={passive ? 0 : form.power_inputs}
              onChange={(e) => setForm((p) => ({ ...p, power_inputs: Number(e.target.value) }))}
              className="w-full dcim-subcard px-2.5 py-1.5 disabled:opacity-50"
              style={{ color: 'var(--text)' }}
            >
              <option value={0}>0 路 (无源/免供电)</option>
              <option value={1}>1 路 (单电源)</option>
              <option value={2}>2 路 (双电源冗余)</option>
              <option value={4}>4 路 (2+2 冗余)</option>
            </select>
          </label>

          <label className="space-y-1">
            <span className="block text-[11px]" style={{ color: 'var(--text-3)' }}>
              风道方向
            </span>
            <select
              disabled={passive}
              value={passive ? 'passive' : form.airflow}
              onChange={(e) => setForm((p) => ({ ...p, airflow: e.target.value as 'front_to_rear' | 'rear_to_front' | 'side' | 'passive' }))}
              className="w-full dcim-subcard px-2.5 py-1.5 disabled:opacity-50"
              style={{ color: 'var(--text)' }}
            >
              <option value="front_to_rear">前进后出 (标准冷热通道)</option>
              <option value="rear_to_front">后进前出 (反向风道)</option>
              <option value="side">侧向散热</option>
              <option value="passive">自然无源散热</option>
            </select>
          </label>

          <label className="space-y-1">
            <span className="block text-[11px]" style={{ color: 'var(--text-3)' }}>
              停止销售 EOS
            </span>
            <input
              type="date"
              value={form.eos_date}
              onChange={(e) => setForm((p) => ({ ...p, eos_date: e.target.value }))}
              className="w-full dcim-subcard px-2.5 py-1.5 font-mono"
              style={{ color: 'var(--text)' }}
            />
          </label>

          <label className="space-y-1">
            <span className="block text-[11px]" style={{ color: 'var(--text-3)' }}>
              停止服务 EOL (过保预警)
            </span>
            <input
              type="date"
              value={form.eol_date}
              onChange={(e) => setForm((p) => ({ ...p, eol_date: e.target.value }))}
              className="w-full dcim-subcard px-2.5 py-1.5 font-mono"
              style={{ color: 'var(--text)' }}
            />
          </label>

          <label className="flex items-center gap-2 pt-5 cursor-pointer select-none">
            <input
              type="checkbox"
              checked={form.is_full_depth}
              onChange={(e) => setForm((p) => ({ ...p, is_full_depth: e.target.checked }))}
            />
            <span>满深安装（同时占用机柜前/后面）</span>
          </label>
        </div>

        {/* Section 2: Visual Port Layout Designer */}
        <div className="dcim-subcard p-3.5 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <span className="font-semibold">端口模板设计器</span>
              <span className="ml-2 font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                {form.port_layout.length} 组 · 共 {totalPorts} 个端口
              </span>
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
              {PORT_TEMPLATES.map((tpl) => (
                <button
                  key={tpl.label}
                  type="button"
                  onClick={() =>
                    setForm((prev) => ({
                      ...prev,
                      port_layout: [...prev.port_layout, { ...tpl.spec }],
                    }))
                  }
                  className="sw-btn-ghost px-2 py-0.5 text-[11px]"
                >
                  {tpl.label}
                </button>
              ))}
              <button
                type="button"
                onClick={() =>
                  setForm((prev) => ({
                    ...prev,
                    port_layout: [
                      ...prev.port_layout,
                      { group: '自定义口', prefix: 'Port', start: 1, count: 4, rows: 1, port_category: 'ethernet', speed_mbps: 1000 },
                    ],
                  }))
                }
                className="sw-btn-ghost px-2 py-0.5 text-[11px] inline-flex items-center gap-1 text-sky-400"
              >
                <Plus size={11} />
                <span>空白组</span>
              </button>
            </div>
          </div>

          {form.port_layout.length === 0 ? (
            <div className="text-[11px] py-3 text-center" style={{ color: 'var(--text-3)' }}>
              暂无端口模板（盲板、理线架、托盘、电池包等可留空；网络设备/配线架可点击上方快捷模板一键添加）
            </div>
          ) : (
            <div className="space-y-2">
              {form.port_layout.map((g, idx) => (
                <div
                  key={idx}
                  className="grid grid-cols-2 sm:grid-cols-8 gap-2 items-center p-2 border"
                  style={{ borderColor: 'var(--border)', background: 'rgba(0,0,0,0.2)' }}
                >
                  <input
                    value={g.group}
                    onChange={(e) => updatePortGroup(idx, { group: e.target.value })}
                    placeholder="分组名"
                    className="dcim-card px-2 py-1 text-[11px]"
                    style={{ color: 'var(--text)' }}
                  />
                  <input
                    value={g.prefix}
                    onChange={(e) => updatePortGroup(idx, { prefix: e.target.value })}
                    placeholder="前缀 GE0/0/"
                    className="dcim-card px-2 py-1 text-[11px] font-mono"
                    style={{ color: 'var(--text)' }}
                  />
                  <div className="flex items-center gap-1">
                    <span className="text-[10px]" style={{ color: 'var(--text-3)' }}>
                      起
                    </span>
                    <input
                      type="number"
                      min={0}
                      value={g.start}
                      onChange={(e) => updatePortGroup(idx, { start: Number(e.target.value) })}
                      className="w-full dcim-card px-1.5 py-1 text-[11px] font-mono"
                      style={{ color: 'var(--text)' }}
                    />
                  </div>
                  <div className="flex items-center gap-1">
                    <span className="text-[10px]" style={{ color: 'var(--text-3)' }}>
                      数
                    </span>
                    <input
                      type="number"
                      min={1}
                      max={128}
                      value={g.count}
                      onChange={(e) => updatePortGroup(idx, { count: Number(e.target.value) })}
                      className="w-full dcim-card px-1.5 py-1 text-[11px] font-mono"
                      style={{ color: 'var(--text)' }}
                    />
                  </div>
                  <select
                    value={g.rows}
                    onChange={(e) => updatePortGroup(idx, { rows: Number(e.target.value) })}
                    className="dcim-card px-1.5 py-1 text-[11px]"
                    style={{ color: 'var(--text)' }}
                  >
                    <option value={1}>单排</option>
                    <option value={2}>双排</option>
                  </select>
                  <select
                    value={g.port_category}
                    onChange={(e) => updatePortGroup(idx, { port_category: e.target.value })}
                    className="dcim-card px-1.5 py-1 text-[11px]"
                    style={{ color: 'var(--text)' }}
                  >
                    {PORT_CATEGORIES.map((pc) => (
                      <option key={pc.value} value={pc.value}>
                        {pc.label}
                      </option>
                    ))}
                  </select>
                  <select
                    value={g.speed_mbps}
                    onChange={(e) => updatePortGroup(idx, { speed_mbps: Number(e.target.value) })}
                    className="dcim-card px-1.5 py-1 text-[11px] font-mono"
                    style={{ color: 'var(--text)' }}
                  >
                    <option value={100}>100M</option>
                    <option value={1000}>1G</option>
                    <option value={2500}>2.5G</option>
                    <option value={10000}>10G</option>
                    <option value={25000}>25G</option>
                    <option value={40000}>40G</option>
                    <option value={100000}>100G</option>
                  </select>
                  <div className="flex items-center justify-between gap-1">
                    <span className="font-mono text-[10px] truncate" style={{ color: 'var(--text-3)' }} title={`${g.prefix}${g.start}..${g.prefix}${g.start + Math.max(0, g.count - 1)}`}>
                      {g.prefix}
                      {g.start}..{g.start + Math.max(0, g.count - 1)}
                    </span>
                    <button
                      type="button"
                      aria-label="删除端口组"
                      onClick={() => removePortGroup(idx)}
                      className="p-1 text-rose-400 hover:bg-rose-500/10"
                    >
                      <Trash2 size={12} />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>

        {/* Section 3: Collapsible Advanced JSON (Specs & Collect Template) */}
        <div className="dcim-subcard">
          <button
            type="button"
            onClick={() => setAdvancedOpen((v) => !v)}
            className="w-full px-3.5 py-2.5 flex items-center justify-between text-left"
          >
            <span className="inline-flex items-center gap-1.5 font-medium" style={{ color: 'var(--text-2)' }}>
              {advancedOpen ? <ChevronDown size={13} /> : <ChevronRight size={13} />}
              <span>高级配置（扩展规格 Specs & 可选 SNMP/Modbus 采集模板 JSON）</span>
            </span>
            <span className="text-[10px] font-mono" style={{ color: 'var(--text-3)' }}>
              纯治理场景可忽略
            </span>
          </button>
          {advancedOpen && (
            <div className="px-3.5 pb-3.5 pt-1 border-t grid grid-cols-1 md:grid-cols-2 gap-3" style={{ borderColor: 'var(--border)' }}>
              <label className="space-y-1">
                <span className="block text-[11px]" style={{ color: 'var(--text-3)' }}>
                  扩展规格 Specs (JSON)
                </span>
                <textarea
                  rows={5}
                  value={form.specsText}
                  onChange={(e) => setForm((p) => ({ ...p, specsText: e.target.value }))}
                  className="w-full dcim-card p-2 font-mono text-[11px]"
                  style={{ color: 'var(--text)' }}
                />
              </label>
              <label className="space-y-1">
                <span className="block text-[11px]" style={{ color: 'var(--text-3)' }}>
                  采集模板 collect_template (JSON)
                </span>
                <textarea
                  rows={5}
                  value={form.collectText}
                  onChange={(e) => setForm((p) => ({ ...p, collectText: e.target.value }))}
                  className="w-full dcim-card p-2 font-mono text-[11px]"
                  style={{ color: 'var(--text)' }}
                />
              </label>
              <label className="space-y-1 md:col-span-2">
                <span className="block text-[11px]" style={{ color: 'var(--text-3)' }}>
                  自定义前面板图片 URL（留空自动采用动态 SVG；支持站内附件路径或 HTTPS 图片）
                </span>
                <input
                  value={form.front_image_url}
                  onChange={(e) => setForm((p) => ({ ...p, front_image_url: e.target.value }))}
                  placeholder="/api/v1/governance/attachments/..."
                  className="w-full dcim-card px-2.5 py-1.5 font-mono text-[11px]"
                  style={{ color: 'var(--text)' }}
                />
              </label>
            </div>
          )}
        </div>

        {/* Footer Actions */}
        <div className="flex items-center justify-end gap-2 pt-2 border-t" style={{ borderColor: 'var(--border)' }}>
          <button type="button" onClick={onClose} className="sw-btn-ghost px-4 py-1.5 inline-flex items-center gap-1">
            <X size={13} />
            <span>取消</span>
          </button>
          <button
            type="button"
            disabled={!form.vendor.trim() || !form.model.trim() || saveMut.isPending}
            onClick={() => saveMut.mutate()}
            className="sw-btn px-5 py-1.5"
          >
            {saveMut.isPending ? '保存中...' : isEdit ? '保存更改' : '创建设备型号'}
          </button>
        </div>
      </div>
    </ModalShell>
  )
}
