interface RadialGaugeProps {
  value: number
  label: string
  sublabel: string
  color?: string
}

export function RadialGauge({ value, label, sublabel, color = '#6366f1' }: RadialGaugeProps) {
  const clamped = Math.max(0, Math.min(100, value || 0))
  const arcLen = 169.6 // semicircle radius 54 -> pi * 54
  const dashOffset = arcLen * (1 - clamped / 100)

  return (
    <div className="dcim-subcard p-4 flex flex-col items-center">
      <svg width="144" height="92" viewBox="0 0 144 92">
        <path
          d="M 18 78 A 54 54 0 0 1 126 78"
          fill="none"
          stroke="var(--chart-grid)"
          strokeWidth="10"
          strokeLinecap="butt"
        />
        <path
          d="M 18 78 A 54 54 0 0 1 126 78"
          fill="none"
          stroke={color}
          strokeWidth="10"
          strokeLinecap="butt"
          strokeDasharray={arcLen}
          strokeDashoffset={dashOffset}
          style={{ transition: 'stroke-dashoffset 0.4s ease' }}
        />
        <text
          x="72"
          y="65"
          textAnchor="middle"
          fill="var(--text)"
          fontSize="21"
          fontWeight="600"
          fontFamily="ui-monospace, monospace"
        >
          {clamped.toFixed(0)}%
        </text>
        <text x="72" y="84" textAnchor="middle" fill="var(--text-3)" fontSize="11">
          {label}
        </text>
      </svg>
      <div className="text-[11px] font-mono mt-1" style={{ color: 'var(--text-2)' }}>
        {sublabel}
      </div>
    </div>
  )
}
