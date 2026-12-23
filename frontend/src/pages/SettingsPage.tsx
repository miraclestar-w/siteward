import { useEffect, useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { api } from '../api/client'
import type { AuthUser, Location } from '../api/types'
import { GovernancePolicyPanel } from '../components/settings/GovernancePolicyPanel'
import { EnterpriseGovernancePanel } from '../components/settings/EnterpriseGovernancePanel'
import { SettingsAlertsTab } from '../components/settings/SettingsAlertsTab'
import { SettingsUsersTab } from '../components/settings/SettingsUsersTab'
import { SettingsAuditBackupTab } from '../components/settings/SettingsAuditBackupTab'

interface Props {
  user: AuthUser
  isDark: boolean
  onToggleDark: (dark: boolean) => void
  refreshSec: number
  onChangeRefreshSec: (sec: number) => void
  telemetryEnabled: boolean
  simulatorEnabled: boolean
  onProfileSaved: () => void
}

function flattenRooms(nodes: Location[]): Location[] {
  const out: Location[] = []
  const walk = (arr: Location[]) => {
    for (const n of arr) {
      if (n.type === 'room') out.push(n)
      if (n.children) walk(n.children)
    }
  }
  walk(nodes)
  return out
}

export function SettingsPage({
  user,
  isDark,
  onToggleDark,
  refreshSec,
  onChangeRefreshSec,
  telemetryEnabled,
  simulatorEnabled,
  onProfileSaved,
}: Props) {
  const isAdmin = user.role === 'admin'
  const canAudit = user.role === 'admin' || user.role === 'reviewer' || user.role === 'site_owner'
  const [tab, setTab] = useState<'account' | 'alerts' | 'governance' | 'enterprise' | 'users' | 'audit'>('account')
  const [msg, setMsg] = useState('')
  const [errMsg, setErrMsg] = useState('')

  const [displayName, setDisplayName] = useState(user.display_name || '')
  const [notifyPhone, setNotifyPhone] = useState(user.notify_phone || '')
  const [oldPwd, setOldPwd] = useState('')
  const [newPwd, setNewPwd] = useState('')

  const { data: locData } = useQuery({ queryKey: ['locations'], queryFn: api.locationsTree })

  useEffect(() => {
    setDisplayName(user.display_name || '')
    setNotifyPhone(user.notify_phone || '')
  }, [user.display_name, user.notify_phone])

  const flashMsg = (text: string, isErr = false) => {
    if (isErr) {
      setErrMsg(text)
      setMsg('')
    } else {
      setMsg(text)
      setErrMsg('')
    }
    setTimeout(() => {
      setMsg('')
      setErrMsg('')
    }, 3500)
  }

  const profileMut = useMutation({
    mutationFn: () => api.updateProfile({ display_name: displayName.trim(), notify_phone: notifyPhone.trim() }),
    onSuccess: () => {
      onProfileSaved()
      flashMsg('个人资料已保存')
    },
    onError: (e: Error) => flashMsg(e.message, true),
  })

  const pwdMut = useMutation({
    mutationFn: () => api.changePassword(oldPwd, newPwd),
    onSuccess: () => {
      setOldPwd('')
      setNewPwd('')
      flashMsg('密码已更新')
    },
    onError: (e: Error) => flashMsg(e.message, true),
  })

  const rooms = flattenRooms(locData?.tree ?? [])

  return (
    <div className="space-y-6">
      <div className="flex flex-col sm:flex-row sm:flex-wrap sm:items-center sm:justify-between gap-2.5">
        <div className="sw-scroll-tabs text-xs pb-0.5">
          {(
            [
              ['account', '个人与偏好'],
              ['governance', '升级策略与规则包'],
              ['alerts', '告警与维护'],
              ...(canAudit ? [['enterprise', '投递审计·SSO·灾备'] as const] : []),
              ...(isAdmin ? [['users', '账号与权限范围'] as const] : []),
              ...(canAudit ? [['audit', '系统状态与审计'] as const] : []),
            ] as const
          ).map(([k, label]) => (
            <button key={k} onClick={() => setTab(k)} className={`sw-tab ${tab === k ? 'sw-tab-active' : ''}`}>
              {label}
            </button>
          ))}
        </div>

        {(msg || errMsg) && (
          <span className={`text-xs font-mono ${errMsg ? 'text-rose-500' : 'text-emerald-500'}`}>{errMsg || msg}</span>
        )}
      </div>

      {tab === 'governance' && <GovernancePolicyPanel isAdmin={isAdmin} />}

      {tab === 'enterprise' && canAudit && <EnterpriseGovernancePanel isAdmin={isAdmin} onNotify={flashMsg} />}

      {tab === 'account' && (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
          <div className="dcim-card p-4 sm:p-6 space-y-4 text-xs min-w-0">
            <h2 className="text-sm font-semibold">个人资料与通知方式</h2>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <label className="space-y-1">
                <span style={{ color: 'var(--text-3)' }}>账号</span>
                <input disabled value={user.username} className="w-full dcim-subcard px-3 py-2 font-mono opacity-60" />
              </label>
              <label className="space-y-1">
                <span style={{ color: 'var(--text-3)' }}>当前角色</span>
                <input disabled value={user.role} className="w-full dcim-subcard px-3 py-2 font-mono opacity-60" />
              </label>
              <label className="space-y-1">
                <span style={{ color: 'var(--text-3)' }}>显示名称</span>
                <input
                  name="profile_display_name"
                  autoComplete="off"
                  value={displayName}
                  onChange={(e) => setDisplayName(e.target.value)}
                  className="w-full dcim-subcard px-3 py-2"
                  style={{ color: 'var(--text)' }}
                />
              </label>
              <label className="space-y-1">
                <span style={{ color: 'var(--text-3)' }}>钉钉通知手机号</span>
                <input
                  type="tel"
                  name="notify_phone"
                  autoComplete="tel"
                  value={notifyPhone}
                  onChange={(e) => setNotifyPhone(e.target.value)}
                  placeholder="13800138000"
                  className="w-full dcim-subcard px-3 py-2 font-mono"
                  style={{ color: 'var(--text)' }}
                />
              </label>
            </div>
            <div className="flex justify-end">
              <button disabled={profileMut.isPending} onClick={() => profileMut.mutate()} className="sw-btn">
                保存资料
              </button>
            </div>

            <div className="pt-4 border-t space-y-3" style={{ borderColor: 'var(--border)' }}>
              <h3 className="text-sm font-semibold">修改登录密码</h3>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <input
                  type="password"
                  name="current_password_change"
                  autoComplete="off"
                  value={oldPwd}
                  onChange={(e) => setOldPwd(e.target.value)}
                  placeholder="当前密码"
                  className="dcim-subcard px-3 py-2 font-mono"
                  style={{ color: 'var(--text)' }}
                />
                <input
                  type="password"
                  name="new_password_change"
                  autoComplete="new-password"
                  value={newPwd}
                  onChange={(e) => setNewPwd(e.target.value)}
                  placeholder="新密码（至少 8 位）"
                  className="dcim-subcard px-3 py-2 font-mono"
                  style={{ color: 'var(--text)' }}
                />
              </div>
              <div className="flex justify-end">
                <button disabled={pwdMut.isPending || !oldPwd || !newPwd} onClick={() => pwdMut.mutate()} className="sw-btn-ghost">
                  更新密码
                </button>
              </div>
            </div>
          </div>

          <div className="dcim-card p-6 space-y-5 text-xs">
            <h2 className="text-sm font-semibold">工作台显示与动态刷新</h2>
            <div className="space-y-4">
              <div className="dcim-subcard p-4 flex items-center justify-between">
                <div>
                  <div className="font-medium">界面主题模式</div>
                  <div className="mt-0.5" style={{ color: 'var(--text-3)' }}>
                    切换深色夜视与浅色日间对比度主题
                  </div>
                </div>
                <div className="flex items-center gap-1.5">
                  <button onClick={() => onToggleDark(true)} className={`sw-tab ${isDark ? 'sw-tab-active' : ''}`}>
                    深色
                  </button>
                  <button onClick={() => onToggleDark(false)} className={`sw-tab ${!isDark ? 'sw-tab-active' : ''}`}>
                    浅色
                  </button>
                </div>
              </div>

              <div className="dcim-subcard p-4 flex items-center justify-between gap-3">
                <div>
                  <div className="font-medium">首页面板自动轮询频率</div>
                  <div className="mt-0.5" style={{ color: 'var(--text-3)' }}>
                    控制首页风险评分、实时脉搏和指标趋势的自动更新周期
                  </div>
                </div>
                <select
                  value={refreshSec}
                  onChange={(e) => {
                    onChangeRefreshSec(Number(e.target.value))
                    flashMsg('刷新频率偏好已保存')
                  }}
                  className="dcim-card px-2.5 py-1.5 font-mono"
                  style={{ color: 'var(--text)' }}
                >
                  <option value={10}>10 秒</option>
                  <option value={15}>15 秒</option>
                  <option value={30}>30 秒</option>
                  <option value={60}>60 秒</option>
                  <option value={0}>关闭自动刷新</option>
                </select>
              </div>
            </div>
          </div>
        </div>
      )}

      {tab === 'alerts' && <SettingsAlertsTab isAdmin={isAdmin} canAudit={canAudit} rooms={rooms} onNotify={flashMsg} />}

      {tab === 'users' && isAdmin && <SettingsUsersTab currentUser={user} rooms={rooms} onNotify={flashMsg} />}

      {tab === 'audit' && canAudit && (
        <SettingsAuditBackupTab isAdmin={isAdmin} telemetryEnabled={telemetryEnabled} simulatorEnabled={simulatorEnabled} />
      )}
    </div>
  )
}
