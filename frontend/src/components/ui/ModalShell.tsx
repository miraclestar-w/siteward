import { useEffect, useRef, type ReactNode } from 'react'
import { X } from 'lucide-react'

interface ModalShellProps {
  title: ReactNode
  subtitle?: ReactNode
  maxWidthClass?: string
  onClose: () => void
  children: ReactNode
}

/**
 * Unified modal overlay shell with backdrop click-to-close, Escape key dismiss,
 * and responsive max-height scrolling.
 */
export function ModalShell({
  title,
  subtitle,
  maxWidthClass = 'max-w-2xl',
  onClose,
  children,
}: ModalShellProps) {
  const panel = useRef<HTMLDivElement>(null)
  const titleId = useRef(`modal-title-${Math.random().toString(36).slice(2)}`)
  useEffect(() => {
    const previous = document.activeElement instanceof HTMLElement ? document.activeElement : null
    panel.current?.focus()
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
      if (e.key === 'Tab' && panel.current) {
        const elements = [...panel.current.querySelectorAll<HTMLElement>('button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), a[href], [tabindex="0"]')]
        const first = elements[0], last = elements[elements.length - 1]
        if (!first) { e.preventDefault(); panel.current.focus() }
        else if (e.shiftKey && (document.activeElement === first || document.activeElement === panel.current)) { e.preventDefault(); last.focus() }
        else if (!e.shiftKey && (document.activeElement === last || document.activeElement === panel.current)) { e.preventDefault(); first.focus() }
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => { window.removeEventListener('keydown', onKeyDown); previous?.focus() }
  }, [onClose])

  return (
    <div
      className="fixed inset-0 z-50 bg-black/75 flex items-center justify-center p-4"
      onClick={onClose}
      role="dialog"
      aria-modal="true"
      aria-labelledby={titleId.current}
    >
      <div
        ref={panel}
        tabIndex={-1}
        className={`dcim-card p-5 w-full ${maxWidthClass} space-y-4 text-xs max-h-[85vh] overflow-y-auto`}
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0">
            <div id={titleId.current} className="text-sm font-semibold">{title}</div>
            {subtitle && (
              <div className="text-[11px] font-mono mt-0.5" style={{ color: 'var(--text-3)' }}>
                {subtitle}
              </div>
            )}
          </div>
          <button type="button" onClick={onClose} className="sw-btn-ghost p-1 shrink-0" aria-label="关闭弹窗">
            <X size={14} />
          </button>
        </div>
        {children}
      </div>
    </div>
  )
}
