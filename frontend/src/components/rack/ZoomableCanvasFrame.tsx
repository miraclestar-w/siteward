import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Maximize2, Minimize2, RotateCcw, ZoomIn, ZoomOut } from 'lucide-react'
import { TransformComponent, TransformWrapper, type ReactZoomPanPinchRef } from 'react-zoom-pan-pinch'

interface Props {
  title: string
  subtitle?: string
  actions?: ReactNode
  children: ReactNode
}

/**
 * Provides smooth mouse-drag panning, wheel/pinch zoom, and a fullscreen lightbox viewer
 * powered by react-zoom-pan-pinch, suppressing accidental clicks when panning (>5px drag).
 */
export function ZoomableCanvasFrame({ title, subtitle, actions, children }: Props) {
  const [fullscreen, setFullscreen] = useState(false)
  const [scalePct, setScalePct] = useState(100)
  const [dragging, setDragging] = useState(false)
  const tfRef = useRef<ReactZoomPanPinchRef | null>(null)
  const dragOrigin = useRef<{ x: number; y: number } | null>(null)
  const draggedRef = useRef(false)

  useEffect(() => {
    setScalePct(fullscreen ? 120 : 100)
  }, [fullscreen])

  useEffect(() => {
    if (!fullscreen) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setFullscreen(false)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [fullscreen])

  const renderControls = (isModal: boolean) => (
    <div className="flex flex-wrap items-center gap-1.5 text-xs">
      {actions}
      <div
        className="inline-flex items-center border"
        style={{ background: 'var(--surface)', borderColor: 'var(--border)' }}
      >
        <button
          type="button"
          onClick={() => tfRef.current?.zoomOut(0.25)}
          className="px-2 py-1 hover:opacity-80 cursor-pointer"
          title="缩小"
          aria-label="缩小"
        >
          <ZoomOut size={12} />
        </button>
        <span className="px-2 font-mono text-[11px] min-w-[44px] text-center" style={{ color: 'var(--text-2)' }}>
          {scalePct}%
        </span>
        <button
          type="button"
          onClick={() => tfRef.current?.zoomIn(0.25)}
          className="px-2 py-1 hover:opacity-80 cursor-pointer"
          title="放大"
          aria-label="放大"
        >
          <ZoomIn size={12} />
        </button>
        <button
          type="button"
          onClick={() => tfRef.current?.resetTransform()}
          className="px-2 py-1 border-l hover:opacity-80 cursor-pointer"
          style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}
          title="重置视角"
          aria-label="重置视角"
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

  const renderPanZoomViewport = (initialScale: number, containerClass: string) => (
    <div
      className={containerClass}
      style={{ background: '#090b0f', borderColor: 'var(--border)', cursor: dragging ? 'grabbing' : 'grab' }}
      onPointerDown={(e) => {
        dragOrigin.current = { x: e.clientX, y: e.clientY }
        draggedRef.current = false
        setDragging(true)
      }}
      onPointerMove={(e) => {
        if (!dragOrigin.current) return
        if (Math.hypot(e.clientX - dragOrigin.current.x, e.clientY - dragOrigin.current.y) > 5) {
          draggedRef.current = true
        }
      }}
      onPointerUp={() => {
        dragOrigin.current = null
        setDragging(false)
      }}
      onPointerCancel={() => {
        dragOrigin.current = null
        setDragging(false)
      }}
      onClickCapture={(e) => {
        if (draggedRef.current) {
          e.stopPropagation()
          e.preventDefault()
          draggedRef.current = false
        }
      }}
    >
      <TransformWrapper
        key={fullscreen ? 'modal' : 'inline'}
        ref={tfRef}
        initialScale={initialScale}
        minScale={0.65}
        maxScale={3.5}
        wheel={{ step: 0.14 }}
        panning={{ velocityDisabled: true }}
        doubleClick={{ mode: 'zoomIn', step: 0.4 }}
        onTransform={(_, st) => setScalePct(Math.round(st.scale * 100))}
      >
        <TransformComponent
          wrapperStyle={{ width: '100%', height: '100%' }}
          contentStyle={{ width: '100%' }}
        >
          {children}
        </TransformComponent>
      </TransformWrapper>
    </div>
  )

  return (
    <div className="space-y-2.5">
      <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
        <span className="font-mono text-[11px] truncate" style={{ color: 'var(--text-3)' }}>
          {subtitle || title} · 鼠标按住可拖动 · 滚轮缩放
        </span>
        {renderControls(false)}
      </div>

      {!fullscreen && renderPanZoomViewport(1, 'border overflow-hidden h-[280px] sm:h-[360px]')}

      {fullscreen && (
        <div
          className="fixed inset-0 z-50 bg-black/85 backdrop-blur-sm p-1.5 sm:p-6 flex items-center justify-center"
          onClick={() => setFullscreen(false)}
        >
          <div
            className="w-full max-w-[1380px] h-[94vh] sm:h-[88vh] min-w-0 dcim-card flex flex-col overflow-hidden"
            onClick={(e) => e.stopPropagation()}
          >
            <div
              className="px-4 py-3 border-b flex flex-wrap items-center justify-between gap-3 shrink-0"
              style={{ background: 'var(--surface)', borderColor: 'var(--border)' }}
            >
              <div>
                <div className="text-sm font-semibold">{title}</div>
                <div className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
                  鼠标左键拖动平移 · 滚轮/按钮缩放 · 点击机柜或设备节点可查看详情
                </div>
              </div>
              {renderControls(true)}
            </div>

            {renderPanZoomViewport(1.2, 'flex-1 overflow-hidden border-0')}
          </div>
        </div>
      )}
    </div>
  )
}
