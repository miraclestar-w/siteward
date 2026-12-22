export function SiteWardLogo({
  size = 24,
  inverse = false,
}: {
  size?: number
  inverse?: boolean
}) {
  const frame = inverse ? '#040404' : '#faf8f9'
  const cutout = inverse ? '#efedef' : '#0a0a0c'
  return (
    <svg width={size} height={size} viewBox="0 0 36 36" fill="none" aria-hidden="true" className="shrink-0">
      <rect width="36" height="36" fill={frame} />
      <rect x="6" y="7" width="14" height="5" fill={cutout} />
      <rect x="22" y="7" width="8" height="5" fill="#c8303a" />
      <rect x="6" y="15" width="24" height="5" fill={cutout} />
      <rect x="6" y="23" width="10" height="6" fill={cutout} />
      <rect x="19" y="23" width="11" height="6" fill={cutout} />
    </svg>
  )
}
