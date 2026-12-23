import { useMemo, useState } from 'react'
import { Check, Copy, Download, Printer, QrCode } from 'lucide-react'
import { renderQrSvg } from '../../lib/qrcode'
import { downloadBlob } from '../../lib/download'
import { ModalShell } from './ModalShell'

interface Props {
  open: boolean
  title: string
  subtitle?: string
  code: string
  deepLinkPath: string
  metaLines?: string[]
  onClose: () => void
}

export function QrLabelModal({
  open,
  title,
  subtitle,
  code,
  deepLinkPath,
  metaLines = [],
  onClose,
}: Props) {
  const [copied, setCopied] = useState(false)

  const fullUrl = useMemo(() => {
    if (typeof window === 'undefined') return deepLinkPath
    const origin = window.location.origin
    return deepLinkPath.startsWith('http') ? deepLinkPath : `${origin}${deepLinkPath}`
  }, [deepLinkPath])

  const qrSvg = useMemo(() => {
    if (!open) return ''
    try {
      return renderQrSvg(fullUrl)
    } catch {
      return renderQrSvg(deepLinkPath)
    }
  }, [open, fullUrl, deepLinkPath])

  const svgDataUrl = useMemo(() => {
    if (!qrSvg) return ''
    return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(qrSvg)}`
  }, [qrSvg])

  const handleCopy = async () => {
    try {
      await navigator.clipboard.writeText(fullUrl)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 1800)
    } catch {
      // Clipboard blocked
    }
  }

  const handleDownload = () => {
    if (!qrSvg) return
    const safeName = (code || title || 'siteward-qr').replace(/[^a-zA-Z0-9_-]/g, '_')
    downloadBlob(qrSvg, `siteward-qr-${safeName}.svg`, 'image/svg+xml;charset=utf-8')
  }

  const handlePrint = () => {
    const win = window.open('', '_blank', 'width=420,height=520')
    if (!win) return
    const esc = (s: string) =>
      s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
    const metaHtml = metaLines.map((m) => `<div class="meta">${esc(m)}</div>`).join('')
    win.document.write(`<!doctype html><html><head><meta charset="utf-8"/><title>${esc(code)} · SiteWard 标签</title>
<style>
  body{margin:0;padding:16px;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;color:#0f172a;background:#fff}
  .card{width:300px;border:2px solid #0f172a;padding:14px;display:flex;flex-direction:column;align-items:center;gap:8px}
  .brand{font-size:10px;letter-spacing:1.4px;text-transform:uppercase;color:#475569;font-weight:700}
  .code{font-family:ui-monospace,monospace;font-size:18px;font-weight:800}
  .title{font-size:13px;font-weight:600;text-align:center}
  .qr{width:200px;height:200px}
  .meta{font-size:11px;color:#334155;font-family:ui-monospace,monospace}
  .url{font-size:9px;color:#64748b;word-break:break-all;text-align:center;font-family:ui-monospace,monospace}
</style></head><body>
  <div class="card">
    <div class="brand">SITEWARD 机房治理标签</div>
    <div class="code">${esc(code)}</div>
    <div class="title">${esc(title)}${subtitle ? ' · ' + esc(subtitle) : ''}</div>
    <div class="qr">${qrSvg}</div>
    ${metaHtml}
    <div class="url">${esc(fullUrl)}</div>
  </div>
  <script>window.onload=function(){window.print()}</script>
</body></html>`)
    win.document.close()
  }

  if (!open) return null

  return (
    <ModalShell
      onClose={onClose}
      title="扫码直达标签（二维码 / NFC 深链）"
      subtitle={`${code} · ${title}`}
      maxWidthClass="max-w-md"
    >
      <div className="space-y-4 text-xs">
        <div className="flex flex-col items-center gap-3 p-4 border bg-white text-slate-900" style={{ borderColor: 'var(--border)' }}>
          <div className="flex items-center gap-1.5 text-[11px] font-mono uppercase tracking-wider text-slate-500">
            <QrCode size={13} />
            <span>SITEWARD FIELD TAG</span>
          </div>
          {svgDataUrl && (
            <img
              src={svgDataUrl}
              alt={`QR ${code}`}
              className="w-48 h-48 block border border-slate-200"
            />
          )}
          <div className="text-center space-y-0.5">
            <div className="font-mono font-bold text-base text-slate-900">{code}</div>
            <div className="font-semibold text-xs text-slate-700">
              {title}
              {subtitle ? ` · ${subtitle}` : ''}
            </div>
            {metaLines.map((line, i) => (
              <div key={i} className="font-mono text-[11px] text-slate-500">
                {line}
              </div>
            ))}
          </div>
        </div>

        <div className="dcim-subcard p-2.5 space-y-1">
          <div className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
            扫码 / NFC 写入深链地址（手机打开直达对应机柜或设备）
          </div>
          <div className="font-mono text-[11px] break-all select-all" style={{ color: 'var(--text-2)' }}>
            {fullUrl}
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-end gap-2">
          <button type="button" onClick={() => void handleCopy()} className="sw-btn-ghost">
            {copied ? <Check size={13} className="text-emerald-400" /> : <Copy size={13} />}
            <span>{copied ? '已复制链接' : '复制直达链接'}</span>
          </button>
          <button type="button" onClick={handleDownload} className="sw-btn-ghost">
            <Download size={13} />
            <span>下载 SVG</span>
          </button>
          <button type="button" onClick={handlePrint} className="sw-btn">
            <Printer size={13} />
            <span>打印标签</span>
          </button>
        </div>
      </div>
    </ModalShell>
  )
}
