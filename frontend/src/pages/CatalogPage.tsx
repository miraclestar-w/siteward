import { useQuery } from '@tanstack/react-query'
import { api } from '../api/client'

export function CatalogPage() {
  const { data } = useQuery({ queryKey: ['profiles'], queryFn: api.profiles })
  const items = data?.items ?? []

  return (
    <div className="space-y-5">
      <div className="dcim-card p-5 flex flex-wrap items-center justify-between gap-3">
        <h2 className="text-sm font-semibold">标准设备型号</h2>
        <span className="text-xs font-mono" style={{ color: 'var(--text-3)' }}>
          {items.length} 款
        </span>
      </div>

      <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-5">
        {items.map((p) => (
          <div key={p.id} className="dcim-card dcim-card-hover p-5 flex flex-col justify-between gap-4">
            <div className="space-y-1.5">
              <div className="flex items-center justify-between">
                <span className="px-2 py-0.5 text-[11px] font-mono dcim-subcard" style={{ color: 'var(--text-2)' }}>
                  {p.category.toUpperCase()} · {p.u_size}U
                </span>
                <span className="text-xs font-mono" style={{ color: 'var(--text-3)' }}>
                  {p.rated_power_w} W
                </span>
              </div>
              <div className="text-sm font-semibold pt-0.5">
                {p.vendor} · {p.model}
              </div>
            </div>

            {p.front_image_url && (
              <div
                className="p-3.5 border flex items-center justify-center"
                style={{
                  background: '#0a0a0c',
                  borderColor: 'var(--border)',
                }}
              >
                <img src={p.front_image_url} alt={p.model} className="max-h-14 w-auto object-contain" />
              </div>
            )}

            <div className="text-xs space-y-1 pt-2 border-t" style={{ borderColor: 'var(--border)', color: 'var(--text-2)' }}>
              {Object.entries(p.specs || {})
                .slice(0, 3)
                .map(([k, v]) => (
                  <div key={k} className="flex justify-between gap-2 font-mono text-[11px]">
                    <span style={{ color: 'var(--text-3)' }}>{k}</span>
                    <span className="truncate">{String(v)}</span>
                  </div>
                ))}
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}
