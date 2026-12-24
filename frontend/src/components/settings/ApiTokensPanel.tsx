import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Copy, KeyRound, Plus, Trash2 } from 'lucide-react'
import { api } from '../../api/client'
import type { APITokenCreateResult } from '../../api/types'

interface Props {
  isAdmin: boolean
}

const ROLE_LABELS: Record<string, string> = {
  viewer: '只读观察（viewer）',
  reviewer: '复核验收（reviewer）',
  site_owner: '站点负责（site_owner）',
  admin: '超级管理员（admin）',
}

export function ApiTokensPanel({ isAdmin }: Props) {
  const qc = useQueryClient()
  const [name, setName] = useState('')
  const [role, setRole] = useState('viewer')
  const [expiresInDays, setExpiresInDays] = useState(90)
  const [selectedScopes, setSelectedScopes] = useState<string[]>([])
  const [created, setCreated] = useState<APITokenCreateResult | null>(null)
  const [copied, setCopied] = useState(false)
  const [errMsg, setErrMsg] = useState('')

  const { data } = useQuery({
    queryKey: ['system-api-tokens'],
    queryFn: api.apiTokens,
    enabled: isAdmin,
  })

  const { data: locData } = useQuery({
    queryKey: ['locations-tree'],
    queryFn: api.locationsTree,
    enabled: isAdmin,
  })

  const rooms = useMemo(() => locData?.rooms ?? [], [locData])
  const roomNameById = useMemo(() => new Map(rooms.map((r) => [r.id, r.name])), [rooms])

  const createMut = useMutation({
    mutationFn: () =>
      api.createApiToken({
        name: name.trim(),
        role,
        site_scopes: selectedScopes.length > 0 ? selectedScopes : undefined,
        expires_in_days: expiresInDays,
      }),
    onSuccess: (res) => {
      setCreated(res)
      setName('')
      setSelectedScopes([])
      setErrMsg('')
      setCopied(false)
      void qc.invalidateQueries({ queryKey: ['system-api-tokens'] })
    },
    onError: (err) => setErrMsg(err instanceof Error ? err.message : '创建令牌失败'),
  })

  const revokeMut = useMutation({
    mutationFn: (id: string) => api.revokeApiToken(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['system-api-tokens'] })
    },
    onError: (err) => setErrMsg(err instanceof Error ? err.message : '吊销失败'),
  })

  if (!isAdmin) return null

  const tokens = data?.items ?? []

  return (
    <div className="dcim-card p-4 sm:p-5 space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <KeyRound size={15} className="text-sky-400 shrink-0" />
          <div>
            <h3 className="text-sm font-semibold">API 访问令牌（Scoped PAT）</h3>
            <div className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
              用于 CMDB 同步、脚本导出与自动化集成；支持 Authorization: Bearer 或 X-API-Key 请求头，数据库仅保存 SHA-256 哈希
            </div>
          </div>
        </div>
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-12 gap-2 items-center">
        <input
          type="text"
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="令牌用途，例如：CMDB 自动同步 / 月报归档脚本"
          className="sw-input py-1.5 px-2.5 text-xs sm:col-span-5"
        />
        <select
          value={role}
          onChange={(e) => setRole(e.target.value)}
          className="sw-input py-1.5 px-2 text-xs sm:col-span-3"
          aria-label="令牌角色权限"
        >
          <option value="viewer">只读观察（viewer）</option>
          <option value="reviewer">复核验收（reviewer）</option>
          <option value="site_owner">站点负责（site_owner）</option>
          <option value="admin">超级管理员（admin）</option>
        </select>
        <select
          value={expiresInDays}
          onChange={(e) => setExpiresInDays(Number(e.target.value))}
          className="sw-input py-1.5 px-2 text-xs sm:col-span-2"
          aria-label="令牌有效期"
        >
          <option value={30}>30 天</option>
          <option value={90}>90 天</option>
          <option value={365}>365 天</option>
          <option value={0}>长期有效</option>
        </select>
        <button
          type="button"
          disabled={createMut.isPending || !name.trim()}
          onClick={() => createMut.mutate()}
          className="sw-btn-primary py-1.5 px-3 text-xs sm:col-span-2 inline-flex items-center justify-center gap-1"
        >
          <Plus size={13} />
          签发令牌
        </button>
      </div>

      {rooms.length > 0 && (
        <div className="flex flex-wrap items-center gap-1.5 text-[11px] font-mono">
          <span style={{ color: 'var(--text-3)' }}>机房作用域（不选=全机房）：</span>
          {rooms.map((rm) => {
            const active = selectedScopes.includes(rm.id)
            return (
              <button
                key={rm.id}
                type="button"
                onClick={() =>
                  setSelectedScopes((prev) =>
                    prev.includes(rm.id) ? prev.filter((id) => id !== rm.id) : [...prev, rm.id]
                  )
                }
                className={`px-2 py-0.5 border transition cursor-pointer ${
                  active
                    ? 'border-sky-500/60 bg-sky-500/15 text-sky-300'
                    : 'border-white/10 text-slate-400 hover:border-white/25'
                }`}
              >
                {rm.name}
              </button>
            )
          })}
          {selectedScopes.length > 0 && (
            <button
              type="button"
              onClick={() => setSelectedScopes([])}
              className="text-[10px] underline ml-1 cursor-pointer"
              style={{ color: 'var(--text-3)' }}
            >
              清空（恢复全机房）
            </button>
          )}
        </div>
      )}

      {errMsg && (
        <div className="px-3 py-2 border border-rose-500/40 bg-rose-500/10 text-rose-400 font-mono text-[11px]">
          {errMsg}
        </div>
      )}

      {created && (
        <div className="dcim-subcard p-3 border border-emerald-500/40 bg-emerald-500/5 space-y-2 font-mono text-[11px]">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-emerald-400 font-semibold">
              令牌已签发（明文仅展示这一次，请立即妥善保存）
            </span>
            <button
              type="button"
              onClick={() => {
                void navigator.clipboard?.writeText(created.plain_token)
                setCopied(true)
              }}
              className="sw-btn-ghost py-1 px-2 text-[11px] inline-flex items-center gap-1"
            >
              <Copy size={12} />
              {copied ? '已复制' : '复制令牌'}
            </button>
          </div>
          <div className="px-2.5 py-1.5 dcim-card break-all select-all text-emerald-300">
            {created.plain_token}
          </div>
          <div style={{ color: 'var(--text-3)' }} className="break-all">
            示例：curl -H &quot;X-API-Key: {created.plain_token}&quot; {window.location.origin}/api/v1/governance/overview
          </div>
        </div>
      )}

      <div className="space-y-1.5 font-mono text-[11px]">
        {tokens.map((t) => {
          const isRevoked = Boolean(t.revoked_at)
          const isExpired = Boolean(t.expires_at && new Date(t.expires_at).getTime() < Date.now())
          return (
            <div
              key={t.id}
              className="dcim-subcard px-3 py-2 flex flex-wrap items-center justify-between gap-2"
            >
              <div className="min-w-0 space-y-0.5">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-semibold" style={{ color: 'var(--text)' }}>
                    {t.name}
                  </span>
                  <span className="px-1.5 py-0.5 dcim-card text-[10px]" style={{ color: 'var(--text-2)' }}>
                    {t.token_prefix}…
                  </span>
                  <span className="px-1.5 py-0.5 dcim-card text-[10px] text-sky-400">
                    {ROLE_LABELS[t.role] || t.role}
                  </span>
                  <span className="px-1.5 py-0.5 dcim-card text-[10px]" style={{ color: 'var(--text-2)' }}>
                    {t.site_scopes && t.site_scopes.length > 0
                      ? `限定机房: ${t.site_scopes.map((id) => roomNameById.get(id) || id.slice(0, 8)).join('、')}`
                      : '全机房作用域'}
                  </span>
                  {isRevoked ? (
                    <span className="text-rose-400">已吊销</span>
                  ) : isExpired ? (
                    <span className="text-amber-400">已过期</span>
                  ) : (
                    <span className="text-emerald-400">有效</span>
                  )}
                </div>
                <div style={{ color: 'var(--text-3)' }}>
                  创建于 {new Date(t.created_at).toLocaleString()}
                  {t.expires_at ? ` · 有效期至 ${new Date(t.expires_at).toLocaleDateString()}` : ' · 长期有效'}
                  {t.last_used_at ? ` · 最近调用 ${new Date(t.last_used_at).toLocaleString()}` : ' · 尚未调用'}
                </div>
              </div>
              {!isRevoked && (
                <button
                  type="button"
                  disabled={revokeMut.isPending}
                  onClick={() => revokeMut.mutate(t.id)}
                  className="sw-btn-ghost py-1 px-2 text-rose-400 inline-flex items-center gap-1"
                >
                  <Trash2 size={12} />
                  吊销
                </button>
              )}
            </div>
          )
        })}
        {tokens.length === 0 && (
          <div className="py-3 text-center" style={{ color: 'var(--text-3)' }}>
            尚未签发 API 访问令牌
          </div>
        )}
      </div>
    </div>
  )
}
