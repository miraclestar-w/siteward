import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '../api/client'
import type { ChecklistTemplate } from '../api/types'
import { StatusBadge } from '../components/ui/StatusBadge'

interface Props {
  canApprove: boolean
}

export function ChecklistsPage({ canApprove }: Props) {
  const qc = useQueryClient()
  const { data } = useQuery({ queryKey: ['gov-checklists'], queryFn: api.checklists })

  const [showCreate, setShowCreate] = useState(false)
  const [importNotice, setImportNotice] = useState('')
  const [code, setCode] = useState('')
  const [name, setName] = useState('')
  const [category, setCategory] = useState<ChecklistTemplate['category']>('network')
  const [itemTitle, setItemTitle] = useState('')
  const [itemTarget, setItemTarget] = useState('')
  const [itemMethod, setItemMethod] = useState('')
  const [itemCriteria, setItemCriteria] = useState('')
  const [requirePhoto, setRequirePhoto] = useState(true)

  const createMut = useMutation({
    mutationFn: () =>
      api.createChecklist({
        code: code.trim() || `CHK-${Date.now().toString().slice(-4)}`,
        name: name.trim(),
        category,
        items: [
          {
            key: '01',
            category,
            title: itemTitle.trim(),
            target: itemTarget.trim(),
            method: itemMethod.trim(),
            pass_criteria: itemCriteria.trim(),
            require_photo: requirePhoto,
          },
        ],
      }),
    onSuccess: () => {
      setShowCreate(false)
      setCode('')
      setName('')
      setItemTitle('')
      setItemTarget('')
      setItemMethod('')
      setItemCriteria('')
      void qc.invalidateQueries({ queryKey: ['gov-checklists'] })
    },
  })

  const approveMut = useMutation({
    mutationFn: (id: string) => api.approveChecklist(id),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['gov-checklists'] }),
  })

  const importBuiltinMut = useMutation({
    mutationFn: api.importBuiltinChecklists,
    onSuccess: (res) => {
      setImportNotice(
        res.inserted_count > 0
          ? `已导入 ${res.inserted_count} 套标准模板（跳过 ${res.skipped_count} 套已存在）`
          : `4 套内置标准模板均已存在`,
      )
      void qc.invalidateQueries({ queryKey: ['gov-checklists'] })
      setTimeout(() => setImportNotice(''), 4000)
    },
  })

  return (
    <div className="space-y-5">
      <div className="dcim-card p-5 flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-3">
          <h2 className="text-sm font-semibold">验收标准</h2>
          {importNotice && <span className="text-xs font-mono text-emerald-400">{importNotice}</span>}
        </div>
        <div className="flex flex-wrap items-center gap-2.5">
          <span className="text-xs font-mono" style={{ color: 'var(--text-3)' }}>
            {(data?.items ?? []).length} 套
          </span>
          {canApprove && (
            <>
              <button
                type="button"
                disabled={importBuiltinMut.isPending}
                onClick={() => importBuiltinMut.mutate()}
                className="sw-btn-ghost"
              >
                {importBuiltinMut.isPending ? '导入中...' : '一键导入标准模板包'}
              </button>
              <button onClick={() => setShowCreate(!showCreate)} className="sw-btn">
                + 新建模板
              </button>
            </>
          )}
        </div>
      </div>

      {showCreate && canApprove && (
        <div className="dcim-card p-5 space-y-3 text-xs">
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <input
              value={code}
              onChange={(e) => setCode(e.target.value)}
              placeholder="模板编号（如 CHK-PWR-02）"
              className="dcim-subcard px-3 py-2 font-mono"
              style={{ color: 'var(--text)' }}
            />
            <input
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="模板名称"
              className="dcim-subcard px-3 py-2"
              style={{ color: 'var(--text)' }}
            />
            <select
              value={category}
              onChange={(e) => setCategory(e.target.value as ChecklistTemplate['category'])}
              className="dcim-subcard px-3 py-2"
              style={{ color: 'var(--text)' }}
            >
              <option value="network">网络专线</option>
              <option value="power">供电 UPS</option>
              <option value="access">门禁安防</option>
              <option value="cabling">综合布线</option>
              <option value="comprehensive">综合巡检</option>
            </select>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-4 gap-3">
            <input
              value={itemTitle}
              onChange={(e) => setItemTitle(e.target.value)}
              placeholder="首条检查项标题"
              className="dcim-subcard px-3 py-2"
              style={{ color: 'var(--text)' }}
            />
            <input
              value={itemTarget}
              onChange={(e) => setItemTarget(e.target.value)}
              placeholder="检查对象"
              className="dcim-subcard px-3 py-2"
              style={{ color: 'var(--text)' }}
            />
            <input
              value={itemMethod}
              onChange={(e) => setItemMethod(e.target.value)}
              placeholder="验证方法"
              className="dcim-subcard px-3 py-2"
              style={{ color: 'var(--text)' }}
            />
            <input
              value={itemCriteria}
              onChange={(e) => setItemCriteria(e.target.value)}
              placeholder="通过条件"
              className="dcim-subcard px-3 py-2"
              style={{ color: 'var(--text)' }}
            />
          </div>
          <div className="flex items-center justify-between">
            <label className="flex items-center gap-2 cursor-pointer" style={{ color: 'var(--text-2)' }}>
              <input type="checkbox" checked={requirePhoto} onChange={(e) => setRequirePhoto(e.target.checked)} />
              <span>现场必拍照片</span>
            </label>
            <button
              disabled={!name.trim() || !itemTitle.trim() || createMut.isPending}
              onClick={() => createMut.mutate()}
              className="sw-btn px-4"
            >
              保存草稿
            </button>
          </div>
        </div>
      )}

      <div className="space-y-4">
        {(data?.items ?? []).map((tpl) => (
          <div key={tpl.id} className="dcim-card p-5 space-y-4">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div>
                <div className="flex items-center gap-2 flex-wrap">
                  <span className="font-mono text-xs px-2 py-0.5 dcim-subcard" style={{ color: 'var(--text-2)' }}>
                    {tpl.code} · v{tpl.version}
                  </span>
                  <h3 className="text-sm font-semibold">{tpl.name}</h3>
                  <StatusBadge status={tpl.status === 'approved' ? 'online' : 'warning'} label={tpl.status === 'approved' ? '已发布' : '草稿'} />
                </div>
                <p className="text-xs mt-1" style={{ color: 'var(--text-3)' }}>
                  {tpl.description} {tpl.approved_by ? `· 评审人: ${tpl.approved_by}` : ''}
                </p>
              </div>
              {canApprove && tpl.status === 'draft' && (
                <button onClick={() => approveMut.mutate(tpl.id)} className="sw-btn">
                  评审通过发布
                </button>
              )}
            </div>

            {/* Mobile Item Cards */}
            <div className="md:hidden space-y-2 text-xs">
              {tpl.items.map((it) => (
                <div key={it.key} className="dcim-subcard p-3 space-y-1.5">
                  <div className="flex items-center justify-between gap-2">
                    <span className="font-mono text-indigo-400 font-semibold">{it.key} · {it.title}</span>
                    <span className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                      {it.require_photo ? '📷 必拍' : '可选'}
                    </span>
                  </div>
                  <div className="text-[11px]" style={{ color: 'var(--text-2)' }}>对象：{it.target}</div>
                  <div className="text-[11px]" style={{ color: 'var(--text-3)' }}>方法：{it.method}</div>
                  <div className="text-[11px] text-emerald-500">标准：{it.pass_criteria}</div>
                </div>
              ))}
            </div>

            <div className="hidden md:block overflow-x-auto">
              <table className="w-full text-xs text-left">
                <thead>
                  <tr className="border-b font-mono" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
                    <th className="py-2 pr-3">项号</th>
                    <th className="py-2 pr-3">检查项</th>
                    <th className="py-2 pr-3">检查对象</th>
                    <th className="py-2 pr-3">验证方法</th>
                    <th className="py-2 pr-3">通过条件</th>
                    <th className="py-2">拍照要求</th>
                  </tr>
                </thead>
                <tbody className="divide-y" style={{ borderColor: 'var(--border)' }}>
                  {tpl.items.map((it) => (
                    <tr key={it.key}>
                      <td className="py-2.5 pr-3 font-mono text-indigo-400">{it.key}</td>
                      <td className="py-2.5 pr-3 font-medium">{it.title}</td>
                      <td className="py-2.5 pr-3" style={{ color: 'var(--text-2)' }}>
                        {it.target}
                      </td>
                      <td className="py-2.5 pr-3" style={{ color: 'var(--text-2)' }}>
                        {it.method}
                      </td>
                      <td className="py-2.5 pr-3 text-emerald-500">{it.pass_criteria}</td>
                      <td className="py-2.5 font-mono">{it.require_photo ? '📷 必拍' : '可选'}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}
