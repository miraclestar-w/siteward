import { useEffect, useRef, useState } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import { api } from './client'
import type { EventItem } from './types'

interface WSMessage {
  type: 'event' | 'status' | 'drill_reset'
  payload: unknown
}

// Authenticated single WebSocket connection with per-room subscriptions and rAF + cooldown batching
// to prevent self-DDoS during link flapping storms.
export function useLiveWS(enabled: boolean, subscribedRoomId?: string) {
  const qc = useQueryClient()
  const [connected, setConnected] = useState(false)
  const wsRef = useRef<WebSocket | null>(null)
  const roomRef = useRef<string | undefined>(subscribedRoomId)

  // Manage dynamic room subscription without reconnecting socket
  useEffect(() => {
    const prev = roomRef.current
    roomRef.current = subscribedRoomId
    const ws = wsRef.current
    if (!ws || ws.readyState !== WebSocket.OPEN) return
    if (prev && prev !== subscribedRoomId) {
      ws.send(JSON.stringify({ unsub: `room:${prev}` }))
    }
    if (subscribedRoomId && subscribedRoomId !== prev) {
      ws.send(JSON.stringify({ sub: `room:${subscribedRoomId}` }))
    }
  }, [subscribedRoomId])

  useEffect(() => {
    if (!enabled) {
      setConnected(false)
      return
    }
    let closed = false
    let retryTimer: number | undefined
    let flushTimer: number | undefined
    let queue: WSMessage[] = []
    let lastOverviewInvalidated = 0
    const lastRoomInvalidated = new Map<string,number>()

    const flushBatch = () => {
      flushTimer = undefined
      if (queue.length === 0) return
      const batch = queue
      queue = []

      let sawEvent = false
      let sawReset = false
      const touchedRooms = new Set<string>()
      const touchedDevices = new Set<string>()

      for (const msg of batch) {
        if (msg.type === 'drill_reset') {
          sawReset = true
        } else if (msg.type === 'event' && msg.payload && typeof msg.payload === 'object') {
          sawEvent = true
          const ev = msg.payload as EventItem
          // Targeted cache prepend for open alarms list (no full refetch burst)
          for (const [key, old] of qc.getQueriesData<{ items: EventItem[] }>({ queryKey: ['events'] })) {
            if (!old) continue
            const severity = typeof key[1] === 'string' ? key[1] : ''
            const matching = !severity || severity === ev.severity
            const items = old.items.filter((item) => item.id !== ev.id)
            if (matching) items.push(ev)
            qc.setQueryData(key, { ...old, items: items.sort((a,b) => b.occurred_at.localeCompare(a.occurred_at)).slice(0,80) })
          }
          if (ev.location_id) touchedRooms.add(ev.location_id)
          if (ev.device_id) touchedDevices.add(ev.device_id)
        } else if (msg.type === 'status' && msg.payload && typeof msg.payload === 'object') {
          const st = msg.payload as { room_id?: string; device_id?: string }
          if (st.room_id) touchedRooms.add(st.room_id)
          if (st.device_id) touchedDevices.add(st.device_id)
        }
      }

      if (sawReset) {
        void qc.invalidateQueries({ queryKey: ['events'] })
        void qc.invalidateQueries({ queryKey: ['room-view'] })
        void qc.invalidateQueries({ queryKey: ['device-view'] })
      } else {
        for (const rid of touchedRooms) {
          if (Date.now() - (lastRoomInvalidated.get(rid) ?? 0) > 5000) {
            lastRoomInvalidated.set(rid,Date.now())
            void qc.invalidateQueries({ queryKey: ['room-view', rid] })
          }
        }
        for (const did of touchedDevices) {
          void qc.invalidateQueries({ queryKey: ['device-view', did] })
        }
      }

      // Cooldown overview KPI refresh to at most once every 1.5s
      const now = Date.now()
      if ((sawEvent || sawReset) && now - lastOverviewInvalidated > 1500) {
        lastOverviewInvalidated = now
        void qc.invalidateQueries({ queryKey: ['overview'] })
      }
    }

    const connect = async () => {
      if (closed) return
      try {
        const { ticket } = await api.wsTicket()
        if (closed) return
        const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
        const ws = new WebSocket(`${proto}//${window.location.host}/api/v1/ws?ticket=${encodeURIComponent(ticket)}`)
        wsRef.current = ws

        ws.onopen = () => {
          if (closed || wsRef.current !== ws) { ws.close(); return }
          setConnected(true)
          if (roomRef.current) {
            ws.send(JSON.stringify({ sub: `room:${roomRef.current}` }))
          }
          // Single recovery sync on reconnect
          void qc.invalidateQueries({ queryKey: ['overview'] })
          void qc.invalidateQueries({ queryKey: ['events'] })
        }

        ws.onclose = () => {
          if (closed || wsRef.current !== ws) return
          wsRef.current = null
          setConnected(false)
          if (!closed) {
            retryTimer = window.setTimeout(() => void connect(), 3000)
          }
        }

        ws.onmessage = (e) => {
          if (closed || wsRef.current !== ws) return
          try {
            queue.push(JSON.parse(String(e.data)) as WSMessage)
            if (!flushTimer) {
              flushTimer = window.setTimeout(flushBatch, 180)
            }
          } catch {
            // ignore malformed frame
          }
        }
      } catch {
        setConnected(false)
        if (!closed) {
          retryTimer = window.setTimeout(() => void connect(), 4000)
        }
      }
    }

    void connect()
    return () => {
      closed = true
      if (retryTimer) window.clearTimeout(retryTimer)
      if (flushTimer) window.clearTimeout(flushTimer)
      wsRef.current?.close()
      wsRef.current = null
    }
  }, [enabled, qc])

  return connected
}
