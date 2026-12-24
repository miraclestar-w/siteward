import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { SettingsUsersTab } from './SettingsUsersTab'
import { api } from '../../api/client'
import type { AuthUser, Location } from '../../api/types'

describe('SettingsUsersTab', () => {
  let root: Root | null = null
  let container: HTMLDivElement | null = null

  afterEach(() => {
    act(() => {
      root?.unmount()
    })
    container?.remove()
    root = null
    container = null
    vi.restoreAllMocks()
  })

  it('displays site-scope RBAC badges and opens inline scope editor', async () => {
    ;(globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
    vi.spyOn(api, 'users').mockResolvedValue({
      items: [
        {
          id: 'u-admin',
          username: 'admin',
          display_name: '管理员',
          role: 'admin',
          site_scopes: [],
          is_active: true,
          created_at: '2026-01-01T00:00:00Z',
        },
        {
          id: 'u-owner',
          username: 'bj_ops',
          display_name: '北京负责人',
          role: 'site_owner',
          site_scopes: ['rm-bj'],
          is_active: true,
          created_at: '2026-01-01T00:00:00Z',
        },
      ],
    })
    vi.spyOn(api, 'vendors').mockResolvedValue({ items: [] })

    const currentUser: AuthUser = {
      id: 'u-admin',
      username: 'admin',
      display_name: '管理员',
      role: 'admin',
      site_scopes: [],
    }
    const rooms: Location[] = [
      { id: 'rm-bj', code: 'BJ-01', name: '北京核心机房', type: 'room', floorplan_cfg: {}, attrs: {} },
      { id: 'rm-sh', code: 'SH-01', name: '上海核心机房', type: 'room', floorplan_cfg: {}, attrs: {} },
    ]

    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)

    await act(async () => {
      root!.render(
        <QueryClientProvider client={qc}>
          <SettingsUsersTab currentUser={currentUser} rooms={rooms} onNotify={vi.fn()} />
        </QueryClientProvider>,
      )
    })
    for (let i = 0; i < 15 && !container.textContent?.includes('北京核心机房'); i++) {
      await act(async () => {
        await new Promise((r) => setTimeout(r, 20))
      })
    }

    expect(container.textContent).toContain('北京核心机房')
    expect(container.textContent).toContain('全局（全部职场）')

    const editBtn = Array.from(container.querySelectorAll('button')).find((b) => b.textContent?.includes('编辑范围'))
    expect(editBtn).toBeTruthy()
    act(() => {
      editBtn!.click()
    })
    expect(container.textContent).toContain('调整权限范围：bj_ops')
    expect(container.textContent).toContain('上海核心机房')

    const revokeSpy = vi.spyOn(api, 'revokeUserSessions').mockResolvedValue({
      status: 'revoked',
      user_id: 'u-owner',
      username: 'bj_ops',
    })
    const kickBtn = Array.from(container.querySelectorAll('button')).find((b) => b.textContent?.includes('踢下线'))
    expect(kickBtn).toBeTruthy()
    await act(async () => {
      kickBtn!.click()
    })
    expect(revokeSpy).toHaveBeenCalledWith('u-owner')
  })
})
