import { useCallback, useEffect, useRef, useState } from 'react'

/** A value that settles: it follows `value` only after `ms` of it holding still. */
export function useDebounced<T>(value: T, ms: number): T {
  const [settled, setSettled] = useState(value)
  useEffect(() => {
    const t = window.setTimeout(() => setSettled(value), ms)
    return () => window.clearTimeout(t)
  }, [value, ms])
  return settled
}

export interface Resource<T> {
  data: T | undefined
  error: Error | undefined
  /** True while a request is in flight, including a reload that is replacing data already on screen. */
  loading: boolean
  reload: () => void
  setData: (next: T | ((prev: T | undefined) => T | undefined)) => void
}

/**
 * Loads something when `deps` change, and again on demand.
 *
 * It keeps the previous result on screen while the next one loads: a dashboard that
 * blanks to a skeleton on every filter change jumps about and loses the reader's
 * place. Callers dim `data` while `loading` is true instead. A request that has been
 * overtaken by a newer one is cancelled and its answer ignored.
 */
export function useResource<T>(load: (signal: AbortSignal) => Promise<T>, deps: readonly unknown[]): Resource<T> {
  const [state, setState] = useState<{ data?: T; error?: Error; loading: boolean }>({ loading: true })
  const [tick, setTick] = useState(0)
  const loadRef = useRef(load)
  loadRef.current = load

  useEffect(() => {
    const ac = new AbortController()
    setState((s) => ({ ...s, loading: true, error: undefined }))
    loadRef
      .current(ac.signal)
      .then((data) => {
        if (!ac.signal.aborted) setState({ data, loading: false })
      })
      .catch((err: unknown) => {
        if (ac.signal.aborted) return
        setState((s) => ({ ...s, error: err instanceof Error ? err : new Error(String(err)), loading: false }))
      })
    return () => ac.abort()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [...deps, tick])

  const reload = useCallback(() => setTick((t) => t + 1), [])
  const setData = useCallback((next: T | ((prev: T | undefined) => T | undefined)) => {
    setState((s) => ({ ...s, data: typeof next === 'function' ? (next as (p: T | undefined) => T | undefined)(s.data) : next }))
  }, [])
  return { data: state.data, error: state.error, loading: state.loading, reload, setData }
}

/** Sets the tab's title, as "<title> · Back office". */
export function useDocumentTitle(title: string) {
  useEffect(() => {
    const before = document.title
    document.title = title ? `${title} · Back office` : 'On The Board · Back office'
    return () => {
      document.title = before
    }
  }, [title])
}

/** Ctrl+S / Cmd+S, with the browser's own "save page" suppressed. */
export function useSaveShortcut(onSave: () => void, enabled = true) {
  const ref = useRef(onSave)
  ref.current = onSave
  useEffect(() => {
    if (!enabled) return
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey && e.key.toLowerCase() === 's') {
        e.preventDefault()
        ref.current()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [enabled])
}

/** True when the page is narrower than `px`. Used to swap a table for cards. */
export function useNarrow(px: number): boolean {
  const query = `(max-width: ${px - 1}px)`
  const [narrow, setNarrow] = useState(() => window.matchMedia(query).matches)
  useEffect(() => {
    const m = window.matchMedia(query)
    const on = () => setNarrow(m.matches)
    on()
    m.addEventListener('change', on)
    return () => m.removeEventListener('change', on)
  }, [query])
  return narrow
}
