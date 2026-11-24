import type { ReactNode } from 'react'
import { CircleNotchIcon, WarningCircleIcon, WifiSlashIcon } from '@phosphor-icons/react'
import { Button } from './button'
import { ApiError } from '@/api/types'
import { cn } from '@/lib/cn'

export function Spinner({ label = 'Loading', className }: { label?: string; className?: string }) {
  return (
    <span role="status" className={cn('inline-flex items-center gap-2 text-sm text-ink-muted', className)}>
      <CircleNotchIcon size={18} weight="bold" className="animate-[spin_0.8s_linear_infinite]" aria-hidden="true" />
      {label}…
    </span>
  )
}

/** A placeholder in the shape of what is coming, so the page does not jump when it arrives. */
export function Skeleton({ className }: { className?: string }) {
  return (
    <div
      aria-hidden="true"
      className={cn(
        'animate-[shimmer_2.2s_linear_infinite] rounded-lg bg-[linear-gradient(90deg,var(--color-raised)_0%,var(--color-high)_50%,var(--color-raised)_100%)] bg-[length:200%_100%]',
        className,
      )}
    />
  )
}

/** Nothing here yet, and what to do about it. */
export function EmptyState({
  icon,
  title,
  children,
  action,
  className,
}: {
  icon?: ReactNode
  title: string
  children?: ReactNode
  action?: ReactNode
  className?: string
}) {
  return (
    <div className={cn('flex flex-col items-center px-6 py-14 text-center', className)}>
      {icon && <div className="mb-4 grid size-14 place-items-center rounded-2xl bg-white/5 text-ink-muted">{icon}</div>}
      <h2 className="text-lg font-extrabold text-ink">{title}</h2>
      {children && <p className="mt-1.5 max-w-md text-sm leading-relaxed text-ink-muted text-pretty">{children}</p>}
      {action && <div className="mt-5">{action}</div>}
    </div>
  )
}

/** What a failed load looks like: what happened, in plain words, and a way to try again. */
export function ErrorState({ error, onRetry, className }: { error: Error; onRetry?: () => void; className?: string }) {
  const offline = error instanceof ApiError && error.isOffline
  const forbidden = error instanceof ApiError && error.status === 403
  return (
    <div role="alert" className={cn('flex flex-col items-center px-6 py-12 text-center', className)}>
      <div className="mb-4 grid size-14 place-items-center rounded-2xl bg-critical/12 text-error-text">
        {offline ? <WifiSlashIcon size={28} weight="bold" aria-hidden="true" /> : <WarningCircleIcon size={28} weight="bold" aria-hidden="true" />}
      </div>
      <h2 className="text-lg font-extrabold text-ink">
        {offline ? 'Cannot reach the server' : forbidden ? 'You do not have access to this' : 'That did not load'}
      </h2>
      <p className="mt-1.5 max-w-md text-sm text-ink-muted text-pretty">{error.message}</p>
      {onRetry && (
        <Button className="mt-5" onClick={onRetry}>
          Try again
        </Button>
      )}
    </div>
  )
}

/** A notice that sits in the page: something to know, not something that went wrong. */
export function Callout({
  tone = 'info',
  icon,
  title,
  children,
  action,
  className,
}: {
  tone?: 'info' | 'warning' | 'critical' | 'good'
  icon?: ReactNode
  title?: ReactNode
  children?: ReactNode
  action?: ReactNode
  className?: string
}) {
  const tones = {
    info: 'border-host/35 bg-host/8',
    warning: 'border-warning/35 bg-warning/8',
    critical: 'border-critical/45 bg-critical/10',
    good: 'border-good/40 bg-good/10',
  }
  return (
    <div role={tone === 'critical' ? 'alert' : undefined} className={cn('flex items-start gap-3 rounded-xl border px-4 py-3 text-sm', tones[tone], className)}>
      {icon && <span className="mt-0.5 shrink-0">{icon}</span>}
      <div className="min-w-0 flex-1">
        {title && <p className="font-bold text-ink">{title}</p>}
        {children && <div className={cn('text-ink-soft', title && 'mt-0.5')}>{children}</div>}
      </div>
      {action && <div className="shrink-0">{action}</div>}
    </div>
  )
}
