import { useState } from 'react'
import type { JSONMap } from '../../api/types'

export function EntityAttrsEditor({ attrs, onSave }: { attrs: JSONMap; onSave: (patch: JSONMap) => Promise<void> }) {
  const [draft, setDraft] = useState<string | null>(null)
  const [base, setBase] = useState<JSONMap | null>(null)
  const [saving, setSaving] = useState(false)
  const [message, setMessage] = useState('')
  const save = async () => {
    setSaving(true); setMessage('')
    try {
      const value: unknown = JSON.parse(draft ?? JSON.stringify(attrs))
      if (!value || typeof value !== 'object' || Array.isArray(value)) throw new Error('扩展属性必须是 JSON 对象')
      const patch = { ...value } as JSONMap
      for (const key of Object.keys(base ?? attrs)) if (!(key in patch)) patch[key] = null
      await onSave(patch)
      setDraft(null); setBase(null); setMessage('扩展属性已保存')
    } catch (error) { setMessage(error instanceof Error ? error.message : '保存失败') }
    finally { setSaving(false) }
  }
  return <details className="dcim-subcard p-3 text-xs">
    <summary>编辑扩展属性</summary>
    <p className="py-2">使用 JSON 对象编辑属性，删除键或填写 null 可移除该属性。</p>
    <textarea aria-label="扩展属性 JSON" className="sw-input w-full font-mono" rows={5} value={draft ?? JSON.stringify(attrs, null, 2)}
      disabled={saving} onChange={(event) => { if (base === null) setBase(attrs); setDraft(event.target.value) }}/>
    <button className="sw-btn mt-2" disabled={saving || draft === null} onClick={() => void save()}>保存扩展属性</button>
    {message && <p role="status">{message}</p>}
  </details>
}
