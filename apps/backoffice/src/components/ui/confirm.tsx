import { createContext, useCallback, useContext, useRef, useState, type ReactNode } from 'react'
import { AlertDialog } from 'radix-ui'
import { WarningIcon } from '@phosphor-icons/react'
import { Button } from './button'

export interface ConfirmOptions {
  title: string
  body?: ReactNode
  confirmLabel?: string
  cancelLabel?: string
  /** "danger" for something that takes a question out of play or throws work away. */
  tone?: 'default' | 'danger'
}

type Ask = (options: ConfirmOptions) => Promise<boolean>

const ConfirmContext = createContext<Ask | null>(null)

/**
 * `const ok = await confirm({ title: ... })`. An accessible alertdialog that names what
 * is about to happen, with the safe choice focused first.
 */
export function ConfirmProvider({ children }: { children: ReactNode }) {
  const [options, setOptions] = useState<ConfirmOptions | null>(null)
  const resolver = useRef<((ok: boolean) => void) | null>(null)

  const ask = useCallback<Ask>((o) => {
    // A second question while one is open means the first was abandoned.
    resolver.current?.(false)
    setOptions(o)
    return new Promise<boolean>((resolve) => {
      resolver.current = resolve
    })
  }, [])

  const settle = (ok: boolean) => {
    resolver.current?.(ok)
    resolver.current = null
    setOptions(null)
  }

  return (
    <ConfirmContext.Provider value={ask}>
      {children}
      <AlertDialog.Root open={options !== null} onOpenChange={(open) => !open && settle(false)}>
        <AlertDialog.Portal>
          <AlertDialog.Overlay className="fixed inset-0 z-[60] bg-page/80 backdrop-blur-[3px] data-[state=open]:animate-[fade-in_0.15s_ease-out]" />
          <AlertDialog.Content className="fixed left-1/2 top-1/2 z-[70] w-[calc(100vw-2rem)] max-w-md -translate-x-1/2 -translate-y-1/2 rounded-2xl border border-line-strong bg-surface p-5 shadow-[0_30px_80px_-20px_rgba(0,0,0,0.8)] outline-none data-[state=open]:animate-[rise-in_0.2s_var(--ease-out-expo)]">
            <div className="flex items-start gap-3">
              {options?.tone === 'danger' && (
                <span className="mt-0.5 grid size-9 shrink-0 place-items-center rounded-full bg-critical/15 text-error-text">
                  <WarningIcon size={20} weight="fill" aria-hidden="true" />
                </span>
              )}
              <div className="min-w-0">
                <AlertDialog.Title className="text-lg font-extrabold text-ink">{options?.title}</AlertDialog.Title>
                <AlertDialog.Description asChild>
                  <div className="mt-1.5 text-sm leading-relaxed text-ink-soft">{options?.body ?? 'Are you sure?'}</div>
                </AlertDialog.Description>
              </div>
            </div>
            <div className="mt-5 flex flex-wrap justify-end gap-2">
              <AlertDialog.Cancel asChild>
                <Button variant="secondary">{options?.cancelLabel ?? 'Cancel'}</Button>
              </AlertDialog.Cancel>
              <AlertDialog.Action asChild>
                <Button variant={options?.tone === 'danger' ? 'dangerSolid' : 'primary'} onClick={() => settle(true)}>
                  {options?.confirmLabel ?? 'Continue'}
                </Button>
              </AlertDialog.Action>
            </div>
          </AlertDialog.Content>
        </AlertDialog.Portal>
      </AlertDialog.Root>
    </ConfirmContext.Provider>
  )
}

export function useConfirm(): Ask {
  const c = useContext(ConfirmContext)
  if (!c) throw new Error('useConfirm must be used inside <ConfirmProvider>')
  return c
}
