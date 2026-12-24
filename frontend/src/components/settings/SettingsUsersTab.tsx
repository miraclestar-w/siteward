import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '../../api/client'
import type { AuthUser, Location } from '../../api/types'
import { StatusBadge } from '../ui/StatusBadge'

interface Props {
  currentUser: AuthUser
  rooms: Location[]
  onNotify: (msg: string, isErr?: boolean) => void
}

type RoleKind = 'admin' | 'reviewer' | 'site_owner' | 'vendor' | 'viewer'

export function SettingsUsersTab({ currentUser, rooms, onNotify }: Props) {
  const qc = useQueryClient()
  const { data: usersData } = useQuery({ queryKey: ['system-users'], queryFn: api.users })
  const { data: vendorsData } = useQuery({ queryKey: ['gov-vendors'], queryFn: api.vendors })

  const [showNewUser, setShowNewUser] = useState(false)
  const [uUsername, setUUsername] = useState('')
  const [uPass, setUPass] = useState('')
  const [uName, setUName] = useState('')
  const [uRole, setURole] = useState<RoleKind>('site_owner')
  const [uVendorId, setUVendorId] = useState('')
  const [uScopes, setUScopes] = useState<string[]>([])

  // Inline scope/role editor for existing users
  const [editingUserId, setEditingUserId] = useState('')
  const [editRole, setEditRole] = useState<RoleKind>('site_owner')
  const [editScopes, setEditScopes] = useState<string[]>([])

  const roomNameMap = new Map(rooms.map((r) => [r.id, r.name]))

  const createUserMut = useMutation({
    mutationFn: () =>
      api.createUser({
        username: uUsername,
        password: uPass,
        display_name: uName || uUsername,
        role: uRole,
        vendor_id: uVendorId || undefined,
        site_scopes: uScopes,
      }),
    onSuccess: () => {
      setShowNewUser(false)
      setUUsername('')
      setUPass('')
      setUName('')
      setUScopes([])
      void qc.invalidateQueries({ queryKey: ['system-users'] })
      onNotify('账号已创建')
    },
    onError: (e: Error) => onNotify(e.message, true),
  })

  const updateUserMut = useMutation({
    mutationFn: (args: { id: string; is_active?: boolean; role?: string; site_scopes?: string[] }) =>
      api.updateUser(args.id, {
        is_active: args.is_active,
        role: args.role,
        site_scopes: args.site_scopes,
      }),
    onSuccess: () => {
      setEditingUserId('')
      void qc.invalidateQueries({ queryKey: ['system-users'] })
      onNotify('账号角色与职场范围已更新')
    },
    onError: (e: Error) => onNotify(e.message, true),
  })

  const revokeSessionsMut = useMutation({
    mutationFn: (id: string) => api.revokeUserSessions(id),
    onSuccess: (res) => {
      onNotify(`已强制吊销 ${res.username} 的全部在线会话并解除登录锁定`)
    },
    onError: (e: Error) => onNotify(e.message, true),
  })

  const openEdit = (u: AuthUser) => {
    setEditingUserId(u.id)
    setEditRole((u.role as RoleKind) || 'site_owner')
    setEditScopes(u.site_scopes ? [...u.site_scopes] : [])
  }

  const formatScopes = (scopes?: string[]) => {
    if (!scopes || scopes.length === 0) return '全局（全部职场）'
    const names = scopes.map((id) => roomNameMap.get(id) || id)
    if (names.length <= 2) return names.join('、')
    return `${names.slice(0, 2).join('、')} 等 ${names.length} 个`
  }

  return (
    <div className="dcim-card p-6 space-y-4 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="text-sm font-semibold">平台账号与站区 RBAC 范围</h2>
          <p className="text-[11px] mt-0.5" style={{ color: 'var(--text-3)' }}>
            按职场/机房粒度隔离数据访问：未勾选任何职场时默认全局可见；勾选指定职场后仅能读写对应职场资产、飞检与整改单。
          </p>
        </div>
        <button onClick={() => setShowNewUser((v) => !v)} className="sw-btn">
          {showNewUser ? '取消' : '+ 新增账号'}
        </button>
      </div>

      {showNewUser && (
        <div className="dcim-subcard p-4 grid grid-cols-1 sm:grid-cols-3 gap-3 items-end">
          <input
            value={uUsername}
            onChange={(e) => setUUsername(e.target.value)}
            placeholder="登录用户名"
            className="dcim-card px-2.5 py-2 font-mono"
            style={{ color: 'var(--text)' }}
          />
          <input
            type="password"
            value={uPass}
            onChange={(e) => setUPass(e.target.value)}
            placeholder="初始密码（>=6位）"
            className="dcim-card px-2.5 py-2 font-mono"
            style={{ color: 'var(--text)' }}
          />
          <input
            value={uName}
            onChange={(e) => setUName(e.target.value)}
            placeholder="显示姓名"
            className="dcim-card px-2.5 py-2"
            style={{ color: 'var(--text)' }}
          />
          <select
            value={uRole}
            onChange={(e) => setURole(e.target.value as RoleKind)}
            className="dcim-card px-2.5 py-2"
            style={{ color: 'var(--text)' }}
          >
            <option value="admin">admin（系统管理员）</option>
            <option value="reviewer">reviewer（本部评审）</option>
            <option value="site_owner">site_owner（职场负责人）</option>
            <option value="vendor">vendor（供应商）</option>
            <option value="viewer">viewer（只读访客）</option>
          </select>
          <select
            value={uVendorId}
            onChange={(e) => setUVendorId(e.target.value)}
            className="dcim-card px-2.5 py-2"
            style={{ color: 'var(--text)' }}
          >
            <option value="">不绑定供应商</option>
            {(vendorsData?.items ?? []).map((v) => (
              <option key={v.id} value={v.id}>
                {v.name}
              </option>
            ))}
          </select>
          <button disabled={createUserMut.isPending} onClick={() => createUserMut.mutate()} className="sw-btn">
            创建账号
          </button>
          <div className="sm:col-span-3 flex flex-wrap gap-2 pt-1">
            {rooms.map((r) => {
              const checked = uScopes.includes(r.id)
              return (
                <label key={r.id} className="flex items-center gap-1.5 dcim-card px-2 py-1 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={checked}
                    onChange={() => setUScopes((prev) => (checked ? prev.filter((id) => id !== r.id) : [...prev, r.id]))}
                  />
                  <span>{r.name}</span>
                </label>
              )
            })}
          </div>
        </div>
      )}

      {editingUserId && (
        <div className="dcim-subcard p-4 space-y-3 border-sky-500/45">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="font-semibold text-sky-400">
              调整权限范围：{(usersData?.items ?? []).find((u) => u.id === editingUserId)?.username}
            </span>
            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={() => setEditScopes([])}
                className="sw-btn-ghost py-1 px-2 text-[11px]"
              >
                设为全局
              </button>
              <button
                type="button"
                disabled={updateUserMut.isPending}
                onClick={() => updateUserMut.mutate({ id: editingUserId, role: editRole, site_scopes: editScopes })}
                className="sw-btn py-1 px-2.5"
              >
                保存权限
              </button>
              <button type="button" onClick={() => setEditingUserId('')} className="sw-btn-ghost py-1 px-2">
                取消
              </button>
            </div>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 items-center">
            <label className="space-y-1">
              <span style={{ color: 'var(--text-3)' }}>角色</span>
              <select
                value={editRole}
                onChange={(e) => setEditRole(e.target.value as RoleKind)}
                className="w-full dcim-card px-2.5 py-2"
                style={{ color: 'var(--text)' }}
              >
                <option value="admin">admin（系统管理员）</option>
                <option value="reviewer">reviewer（本部评审）</option>
                <option value="site_owner">site_owner（职场负责人）</option>
                <option value="vendor">vendor（供应商）</option>
                <option value="viewer">viewer（只读访客）</option>
              </select>
            </label>
            <div className="sm:col-span-2 flex flex-wrap gap-2 pt-3">
              {rooms.map((r) => {
                const checked = editScopes.includes(r.id)
                return (
                  <label key={r.id} className="flex items-center gap-1.5 dcim-card px-2 py-1 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={checked}
                      onChange={() =>
                        setEditScopes((prev) => (checked ? prev.filter((id) => id !== r.id) : [...prev, r.id]))
                      }
                    />
                    <span>{r.name}</span>
                  </label>
                )
              })}
            </div>
          </div>
        </div>
      )}

      <div className="md:hidden space-y-2">
        {(usersData?.items ?? []).map((u) => (
          <div key={u.id} className="dcim-subcard p-3 space-y-1.5">
            <div className="flex items-center justify-between gap-2">
              <div className="min-w-0">
                <span className="font-mono font-semibold">{u.username}</span>
                <span className="ml-2" style={{ color: 'var(--text-2)' }}>
                  {u.display_name}
                </span>
              </div>
              <StatusBadge status={u.is_active ? 'online' : 'offline'} label={u.is_active ? '启用' : '停用'} />
            </div>
            <div className="flex items-center justify-between gap-2 font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
              <span>
                {u.role} · {formatScopes(u.site_scopes)}
              </span>
              {u.username !== currentUser.username && (
                <div className="flex items-center gap-1.5">
                  <button onClick={() => openEdit(u)} className="sw-btn-ghost py-1 px-2">
                    权限
                  </button>
                  <button
                    disabled={revokeSessionsMut.isPending}
                    onClick={() => revokeSessionsMut.mutate(u.id)}
                    className="sw-btn-ghost py-1 px-2"
                    title="强制吊销该账号全部在线登录会话"
                  >
                    踢下线
                  </button>
                  <button
                    onClick={() => updateUserMut.mutate({ id: u.id, is_active: !u.is_active })}
                    className="sw-btn-ghost py-1 px-2"
                  >
                    {u.is_active ? '停用' : '启用'}
                  </button>
                </div>
              )}
            </div>
          </div>
        ))}
      </div>

      <div className="hidden md:block overflow-x-auto">
        <table className="w-full text-left">
          <thead>
            <tr className="border-b font-mono" style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}>
              <th className="py-2 pr-3">用户名</th>
              <th className="py-2 pr-3">姓名</th>
              <th className="py-2 pr-3">角色</th>
              <th className="py-2 pr-3">站区授权范围</th>
              <th className="py-2 pr-3">状态</th>
              <th className="py-2 text-right">操作</th>
            </tr>
          </thead>
          <tbody className="divide-y font-mono" style={{ borderColor: 'var(--border)' }}>
            {(usersData?.items ?? []).map((u) => (
              <tr key={u.id}>
                <td className="py-2.5 pr-3 font-semibold">{u.username}</td>
                <td className="py-2.5 pr-3 font-sans">{u.display_name}</td>
                <td className="py-2.5 pr-3">{u.role}</td>
                <td className="py-2.5 pr-3 font-sans text-[11px]" style={{ color: 'var(--text-2)' }}>
                  {formatScopes(u.site_scopes)}
                </td>
                <td className="py-2.5 pr-3">
                  <StatusBadge status={u.is_active ? 'online' : 'offline'} label={u.is_active ? '启用' : '停用'} />
                </td>
                <td className="py-2.5 text-right space-x-1.5">
                  {u.username !== currentUser.username && (
                    <>
                      <button onClick={() => openEdit(u)} className="sw-btn-ghost py-1 px-2">
                        编辑范围
                      </button>
                      <button
                        disabled={revokeSessionsMut.isPending}
                        onClick={() => revokeSessionsMut.mutate(u.id)}
                        className="sw-btn-ghost py-1 px-2"
                        title="强制吊销该账号全部在线会话并清除锁定"
                      >
                        踢下线
                      </button>
                      <button
                        onClick={() => updateUserMut.mutate({ id: u.id, is_active: !u.is_active })}
                        className="sw-btn-ghost py-1 px-2"
                      >
                        {u.is_active ? '停用' : '启用'}
                      </button>
                    </>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}
