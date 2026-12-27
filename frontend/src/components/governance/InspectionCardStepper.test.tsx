import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { InspectionCardStepper, type MergedInspectionItem } from './InspectionCardStepper'
import type { InspectionItem } from '../../api/types'

function makeItem(id: string, title: string, result: InspectionItem['result']): MergedInspectionItem {
  const raw: InspectionItem = {
    id,
    inspection_id: 'insp-1',
    item_key: `KEY-${id}`,
    category: 'power',
    title,
    target: '主配电柜',
    method: '现场目视核验',
    pass_criteria: '状态正常',
    require_photo: false,
    result,
    measured_value: '',
    scanned_code: '',
    notes: '',
    photo_urls: [],
  }
  return {
    raw,
    pendingPhotos: [],
    effectiveResult: result,
    effectiveMeasured: '',
    effectiveScanned: '',
    effectiveNotes: '',
  }
}

describe('InspectionCardStepper', () => {
  let root: Root | null = null
  let container: HTMLDivElement | null = null

  afterEach(() => {
    act(() => {
      root?.unmount()
    })
    container?.remove()
    root = null
    container = null
  })

  it('steps through cards and auto-advances on pass', async () => {
    const onSaveItem = vi.fn().mockResolvedValue(undefined)
    const items = [
      makeItem('1', 'UPS 输入电压', 'pending'),
      makeItem('2', '空调出风温度', 'fail'),
    ]

    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)

    act(() => {
      root!.render(
        <InspectionCardStepper
          items={items}
          canWrite={true}
          completed={false}
          isOnline={true}
          isSyncing={false}
          pendingDraftCount={1}
          pendingPhotoCount={0}
          pendingPhotoBytes={0}
          photoPreviewUrls={{}}
          toRectPending={false}
          onSaveItem={onSaveItem}
          onUploadPhotos={vi.fn().mockResolvedValue(undefined)}
          onDiscardPhoto={vi.fn().mockResolvedValue(undefined)}
          onConvertToRect={vi.fn()}
          onSyncNow={vi.fn()}
        />,
      )
    })

    expect(container.textContent).toContain('UPS 输入电压')
    expect(container.textContent).toContain('待传 1')

    const passBtn = Array.from(container.querySelectorAll('button')).find((b) => b.textContent?.includes('正常'))
    expect(passBtn).toBeTruthy()
    await act(async () => {
      passBtn!.click()
    })
    expect(onSaveItem).toHaveBeenCalledWith(items[0].raw, { result: 'pass' })
    // Auto-advanced to item 2
    expect(container.textContent).toContain('空调出风温度')
    expect(container.textContent).toContain('一键转整改单')
  })

  it('filters to failed items only', () => {
    const items = [
      makeItem('1', '配电柜指示灯', 'pass'),
      makeItem('2', '机柜理线隐患', 'fail'),
    ]

    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)

    act(() => {
      root!.render(
        <InspectionCardStepper
          items={items}
          canWrite={true}
          completed={false}
          isOnline={true}
          isSyncing={false}
          pendingDraftCount={0}
          pendingPhotoCount={0}
          pendingPhotoBytes={0}
          photoPreviewUrls={{}}
          toRectPending={false}
          onSaveItem={vi.fn().mockResolvedValue(undefined)}
          onUploadPhotos={vi.fn().mockResolvedValue(undefined)}
          onDiscardPhoto={vi.fn().mockResolvedValue(undefined)}
          onConvertToRect={vi.fn()}
          onSyncNow={vi.fn()}
        />,
      )
    })

    const failFilterBtn = Array.from(container.querySelectorAll('button')).find((b) =>
      b.textContent?.includes('仅异常'),
    )
    expect(failFilterBtn).toBeTruthy()
    act(() => {
      failFilterBtn!.click()
    })
    expect(container.textContent).toContain('机柜理线隐患')
    expect(container.textContent).toContain('第 1 / 1 项')
  })
  it('keeps a filtered item focused until save confirms, then focuses the next stable ID', async () => {
    let release!: () => void
    const onSaveItem = vi.fn(() => new Promise<void>((resolve) => { release = resolve }))
    const initial = [makeItem('1', 'First fixture', 'pending'), makeItem('2', 'Second fixture', 'pending'), makeItem('3', 'Third fixture', 'pending')]
    container = document.createElement('div'); document.body.appendChild(container); root = createRoot(container)
    const render = (items: MergedInspectionItem[]) => root!.render(<InspectionCardStepper items={items} canWrite completed={false} isOnline isSyncing={false} pendingDraftCount={1} pendingPhotoCount={0} pendingPhotoBytes={0} photoPreviewUrls={{}} toRectPending={false} onSaveItem={onSaveItem} onUploadPhotos={async()=>undefined} onDiscardPhoto={async()=>undefined} onConvertToRect={()=>undefined} onSyncNow={()=>undefined}/>)
    act(() => render(initial))
    act(() => { const filter=[...container!.querySelectorAll('button')].find((button)=>button.textContent?.includes('仅未检')); filter!.click() })
    act(() => { const pass=[...container!.querySelectorAll('button')].find((button)=>button.textContent?.includes('正常')); pass!.click() })
    act(() => render([makeItem('1', 'First fixture', 'pass'),initial[1],initial[2]]))
    expect(container.textContent).toContain('First fixture')
    expect(container.textContent).not.toContain('Second fixture')
    await act(async () => release())
    expect(container.textContent).toContain('Second fixture')
    expect(container.textContent).not.toContain('Third fixture')
  })

})
