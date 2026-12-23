import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { LoginView } from './LoginView'
import { api } from '../../api/client'

beforeAll(() => {
  ;(globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
})

describe('LoginView', () => {
  let container: HTMLDivElement | null = null
  let root: Root | null = null

  afterEach(() => {
    if (root) {
      act(() => root!.unmount())
      root = null
    }
    if (container) {
      container.remove()
      container = null
    }
    vi.restoreAllMocks()
  })

  it('renders username/password form and enabled SSO provider buttons', async () => {
    vi.spyOn(api, 'publicSSOProviders').mockResolvedValue({
      items: [
        { provider: 'oidc', label: '企业 OIDC 单点登录', enabled: true },
        { provider: 'feishu', label: '飞书企业账号登录', enabled: true },
      ],
    })

    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)

    await act(async () => {
      root!.render(
        <LoginView
          isDark={true}
          username="admin"
          password=""
          loginErr=""
          loggingIn={false}
          onUsernameChange={() => {}}
          onPasswordChange={() => {}}
          onSubmit={(e) => e.preventDefault()}
          onOpenWelcome={() => {}}
        />,
      )
      await Promise.resolve()
    })

    expect(container.textContent).toContain('SiteWard')
    expect(container.textContent).toContain('企业 OIDC 单点登录')
    expect(container.textContent).toContain('飞书企业账号登录')

    const links = Array.from(container.querySelectorAll('a'))
    expect(links.some((a) => a.getAttribute('href') === '/api/v1/auth/sso/login?provider=oidc')).toBe(true)
  })
})
