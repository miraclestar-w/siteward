import { useEffect, useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Search } from 'lucide-react'
import { api } from '../../api/client'

interface Props {
  open: boolean
  onClose: () => void
  onPickRoom: (roomId: string) => void
  onPickDevice: (deviceId: string) => void
}

export function CommandPalette({ open, onClose, onPickRoom, onPickDevice }: Props) {
  const [query, setQuery] = useState('')
  const { data: locData } = useQuery({ queryKey: ['locations'], queryFn: api.locationsTree, enabled: open })
  const { data: devData } = useQuery({ queryKey: ['devices-all'], queryFn: () => api.devices(), enabled: open })

  useEffect(() => {
    if (!open) setQuery('')
  }, [open])

  const results = useMemo(() => {
    const q = query.trim().toLowerCase()
    const rooms = (locData?.rooms ?? [])
      .filter((r) => !q || r.name.toLowerCase().includes(q) || r.code.toLowerCase().includes(q))
      .slice(0, 4)
    const devs = (devData?.items ?? [])
      .filter(
        (d) =>
          !q ||
          d.name.toLowerCase().includes(q) ||
          d.mgmt_ip.toLowerCase().includes(q) ||
          d.asset_tag.toLowerCase().includes(q) ||
          (d.model ?? '').toLowerCase().includes(q),
      )
      .slice(0, 8)
    return { rooms, devs }
  }, [query, locData, devData])

  if (!open) return null

  return (
    <div
      className="fixed inset-0 bg-black/60 backdrop-blur-xs z-50 flex items-start justify-center pt-8 sm:pt-20 p-3 sm:p-4"
      onClick={onClose}
    >
      <div
        className="dcim-card w-full max-w-lg min-w-0 overflow-hidden shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="px-3.5 sm:px-4 py-3 border-b flex items-center gap-2.5 min-w-0" style={{ borderColor: 'var(--border)' }}>
          <Search size={15} className="shrink-0" style={{ color: 'var(--text-3)' }} />
          <input
            autoFocus
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Escape') onClose()
            }}
            placeholder="搜索机房、设备名、管理 IP 或型号..."
            className="flex-1 min-w-0 bg-transparent text-sm outline-none"
            style={{ color: 'var(--text)' }}
          />
          <button
            type="button"
            onClick={onClose}
            className="text-[11px] font-mono px-2 py-1 dcim-subcard shrink-0 cursor-pointer"
            style={{ color: 'var(--text-3)' }}
          >
            关闭
          </button>
        </div>

        <div className="max-h-80 overflow-y-auto p-2 space-y-3 text-xs">
          {results.rooms.length > 0 && (
            <div>
              <div className="px-2.5 py-1 text-[11px] font-medium" style={{ color: 'var(--text-3)' }}>
                机房
              </div>
              {results.rooms.map((rm) => (
                <button
                  key={rm.id}
                  onClick={() => {
                    onPickRoom(rm.id)
                    onClose()
                  }}
                  className="w-full px-2.5 py-2 flex items-center justify-between cursor-pointer hover:bg-[var(--surface-2)] transition text-left"
                >
                  <span className="font-medium">{rm.name}</span>
                  <span className="font-mono text-[11px]" style={{ color: 'var(--text-3)' }}>
                    {rm.code} · {rm.rack_count} 柜
                  </span>
                </button>
              ))}
            </div>
          )}

          {results.devs.length > 0 && (
            <div>
              <div className="px-2.5 py-1 text-[11px] font-medium" style={{ color: 'var(--text-3)' }}>
                设备与传感器
              </div>
              {results.devs.map((d) => (
                <button
                  key={d.id}
                  onClick={() => {
                    onPickDevice(d.id)
                    onClose()
                  }}
                  className="w-full px-2.5 py-2 flex items-center justify-between cursor-pointer hover:bg-[var(--surface-2)] transition text-left"
                >
                  <div>
                    <div className="font-medium">{d.name}</div>
                    <div className="text-[11px] font-mono" style={{ color: 'var(--text-3)' }}>
                      {d.vendor} {d.model}
                    </div>
                  </div>
                  <span className="font-mono text-[11px]" style={{ color: 'var(--text-2)' }}>
                    {d.mgmt_ip || d.asset_tag}
                  </span>
                </button>
              ))}
            </div>
          )}

          {results.rooms.length === 0 && results.devs.length === 0 && (
            <div className="py-8 text-center" style={{ color: 'var(--text-3)' }}>
              没有匹配的机房或设备
            </div>
          )}
        </div>
      </div>
    </div>
  )
}
