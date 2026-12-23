import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { GovernanceSnapshotModal } from './GovernanceOverviewModals'
import type { GovernanceSnapshot } from '../../api/types'

beforeAll(() => {
  ;(globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
})

describe('GovernanceSnapshotModal', () => {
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

  it('renders existing snapshots and triggers create/preview/delete/close callbacks', () => {
    const snapshots: GovernanceSnapshot[] = [
      {
        id: 'snap-1',
        share_token: 'tok-abc123',
        title: '2026年12月月会固化快照',
        scope_city: '北京',
        window_days: 30,
        created_by: 'admin',
        created_at: '2026-12-23T10:00:00Z',
      },
    ]
    const onCreate = vi.fn()
    const onCopyUrl = vi.fn()
    const onPreview = vi.fn()
    const onDelete = vi.fn()
    const onClose = vi.fn()

    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)

    act(() => {
      root!.render(
        <GovernanceSnapshotModal
          cityFilter="北京"
          windowDays={30}
          snapshotTitle="北京周报"
          snapshotExpireDays={7}
          copiedId=""
          snapshots={snapshots}
          creating={false}
          onTitleChange={() => {}}
          onExpireDaysChange={() => {}}
          onCreate={onCreate}
          onCopyUrl={onCopyUrl}
          onPreview={onPreview}
          onDelete={onDelete}
          onClose={onClose}
        />,
      )
    })

    expect(container.textContent).toContain('治理视图只读快照')
    expect(container.textContent).toContain('2026年12月月会固化快照')
    expect(container.textContent).toContain('范围: 北京')

    const buttons = Array.from(container.querySelectorAll('button'))
    const createBtn = buttons.find((b) => b.textContent?.includes('生成只读快照'))
    const previewBtn = buttons.find((b) => b.textContent?.trim() === '预览')
    const copyBtn = buttons.find((b) => b.textContent?.includes('复制链接'))
    const deleteBtn = buttons.find((b) => b.getAttribute('title') === '删除快照')
    expect(createBtn).toBeDefined()
    expect(previewBtn).toBeDefined()
    expect(copyBtn).toBeDefined()
    expect(deleteBtn).toBeDefined()

    act(() => {
      createBtn!.click()
      previewBtn!.click()
      copyBtn!.click()
      deleteBtn!.click()
    })
    expect(onCreate).toHaveBeenCalledTimes(1)
    expect(onClose).toHaveBeenCalledTimes(1)
    expect(onPreview).toHaveBeenCalledWith('tok-abc123')
    expect(onCopyUrl).toHaveBeenCalledWith(snapshots[0])
    expect(onDelete).toHaveBeenCalledWith('snap-1')
  })
})
