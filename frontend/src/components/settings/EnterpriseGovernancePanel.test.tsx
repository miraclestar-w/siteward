import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { EnterpriseGovernancePanel } from './EnterpriseGovernancePanel'
import { api } from '../../api/client'

beforeAll(() => {
  ;(globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
})

describe('EnterpriseGovernancePanel', () => {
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

  it('renders backup freshness, notification delivery audit with retry, and SSO cards', async () => {
    vi.spyOn(api, 'backupHealth').mockResolvedValue({
      last_backup_at: '2026-05-20T08:00:00Z',
      last_backup_by: 'admin',
      last_backup_size_bytes: 20480,
      last_backup_encrypted: true,
      last_backup_mode: 'manual_zip',
      days_since_backup: 1,
      status: 'healthy',
      auto_backup_enabled: false,
      auto_backup_interval_hours: 24,
    })
    vi.spyOn(api, 'backupRuns').mockResolvedValue({ items: [] })
    vi.spyOn(api, 'notificationDeliveries').mockResolvedValue({
      items: [
        {
          id: 'del-1',
          channel: 'feishu',
          webhook_target: 'https://open.feishu.cn/open-apis/bot/v2/...***',
          title: 'L2 超期升级督办',
          markdown: 'test',
          severity: 'critical',
          status: 'failed',
          http_status: 502,
          error_message: 'webhook HTTP 502',
          attempt_count: 1,
          triggered_by: 'scheduler',
          created_at: '2026-05-20T09:00:00Z',
          last_attempt_at: '2026-05-20T09:00:00Z',
        },
      ],
    })
    const retrySpy = vi.spyOn(api, 'retryNotificationDelivery').mockResolvedValue({
      status: 'sent',
      delivery: {
        id: 'del-1',
        channel: 'feishu',
        webhook_target: 'https://open.feishu.cn/open-apis/bot/v2/...***',
        title: 'L2 超期升级督办',
        markdown: 'test',
        severity: 'critical',
        status: 'sent',
        http_status: 200,
        error_message: '',
        attempt_count: 2,
        triggered_by: 'admin',
        created_at: '2026-05-20T09:00:00Z',
        last_attempt_at: '2026-05-20T09:05:00Z',
      },
    })
    vi.spyOn(api, 'adminSSOProviders').mockResolvedValue({
      items: [
        {
          provider: 'oidc',
          label: '企业 OIDC 单点登录',
          enabled: false,
          issuer_url: '',
          authorize_url: '',
          token_url: '',
          userinfo_url: '',
          client_id: 'siteward-prod',
          client_secret: '***',
          redirect_uri: '',
          scopes: 'openid profile email',
          default_role: 'viewer',
          auto_provision: false,
        },
      ],
    })

    const onNotify = vi.fn()
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: 0 } } })
    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)

    act(() => {
      root!.render(
        <QueryClientProvider client={qc}>
          <EnterpriseGovernancePanel isAdmin={true} onNotify={onNotify} />
        </QueryClientProvider>,
      )
    })
    await act(async () => {
      await new Promise((r) => setTimeout(r, 50))
    })

    expect(container.textContent).toContain('备份新鲜 (≤7天)')
    expect(container.textContent).toContain('L2 超期升级督办')
    expect(container.textContent).toContain('企业 OIDC 单点登录')

    const retryBtn = Array.from(container.querySelectorAll('button')).find((b) => b.textContent?.trim() === '重试')
    expect(retryBtn).toBeTruthy()

    await act(async () => {
      retryBtn!.click()
      await new Promise((r) => setTimeout(r, 30))
    })

    expect(retrySpy).toHaveBeenCalledWith('del-1')
    expect(onNotify).toHaveBeenCalledWith('告警通知已重新投递成功')
  })
})
