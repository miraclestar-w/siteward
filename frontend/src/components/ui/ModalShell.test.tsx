import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest'
import { ModalShell } from './ModalShell'

beforeAll(() => {
  ;(globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true
})

describe('ModalShell', () => {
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
  })

  it('renders title/subtitle/children and closes on Escape or backdrop click', () => {
    const onClose = vi.fn()
    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)

    act(() => {
      root!.render(
        <ModalShell title="测试弹窗" subtitle="副标题说明" onClose={onClose}>
          <div data-testid="body">弹窗内容</div>
        </ModalShell>,
      )
    })

    expect(container.textContent).toContain('测试弹窗')
    expect(container.textContent).toContain('副标题说明')
    expect(container.textContent).toContain('弹窗内容')

    act(() => {
      window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    })
    expect(onClose).toHaveBeenCalledTimes(1)

    const dialog = container.querySelector('[role="dialog"]') as HTMLElement
    act(() => {
      dialog.click()
    })
    expect(onClose).toHaveBeenCalledTimes(2)
  })
})
