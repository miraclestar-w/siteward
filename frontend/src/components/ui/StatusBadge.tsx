// Accessible status indicator pairing AGENTS.md colors with distinct geometric shapes for color-blind clarity.
interface Props {
  status: 'online' | 'healthy' | 'warning' | 'degraded' | 'critical' | 'unreachable' | 'offline' | 'unknown' | 'maintenance'
  label?: string
  pulse?: boolean
  wrap?: boolean
}

export function StatusBadge({ status, label, pulse = false, wrap = false }: Props) {
  let color = 'text-slate-400'
  let bg = 'bg-slate-500/12'
  let border = 'border-slate-500/30'
  let symbol = '○'
  let text = label || status

  if (status === 'online' || status === 'healthy') {
    color = 'text-emerald-400'
    bg = 'bg-emerald-500/12'
    border = 'border-emerald-500/35'
    symbol = '●'
    if (!label) text = '正常'
  } else if (status === 'warning' || status === 'degraded') {
    color = 'text-amber-400'
    bg = 'bg-amber-500/12'
    border = 'border-amber-500/35'
    symbol = '▲'
    if (!label) text = '警告'
  } else if (status === 'critical' || status === 'unreachable') {
    color = 'text-rose-400'
    bg = 'bg-rose-500/14'
    border = 'border-rose-500/40'
    symbol = '◆'
    if (!label) text = '严重'
  } else if (!label) {
    text = status === 'unknown' ? '未知' : status === 'maintenance' ? '维护中' : '离线'
  }

  return (
    <span className={`inline-flex items-center gap-1.5 px-2 py-0.5 border text-[11px] font-mono ${wrap ? 'whitespace-normal break-words max-w-full' : 'whitespace-nowrap shrink-0'} ${bg} ${border} ${color} ${pulse ? 'alarm-glow' : ''}`}>
      <span aria-hidden="true">{symbol}</span>
      <span>{text}</span>
    </span>
  )
}
