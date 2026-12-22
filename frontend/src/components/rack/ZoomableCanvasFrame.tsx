import { useEffect, useState, type ReactNode } from 'react'
import { Maximize2, Minimize2, RotateCcw, ZoomIn, ZoomOut } from 'lucide-react'

interface Props {
  title: string
  subtitle?: string
  actions?: ReactNode
  children: ReactNode
}

/**
 * Provides inline zoom controls and a fullscreen lightbox viewer for dense architectural
 * floorplans and electrical routing diagrams without duplicating SVG pattern IDs.
 */
export function ZoomableCanvasFrame({ title, subtitle, actions, children }: Props) {
  const [inlineZoom, setInlineZoom] = useState(1)
  const [fullscreen, setFullscreen] = useState(false)
  const [modalZoom, setModalZoom] = useState(1.35)

  useEffect(() => {
    if (!fullscreen) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setFullscreen(false)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [fullscreen])

  const stepZoom = (cur: number, delta: number, min: number, max: number) =>
    Math.min(max, Math.max(min, Number((cur + delta).toFixed(2))))

  const renderControls = (isModal: boolean) => {
    const z = isModal ? modalZoom : inlineZoom
    const setZ = isModal ? setModalZoom : setInlineZoom
    const resetVal = isModal ? 1.35 : 1
    return (
      <div className="flex flex-wrap items-center gap-1.5 text-xs">
        {actions}
        <div
          className="inline-flex items-center border"
          style={{ background: 'var(--surface)', borderColor: 'var(--border)' }}
        >
          <button
            type="button"
            onClick={() => setZ((v) => stepZoom(v, -0.25, 0.75, 2.8))}
            className="px-2 py-1 hover:opacity-80 cursor-pointer"
            title="缩小"
            aria-label="缩小"
          >
            <ZoomOut size={12} />
          </button>
          <span className="px-2 font-mono text-[11px] min-w-[44px] text-center" style={{ color: 'var(--text-2)' }}>
            {Math.round(z * 100)}%
          </span>
          <button
            type="button"
            onClick={() => setZ((v) => stepZoom(v, 0.25, 0.75, 2.8))}
            className="px-2 py-1 hover:opacity-80 cursor-pointer"
            title="放大"
            aria-label="放大"
          >
            <ZoomIn size={12} />
          </button>
          <button
            type="button"
            onClick={() => setZ(resetVal)}
            className="px-2 py-1 border-l hover:opacity-80 cursor-pointer"
            style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}
            title="重置比例"
            aria-label="重置比例"
          >
            <RotateCcw size={11} />
          </button>
        </div>

        <button
          type="button"
          onClick={() => setFullscreen((v) => !v)}
          className="sw-btn-ghost py-1 px-2 inline-flex items-center gap-1"
          title={isModal ? '退出全屏 (Esc)' : '放大全屏查看'}
        >
          {isModal ? <Minimize2 size={12} /> : <Maximize2 size={12} />}
          <span>{isModal ? '退出全屏' : '放大全屏'}</span>
        </button>
      </div>
    )
  }

  return (
    <div className="space-y-2.5">
      <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
        <div className="min-w-0">
          <span className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
            {subtitle || title}
          </span>
        </div>
        {renderControls(false)}
      </div>

      {!fullscreen && (
        <div
          className="overflow-auto border max-h-[430px]"
          style={{ background: '#090b0f', borderColor: 'var(--border)' }}
          onWheel={(e) => {
            if (e.ctrlKey || e.metaKey) {
              e.preventDefault()
              setInlineZoom((v) => stepZoom(v, e.deltaY < 0 ? 0.15 : -0.15, 0.75, 2.5))
            }
          }}
        >
          <div style={{ width: `${inlineZoom * 100}%`, minWidth: '100%' }}>{children}</div>
        </div>
      )}

      {fullscreen && (
        <div
          className="fixed inset-0 z-50 bg-black/85 backdrop-blur-sm p-4 sm:p-6 flex items-center justify-center"
          onClick={() => setFullscreen(false)}
        >
          <div
            className="w-full max-w-[1380px] h-[88vh] dcim-card flex flex-col overflow-hidden"
            onClick={(e) => e.stopPropagation()}
          >
            <div
              className="px-4 py-3 border-b flex flex-wrap items-center justify-between gap-3 shrink-0"
              style={{ background: 'var(--surface)', borderColor: 'var(--border)' }}
            >
              <div>
                <div className="text-sm font-semibold">{title}</div>
                {subtitle && (
                  <div className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
                    {subtitle} · 支持 +/- 或 Ctrl+滚轮缩放，点击机柜/设备可直达详情
                  </div>
                )}
              </div>
              {renderControls(true)}
            </div>

            <div
              className="flex-1 overflow-auto p-4"
              style={{ background: '#07090d' }}
              onWheel={(e) => {
                if (e.ctrlKey || e.metaKey) {
                  e.preventDefault()
                  setModalZoom((v) => stepZoom(v, e.deltaY < 0 ? 0.15 : -0.15, 0.85, 3))
                }
              }}
            >
              <div style={{ width: `${modalZoom * 100}%`, minWidth: '720px', margin: '0 auto' }}>{children}</div>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
