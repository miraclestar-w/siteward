import { useRef, useState } from 'react'
import { ArrowDown, ArrowUp, Copy, Plus, Trash2, Upload } from 'lucide-react'
import type { ChecklistItemSpec, ChecklistTemplate } from '../../api/types'
import { missingCriteria, type ChecklistDraft } from '../../features/inspection/acceptanceDrafts'
import { ModalShell } from '../ui/ModalShell'

interface Props {
  initial?: ChecklistDraft | null
  saving: boolean
  error?: string
  onClose: () => void
  onSave: (payload: {
    id?: string
    code: string
    name: string
    category: ChecklistTemplate['category']
    description: string
    items: ChecklistItemSpec[]
  }) => void
}

function emptyItem(index: number, category: ChecklistTemplate['category']): ChecklistItemSpec {
  return {
    key: String(index + 1).padStart(2, '0'),
    category,
    title: '',
    target: '',
    method: '',
    pass_criteria: '',
    require_photo: true,
    metric_unit: '',
  }
}

export function ChecklistEditorModal({ initial, saving, error, onClose, onSave }: Props) {
  const isEdit = Boolean(initial?.id)
  const fileRef = useRef<HTMLInputElement | null>(null)
  const [code, setCode] = useState(initial?.code ?? '')
  const [name, setName] = useState(initial?.name ?? '')
  const [category, setCategory] = useState<ChecklistTemplate['category']>(initial?.category ?? 'network')
  const [description, setDescription] = useState(initial?.description ?? '')
  const [items, setItems] = useState<ChecklistItemSpec[]>(() =>
    initial?.items && initial.items.length > 0 ? initial.items.map((it) => ({ ...it })) : [emptyItem(0, initial?.category ?? 'network')],
  )
  const [localError, setLocalError] = useState('')

  const updateItem = (idx: number, patch: Partial<ChecklistItemSpec>) => {
    setItems((prev) => prev.map((it, i) => (i === idx ? { ...it, ...patch } : it)))
  }

  const addItem = () => {
    setItems((prev) => [...prev, emptyItem(prev.length, category)])
  }

  const duplicateItem = (idx: number) => {
    setItems((prev) => {
      const target = prev[idx]
      const next = [...prev]
      next.splice(idx + 1, 0, {
        ...target,
        key: String(prev.length + 1).padStart(2, '0'),
      })
      return next
    })
  }

  const removeItem = (idx: number) => {
    setItems((prev) => (prev.length <= 1 ? prev : prev.filter((_, i) => i !== idx)))
  }

  const moveItem = (idx: number, delta: -1 | 1) => {
    setItems((prev) => {
      const nextIdx = idx + delta
      if (nextIdx < 0 || nextIdx >= prev.length) return prev
      const copy = [...prev]
      const [moved] = copy.splice(idx, 1)
      copy.splice(nextIdx, 0, moved)
      return copy
    })
  }

  const renumberKeys = () => {
    const prefix = category === 'network' ? 'net' : category === 'power' ? 'pwr' : category === 'access' ? 'acc' : category === 'cabling' ? 'cab' : 'chk'
    setItems((prev) => prev.map((it, i) => ({ ...it, key: `${prefix}-${String(i + 1).padStart(2, '0')}` })))
  }

  const handleImportJson = async (file: File) => {
    try {
      const text = await file.text()
      const parsed = JSON.parse(text) as Partial<ChecklistTemplate>
      if (parsed.code && !isEdit) setCode(String(parsed.code))
      if (parsed.name) setName(String(parsed.name))
      if (parsed.category && ['network', 'power', 'access', 'cabling', 'comprehensive'].includes(parsed.category)) {
        setCategory(parsed.category)
      }
      if (typeof parsed.description === 'string') setDescription(parsed.description)
      if (Array.isArray(parsed.items) && parsed.items.length > 0) {
        setItems(
          parsed.items.map((it, i) => ({
            key: String(it.key || String(i + 1).padStart(2, '0')),
            category: String(it.category || parsed.category || category),
            title: String(it.title || ''),
            target: String(it.target || ''),
            method: String(it.method || ''),
            pass_criteria: String(it.pass_criteria || ''),
            require_photo: Boolean(it.require_photo),
            require_criteria: it.require_criteria === true,
            metric_unit: it.metric_unit ? String(it.metric_unit) : '',
          })),
        )
      }
      setLocalError('')
    } catch {
      setLocalError('JSON 解析失败，请上传通过 SiteWard 导出的验收标准 JSON 文件')
    }
  }

  const handleSubmit = () => {
    const trimmedName = name.trim()
    if (!trimmedName) {
      setLocalError('请填写模板名称')
      return
    }
    const validItems = items
      .map((it, i) => ({
        ...it,
        key: it.key.trim() || String(i + 1).padStart(2, '0'),
        category: it.category?.trim() || category,
        title: it.title.trim(),
        target: it.target.trim(),
        method: it.method.trim(),
        pass_criteria: it.pass_criteria.trim(),
        metric_unit: it.metric_unit?.trim() || undefined,
      }))
      .filter((it) => it.title.length > 0)

    if (validItems.length === 0) {
      setLocalError('至少需要填写 1 条有效检查项标题')
      return
    }
    setLocalError('')
    onSave({
      id: initial?.id,
      code: code.trim() || `CHK-${Date.now().toString().slice(-4)}`,
      name: trimmedName,
      category,
      description: description.trim(),
      items: validItems,
    })
  }

  return (
    <ModalShell
      title={isEdit ? `编辑验收标准草稿 · ${initial?.code} v${initial?.version}` : '新建验收标准模板'}
      subtitle={items.some(missingCriteria)
        ? '可先保存草稿。请在通过条件中补齐标记为【待填】的内容，确认业务依据后再发布。'
        : '支持调整条目顺序、设置必拍项目和导入 JSON。保存为草稿后需经评审发布。'}
      onClose={onClose}
      maxWidthClass="max-w-5xl"
    >
      <div className="space-y-4 text-xs">
        {(localError || error) && (
          <div className="p-2.5 border text-rose-400" style={{ borderColor: 'rgba(244,63,94,0.4)', background: 'rgba(244,63,94,0.08)' }}>
            {localError || error}
          </div>
        )}

        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
          <label className="space-y-1">
            <span className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
              模板编号
            </span>
            <input
              value={code}
              onChange={(e) => setCode(e.target.value)}
              placeholder="例如 STD-PWR-02"
              className="w-full dcim-subcard px-3 py-2 font-mono"
              style={{ color: 'var(--text)' }}
            />
          </label>
          <label className="space-y-1">
            <span className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
              模板名称 *
            </span>
            <input
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="例如 弱电间供电与防雷年度验收标准"
              className="w-full dcim-subcard px-3 py-2"
              style={{ color: 'var(--text)' }}
            />
          </label>
          <label className="space-y-1">
            <span className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
              所属分类
            </span>
            <select
              value={category}
              onChange={(e) => setCategory(e.target.value as ChecklistTemplate['category'])}
              className="w-full dcim-subcard px-3 py-2"
              style={{ color: 'var(--text)' }}
            >
              <option value="network">网络专线</option>
              <option value="power">供电 UPS</option>
              <option value="access">门禁安防</option>
              <option value="cabling">综合布线</option>
              <option value="comprehensive">综合巡检</option>
            </select>
          </label>
        </div>

        <label className="block space-y-1">
          <span className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
            适用范围与修订说明
          </span>
          <input
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            placeholder="说明本模板适用的职场类型、巡检周期或相较上一版本的变更点"
            className="w-full dcim-subcard px-3 py-2"
            style={{ color: 'var(--text)' }}
          />
        </label>

        <div className="flex items-center justify-between pt-1">
          <span className="font-semibold">
            检查条目明细 <span className="font-mono font-normal" style={{ color: 'var(--text-3)' }}>({items.length} 条)</span>
          </span>
          <button type="button" onClick={addItem} className="sw-btn-ghost text-xs inline-flex items-center gap-1">
            <Plus size={13} />
            添加检查项
          </button>
        </div>

        <div className="space-y-2.5 max-h-[46vh] overflow-y-auto pr-1">
          {items.map((it, idx) => (
            <div key={idx} className="dcim-subcard p-3 space-y-2.5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <span className="font-mono text-[11px] px-1.5 py-0.5 border" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                    #{idx + 1}
                  </span>
                  <input
                    aria-label={`检查项 ${idx + 1} 项号`}
                    value={it.key}
                    onChange={(e) => updateItem(idx, { key: e.target.value })}
                    placeholder="项号"
                    className="w-24 px-2 py-1 border font-mono text-[11px]"
                    style={{ background: 'var(--bg)', borderColor: 'var(--border)', color: 'var(--text)' }}
                  />
                  <label className="inline-flex items-center gap-1.5 cursor-pointer text-[11px]" style={{ color: 'var(--text-2)' }}>
                    <input
                      type="checkbox"
                      checked={it.require_photo}
                      onChange={(e) => updateItem(idx, { require_photo: e.target.checked })}
                    />
                    <span>📷 必拍照片</span>
                  </label>
                </div>

                <div className="flex items-center gap-1">
                  <button
                    type="button"
                    title="上移"
                    disabled={idx === 0}
                    onClick={() => moveItem(idx, -1)}
                    className="p-1 border disabled:opacity-30 cursor-pointer"
                    style={{ borderColor: 'var(--border)' }}
                  >
                    <ArrowUp size={12} />
                  </button>
                  <button
                    type="button"
                    title="下移"
                    disabled={idx === items.length - 1}
                    onClick={() => moveItem(idx, 1)}
                    className="p-1 border disabled:opacity-30 cursor-pointer"
                    style={{ borderColor: 'var(--border)' }}
                  >
                    <ArrowDown size={12} />
                  </button>
                  <button
                    type="button"
                    title="复制此项"
                    onClick={() => duplicateItem(idx)}
                    className="p-1 border cursor-pointer"
                    style={{ borderColor: 'var(--border)' }}
                  >
                    <Copy size={12} />
                  </button>
                  <button
                    type="button"
                    title="删除此项"
                    disabled={items.length <= 1}
                    onClick={() => removeItem(idx)}
                    className="p-1 border text-rose-400 disabled:opacity-30 cursor-pointer"
                    style={{ borderColor: 'var(--border)' }}
                  >
                    <Trash2 size={12} />
                  </button>
                </div>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-2">
                <input
                  aria-label={`检查项 ${idx + 1} 标题`}
                  value={it.title}
                  onChange={(e) => updateItem(idx, { title: e.target.value })}
                  placeholder="检查项标题 *"
                  className="px-2.5 py-1.5 border lg:col-span-2"
                  style={{ background: 'var(--bg)', borderColor: 'var(--border)', color: 'var(--text)' }}
                />
                <input
                  aria-label={`检查项 ${idx + 1} 对象`}
                  value={it.target}
                  onChange={(e) => updateItem(idx, { target: e.target.value })}
                  placeholder="检查对象（如 精密空调/双专线）"
                  className="px-2.5 py-1.5 border"
                  style={{ background: 'var(--bg)', borderColor: 'var(--border)', color: 'var(--text)' }}
                />
                <textarea rows={2}
                  aria-label={`检查项 ${idx + 1} 方法`}
                  value={it.method}
                  onChange={(e) => updateItem(idx, { method: e.target.value })}
                  placeholder="验证方法"
                  className="px-2.5 py-1.5 border"
                  style={{ background: 'var(--bg)', borderColor: 'var(--border)', color: 'var(--text)' }}
                />
                <input
                  aria-label={`检查项 ${idx + 1} 单位`}
                  value={it.metric_unit || ''}
                  onChange={(e) => updateItem(idx, { metric_unit: e.target.value })}
                  placeholder="读数单位（可选，如 ℃ / %）"
                  className="px-2.5 py-1.5 border font-mono"
                  style={{ background: 'var(--bg)', borderColor: 'var(--border)', color: 'var(--text)' }}
                />
              </div>

              {missingCriteria(it) && <p className="text-amber-500">请补齐本项的通过条件后再发布</p>}
              <textarea rows={2}
                aria-label={`检查项 ${idx + 1} 通过条件`}
                value={it.pass_criteria}
                onChange={(e) => updateItem(idx, { pass_criteria: e.target.value })}
                placeholder="通过条件（例如：冷通道温度 18-27℃，无漏水报警，UPS 负载率 < 70%）"
                className="w-full px-2.5 py-1.5 border"
                style={{ background: 'var(--bg)', borderColor: 'var(--border)', color: 'var(--text)' }}
              />
            </div>
          ))}
        </div>

        <div className="flex flex-wrap items-center justify-between gap-3 pt-3 border-t" style={{ borderColor: 'var(--border)' }}>
          <div className="flex items-center gap-2">
            <input
              ref={fileRef}
              type="file"
              accept=".json,application/json"
              className="hidden"
              onChange={(e) => {
                const f = e.target.files?.[0]
                if (f) void handleImportJson(f)
                e.target.value = ''
              }}
            />
            <button type="button" onClick={() => fileRef.current?.click()} className="sw-btn-ghost text-xs inline-flex items-center gap-1.5">
              <Upload size={13} />
              从 JSON 导入
            </button>
            <button type="button" onClick={renumberKeys} className="sw-btn-ghost text-xs">
              一键重排项号
            </button>
          </div>
          <div className="flex items-center gap-2">
            <button type="button" onClick={onClose} className="sw-btn-ghost text-xs">
              取消
            </button>
            <button type="button" disabled={saving} onClick={handleSubmit} className="sw-btn text-xs px-4">
              {saving ? '保存中...' : isEdit ? '保存草稿修改' : '创建草稿模板'}
            </button>
          </div>
        </div>
      </div>
    </ModalShell>
  )
}
