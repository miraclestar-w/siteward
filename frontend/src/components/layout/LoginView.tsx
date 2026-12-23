import { useEffect, useState, type FormEvent } from 'react'
import { api } from '../../api/client'
import type { SSOProviderInfo } from '../../api/types'
import { SiteWardLogo } from '../ui/SiteWardLogo'

interface LoginViewProps {
  isDark: boolean
  username: string
  password: string
  loginErr: string
  loggingIn: boolean
  onUsernameChange: (v: string) => void
  onPasswordChange: (v: string) => void
  onSubmit: (e: FormEvent) => void
  onOpenWelcome: () => void
}

export function LoginView({
  isDark,
  username,
  password,
  loginErr,
  loggingIn,
  onUsernameChange,
  onPasswordChange,
  onSubmit,
  onOpenWelcome,
}: LoginViewProps) {
  const [ssoProviders, setSsoProviders] = useState<SSOProviderInfo[]>([])

  useEffect(() => {
    let alive = true
    void api
      .publicSSOProviders()
      .then((res) => {
        if (alive) setSsoProviders(res.items ?? [])
      })
      .catch(() => {})
    return () => {
      alive = false
    }
  }, [])

  return (
    <div className="min-h-screen flex items-center justify-center p-4 login-grid-bg siteward-glow-stage">
      <form onSubmit={onSubmit} className="dcim-card p-8 w-full max-w-sm space-y-6 relative z-10">
        <div className="flex items-center gap-3.5">
          <SiteWardLogo size={36} inverse={!isDark} />
          <div>
            <h1 className="text-base font-semibold tracking-tight">SiteWard</h1>
            <p className="text-xs mt-0.5" style={{ color: 'var(--text-3)' }}>
              职场与机房基础设施治理平台
            </p>
          </div>
        </div>

        <div className="space-y-3.5 text-xs">
          <label className="block space-y-1.5">
            <span style={{ color: 'var(--text-2)' }}>用户名</span>
            <input
              autoFocus
              required
              autoComplete="username"
              value={username}
              onChange={(e) => onUsernameChange(e.target.value)}
              placeholder="输入账号"
              className="w-full dcim-subcard px-3.5 py-2.5 font-mono outline-none focus:border-white/40 transition"
              style={{ color: 'var(--text)' }}
            />
          </label>
          <label className="block space-y-1.5">
            <span style={{ color: 'var(--text-2)' }}>密码</span>
            <input
              required
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(e) => onPasswordChange(e.target.value)}
              placeholder="输入密码"
              className="w-full dcim-subcard px-3.5 py-2.5 font-mono outline-none focus:border-white/40 transition"
              style={{ color: 'var(--text)' }}
            />
          </label>
          {loginErr && <div className="text-rose-500 text-xs">{loginErr}</div>}
        </div>

        <div className="space-y-2.5">
          <button
            type="submit"
            disabled={loggingIn}
            className="w-full py-2.5 border text-xs font-semibold cursor-pointer disabled:opacity-50 transition hover:border-[#5b5e68]"
            style={{ background: '#16161a', borderColor: '#383a42', color: '#fcfcfd' }}
          >
            {loggingIn ? '登录中...' : '登录'}
          </button>

          {ssoProviders.length > 0 && (
            <div className="pt-2 space-y-2 border-t" style={{ borderColor: 'var(--border)' }}>
              <div className="text-[11px] text-center" style={{ color: 'var(--text-3)' }}>
                或使用企业单点登录（SSO）
              </div>
              <div className="space-y-1.5">
                {ssoProviders.map((p) => (
                  <a
                    key={p.provider}
                    href={`/api/v1/auth/sso/login?provider=${encodeURIComponent(p.provider)}`}
                    className="block w-full text-center py-2 dcim-subcard text-xs font-medium hover:opacity-90 transition"
                    style={{ color: 'var(--text)' }}
                  >
                    {p.label || p.provider.toUpperCase()}
                  </a>
                ))}
              </div>
            </div>
          )}

          <button
            type="button"
            onClick={onOpenWelcome}
            className="w-full py-2 text-xs cursor-pointer hover:underline"
            style={{ color: 'var(--text-3)' }}
          >
            系统门户与能力概览 →
          </button>
        </div>
      </form>
    </div>
  )
}
