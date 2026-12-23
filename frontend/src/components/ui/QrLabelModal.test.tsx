import { act } from 'react'
import { createRoot, type Root } from 'react-dom/client'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { QrLabelModal } from './QrLabelModal'

describe('QrLabelModal', () => {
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

  it('renders QR SVG and deep link URL when open', () => {
    container = document.createElement('div')
    document.body.appendChild(container)
    root = createRoot(container)

    act(() => {
      root!.render(
        <QrLabelModal
          open={true}
          onClose={vi.fn()}
          code="RK-A01"
          title="核心网络柜 A01"
          subtitle="北京总部机房"
          deepLinkPath="/rooms/rm-bj?rack=rk-01"
          metaLines={['42U · 6.0 kW']}
        />,
      )
    })

    expect(container.querySelector('svg')).not.toBeNull()
    expect(container.textContent).toContain('RK-A01')
    expect(container.textContent).toContain('/rooms/rm-bj?rack=rk-01')
  })
})
