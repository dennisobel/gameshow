// The Live board's data, fetched by one shared poller however many panels show it.
//
// Every panel that wants the board subscribes; the first subscriber starts a poll every
// 15 seconds and the last one to leave stops it. Nothing is fetched while the tab is in
// the background, and a fresh copy is fetched the moment it comes back.
import { useEffect, useState } from 'react'
import { api } from '@/api/client'
import type { ApiLive, ApiRecord } from '@/api/types'

const EVERY = 15_000

type Snapshot = { board: ApiLive | null; failed: boolean }
let snapshot: Snapshot = { board: null, failed: false }
const listeners = new Set<(s: Snapshot) => void>()
let timer: number | null = null
let inFlight = false

function publish(next: Snapshot) {
  snapshot = next
  for (const l of listeners) l(snapshot)
}

async function load() {
  if (inFlight || document.visibilityState === 'hidden') return
  inFlight = true
  try {
    publish({ board: await api.live(), failed: false })
  } catch {
    // Keep showing the last good board; only say it failed if there never was one.
    publish({ board: snapshot.board, failed: snapshot.board === null })
  } finally {
    inFlight = false
  }
}

const onVisible = () => {
  if (document.visibilityState === 'visible') void load()
}

function subscribe(listener: (s: Snapshot) => void) {
  listeners.add(listener)
  if (listeners.size === 1) {
    void load()
    timer = window.setInterval(() => void load(), EVERY)
    document.addEventListener('visibilitychange', onVisible)
  }
  return () => {
    listeners.delete(listener)
    if (listeners.size === 0 && timer !== null) {
      window.clearInterval(timer)
      timer = null
      document.removeEventListener('visibilitychange', onVisible)
    }
  }
}

/** The Live board, kept fresh while anything on screen shows it. */
export function useLiveBoard(active = true): Snapshot {
  const [s, setS] = useState(snapshot)
  useEffect(() => (active ? subscribe(setS) : undefined), [active])
  return s
}

/** This player's own record, read once when shown; null until it arrives or if it cannot be read. */
export function useMyRecord(active: boolean): ApiRecord | null {
  const [record, setRecord] = useState<ApiRecord | null>(null)
  useEffect(() => {
    if (!active) return
    let cancelled = false
    api
      .myRecord()
      .then((r) => !cancelled && setRecord(r))
      .catch(() => {})
    return () => {
      cancelled = true
    }
  }, [active])
  return record
}

/** "just now", "4 min ago", "2 h ago", "3 d ago". */
export function ago(iso: string, now = Date.now()): string {
  const s = Math.max(0, (now - new Date(iso).getTime()) / 1000)
  if (s < 60) return 'just now'
  if (s < 3600) return `${Math.floor(s / 60)} min ago`
  if (s < 86400) return `${Math.floor(s / 3600)} h ago`
  return `${Math.floor(s / 86400)} d ago`
}
