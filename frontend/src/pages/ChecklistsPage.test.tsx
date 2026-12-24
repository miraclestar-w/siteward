import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { ChecklistEditorModal } from '../components/governance/ChecklistEditorModal'
import type { ChecklistTemplate } from '../api/types'

;(globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }).IS_REACT_ACT_ENVIRONMENT = true

function setInputValue(el: HTMLInputElement, value: string) {
  const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value')?.set
  setter?.call(el, value)
  el.dispatchEvent(new Event('input', { bubbles: true }))
  el.dispatchEvent(new Event('change', { bubbles: true }))
}

describe('ChecklistEditorModal', () => {
  let root: Root | null = null
  let container: HTMLDivElement | null = null

  afterEach(() => {
    if (root) {
      act(() => root!.unmount())
      root = null
    }
    container?.remove()
    container = null
  })

  it('supports multi-item add, reorder, and submit', () => {
    const onSave = vi.fn()
    const onClose = vi.fn()
    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)

    act(() => {
      root!.render(<ChecklistEditorModal saving={false} onClose={onClose} onSave={onSave} />)
    })

    const nameInput = container.querySelector('input[placeholder*="弱电间供电"]') as HTMLInputElement
    const firstTitle = container.querySelector('input[aria-label="检查项 1 标题"]') as HTMLInputElement
    expect(nameInput).toBeTruthy()
    expect(firstTitle).toBeTruthy()

    act(() => {
      setInputValue(nameInput, '弱电间空调与漏水专项标准')
      setInputValue(firstTitle, '精密空调回风温度')
    })

    const addBtn = Array.from(container.querySelectorAll('button')).find((b) => b.textContent?.includes('添加检查项'))
    expect(addBtn).toBeTruthy()
    act(() => {
      addBtn!.click()
    })

    const secondTitle = container.querySelector('input[aria-label="检查项 2 标题"]') as HTMLInputElement
    expect(secondTitle).toBeTruthy()
    act(() => {
      setInputValue(secondTitle, '水浸绳告警联动测试')
    })

    // Move item #2 up to index 0
    const upButtons = Array.from(container.querySelectorAll('button[title="上移"]'))
    act(() => {
      ;(upButtons[1] as HTMLButtonElement).click()
    })

    const submitBtn = Array.from(container.querySelectorAll('button')).find((b) => b.textContent?.includes('创建草稿模板'))
    act(() => {
      submitBtn!.click()
    })

    expect(onSave).toHaveBeenCalledTimes(1)
    const payload = onSave.mock.calls[0][0]
    expect(payload.name).toBe('弱电间空调与漏水专项标准')
    expect(payload.items).toHaveLength(2)
    expect(payload.items[0].title).toBe('水浸绳告警联动测试')
    expect(payload.items[1].title).toBe('精密空调回风温度')
  })

  it('hydrates existing draft template for editing', () => {
    const onSave = vi.fn()
    const draft: ChecklistTemplate = {
      id: 'tpl-v2',
      code: 'STD-NET-01',
      name: '职场网络验收标准',
      category: 'network',
      version: 2,
      status: 'draft',
      description: 'v2 修订版',
      items: [
        {
          key: 'net-01',
          category: 'network',
          title: '双专线主备切换',
          target: '核心出口',
          method: '拔纤演练',
          pass_criteria: '15秒内恢复',
          require_photo: true,
        },
      ],
      created_by: 'admin',
    }

    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)

    act(() => {
      root!.render(<ChecklistEditorModal initial={draft} saving={false} onClose={() => {}} onSave={onSave} />)
    })

    expect(container.textContent).toContain('STD-NET-01 v2')
    const saveBtn = Array.from(container.querySelectorAll('button')).find((b) => b.textContent?.includes('保存草稿修改'))
    act(() => {
      saveBtn!.click()
    })
    expect(onSave).toHaveBeenCalledWith(expect.objectContaining({ id: 'tpl-v2', code: 'STD-NET-01' }))
  })
})
