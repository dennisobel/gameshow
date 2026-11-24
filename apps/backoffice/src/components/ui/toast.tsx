import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { CheckCircleIcon, InfoIcon, WarningCircleIcon, XIcon } from '@phosphor-icons/react'
import { cn } from '@/lib/cn'

type Kind = 'success' | 'error' | 'info'

interface Item {
  id: number
  kind: Kind
  message: string
  detail?: ReactNode
}

interface ToastApi {
  success: (message: string, detail?: ReactNode) => void
  error: (message: string, detail?: ReactNode) => void
  info: (message: string, detail?: ReactNode) => void
}

const ToastContext = createContext<ToastApi | null>(null)

// How long each stays. An error stays longest: it is the one a person has to read, and
// it often says what to do next.
const LIFETIME: Record<Kind, number> = { success: 4000, info: 6000, error: 12000 }

const look: Record<Kind, { icon: ReactNode; ring: string }> = {
  success: { icon: <CheckCircleIcon size={20} weight="fill" className="text-good-text" aria-hidden="true" />, ring: 'border-good/40' },
  info: { icon: <InfoIcon size={20} weight="fill" className="text-host-text" aria-hidden="true" />, ring: 'border-host/40' },
  error: { icon: <WarningCircleIcon size={20} weight="fill" className="text-error-text" aria-hidden="true" />, ring: 'border-critical/50' },
}

export function ToastProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<Item[]>([])
  const next = useRef(1)
  const timers = useRef(new Map<number, number>())

  const dismiss = useCallback((id: number) => {
    window.clearTimeout(timers.current.get(id))
    timers.current.delete(id)
    setItems((list) => list.filter((t) => t.id !== id))
  }, [])

  const push = useCallback(
    (kind: Kind, message: string, detail?: ReactNode) => {
      const id = next.current++
      setItems((list) => [...list.slice(-3), { id, kind, message, detail }])
      timers.current.set(id, window.setTimeout(() => dismiss(id), LIFETIME[kind]))
    },
    [dismiss],
  )

  useEffect(() => {
    const t = timers.current
    return () => t.forEach((h) => window.clearTimeout(h))
  }, [])

  const api = useMemo<ToastApi>(
    () => ({
      success: (m, d) => push('success', m, d),
      error: (m, d) => push('error', m, d),
      info: (m, d) => push('info', m, d),
    }),
    [push],
  )

  return (
    <ToastContext.Provider value={api}>
      {children}
      {/* A polite live region: a screen reader announces a toast without taking focus
          from what the person is doing. Errors use role=alert on the item itself. */}
      <div
        aria-live="polite"
        className="pointer-events-none fixed inset-x-4 top-[4.5rem] z-[80] flex flex-col items-end gap-2 sm:inset-x-auto sm:right-4 lg:top-4"
      >
        {items.map((t) => (
          <div
            key={t.id}
            role={t.kind === 'error' ? 'alert' : 'status'}
            className={cn(
              'pointer-events-auto flex w-full max-w-sm animate-[rise-in_0.2s_var(--ease-out-expo)] items-start gap-3 rounded-xl border bg-high px-4 py-3 shadow-[0_18px_40px_-12px_rgba(0,0,0,0.7)]',
              look[t.kind].ring,
            )}
          >
            <span className="mt-0.5 shrink-0">{look[t.kind].icon}</span>
            <div className="min-w-0 flex-1 text-sm">
              <p className="font-bold text-ink">{t.message}</p>
              {t.detail && <div className="mt-1 text-[13px] text-ink-soft">{t.detail}</div>}
            </div>
            <button
              type="button"
              aria-label="Dismiss"
              onClick={() => dismiss(t.id)}
              className="-mr-1 -mt-0.5 grid size-7 shrink-0 place-items-center rounded-md text-ink-muted transition-colors hover:bg-white/8 hover:text-ink"
            >
              <XIcon size={14} weight="bold" />
            </button>
          </div>
        ))}
      </div>
    </ToastContext.Provider>
  )
}

export function useToast(): ToastApi {
  const t = useContext(ToastContext)
  if (!t) throw new Error('useToast must be used inside <ToastProvider>')
  return t
}
