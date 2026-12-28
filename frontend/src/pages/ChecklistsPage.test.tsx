import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { ChecklistsPage } from './ChecklistsPage'
import { acceptanceDrafts, buildAcceptanceDraft, missingCriteria, routineTemplateId } from '../features/inspection/acceptanceDrafts'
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

describe('specialist acceptance drafts', () => {
  let root: Root
  let container: HTMLDivElement
  let client: QueryClient
  const template: ChecklistTemplate = {
    ...buildAcceptanceDraft(acceptanceDrafts[0], []),
    id: 'template', version: 1, status: 'draft', created_by: 'fixture',
  }
  function render(canApprove: boolean, record = template) {
    client = new QueryClient({ defaultOptions: { queries: { enabled: false, staleTime: Infinity } } })
    client.setQueryData(['gov-checklists'], { items: [record] })
    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)
    act(() => root.render(
      <QueryClientProvider client={client}>
        <ChecklistsPage canApprove={canApprove} />
      </QueryClientProvider>,
    ))
  }
  function button(text: string) {
    return Array.from(container.querySelectorAll('button')).find(b => b.textContent?.includes(text))
  }
  afterEach(() => {
    act(() => root.unmount())
    container.remove()
    client.clear()
  })
  it('blocks publication and creates independent copies with an unused template code', () => {
    render(true)
    expect(button('待补 5 项通过条件')?.disabled).toBe(true)
    for (const preset of acceptanceDrafts) {
      act(() => button(preset.label)!.click())
      const code = container.querySelector<HTMLInputElement>('input[placeholder*="STD-PWR"]')
      expect(code?.value).toBe(preset.code + (preset.code === template.code.slice(0, -2) ? '-2' : '-1'))
      expect(container.querySelectorAll('textarea[aria-label*="通过条件"]')).toHaveLength(preset.items.length)
      expect(button('创建草稿模板')?.disabled).toBe(false)
      act(() => button('取消')!.click())
    }
    expect(client.getQueryData(['gov-checklists'])).toEqual({ items: [template] })
  })
  it('requires a check item before an empty draft can be published', () => {
    render(true, { ...template, items: [] })
    expect(button('请先添加检查项')?.disabled).toBe(true)
    expect(button('编辑条目')?.disabled).toBe(false)
  })
  it('does not show write controls to a reader', () => {
    render(false)
    expect(container.querySelector('[aria-label="专项验收草稿"]')).toBeNull()
    expect(button('编辑条目')).toBeUndefined()
    expect(button('待补')).toBeUndefined()
  })
  it('retains required conditions on copies and never defaults to a specialist template', () => {
    const draft = buildAcceptanceDraft(acceptanceDrafts[1], [{ code: 'ENDPOINT-1' }, { code: 'ENDPOINT-2' }])
    expect(draft.code).toBe('ENDPOINT-3')
    draft.items[0].pass_criteria = ' '
    expect(missingCriteria(draft.items[0])).toBe(true)
    expect(buildAcceptanceDraft(acceptanceDrafts[1], []).items[0].pass_criteria).toContain('【待填')
    const specialist: ChecklistTemplate = { ...template, ...draft, id: 'endpoint', status: 'approved' }
    expect(routineTemplateId(null)).toBe('')
    expect(routineTemplateId([template, specialist])).toBe('')
    const routine = { ...specialist, id: 'routine', items: [{ ...draft.items[0], require_criteria: false, pass_criteria: '' }] }
    expect(routineTemplateId([{ ...routine, items: [] }])).toBe('')
    expect(routineTemplateId([specialist, routine])).toBe('routine')
    expect(missingCriteria(routine.items[0])).toBe(false)
  })
})
