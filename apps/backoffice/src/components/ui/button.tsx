import { forwardRef, type ButtonHTMLAttributes, type ReactNode } from 'react'
import { CircleNotchIcon } from '@phosphor-icons/react'
import { Link } from '@/lib/router'
import { cn } from '@/lib/cn'

type Variant = 'primary' | 'secondary' | 'ghost' | 'danger' | 'dangerSolid'
type Size = 'sm' | 'md' | 'lg'

const base =
  'inline-flex shrink-0 select-none items-center justify-center gap-2 whitespace-nowrap rounded-lg font-bold ' +
  'transition-[background-color,border-color,color,opacity,transform] duration-150 active:translate-y-px ' +
  'disabled:pointer-events-none disabled:opacity-50 aria-disabled:pointer-events-none aria-disabled:opacity-50 ' +
  // A finger needs more room than a pointer does.
  'pointer-coarse:min-h-11'

const variants: Record<Variant, string> = {
  primary: 'bg-gold text-page hover:bg-gold-soft',
  secondary: 'border border-line-strong bg-raised text-ink hover:bg-high',
  ghost: 'text-ink-soft hover:bg-white/5 hover:text-ink',
  danger: 'border border-critical/60 bg-critical/10 text-error-text hover:bg-critical/20',
  dangerSolid: 'bg-critical text-white hover:brightness-110',
}

const sizes: Record<Size, string> = {
  sm: 'h-8 px-3 text-[13px]',
  md: 'h-10 px-4 text-sm',
  lg: 'h-11 px-5 text-[15px]',
}

export const buttonClass = (variant: Variant = 'secondary', size: Size = 'md', extra?: string) =>
  cn(base, variants[variant], sizes[size], extra)

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: Variant
  size?: Size
  /** Shows a spinner and refuses clicks, for the length of a request. */
  busy?: boolean
}

export const Button = forwardRef<HTMLButtonElement, ButtonProps>(
  ({ variant = 'secondary', size = 'md', busy, disabled, className, children, type = 'button', ...props }, ref) => (
    <button
      ref={ref}
      type={type}
      disabled={disabled || busy}
      aria-busy={busy || undefined}
      className={buttonClass(variant, size, className)}
      {...props}
    >
      {busy && <CircleNotchIcon size={16} weight="bold" className="animate-[spin_0.8s_linear_infinite]" aria-hidden="true" />}
      {children}
    </button>
  ),
)
Button.displayName = 'Button'

/** A link that looks like a button. */
export function LinkButton({
  to,
  variant = 'secondary',
  size = 'md',
  className,
  children,
}: {
  to: string
  variant?: Variant
  size?: Size
  className?: string
  children: ReactNode
}) {
  return (
    <Link to={to} className={buttonClass(variant, size, className)}>
      {children}
    </Link>
  )
}

/** An icon on its own. It has no visible words, so it must have an accessible name. */
export const IconButton = forwardRef<
  HTMLButtonElement,
  ButtonHTMLAttributes<HTMLButtonElement> & { label: string; size?: 'sm' | 'md' }
>(({ label, size = 'md', className, children, type = 'button', ...props }, ref) => (
  <button
    ref={ref}
    type={type}
    aria-label={label}
    title={label}
    className={cn(
      'inline-flex shrink-0 items-center justify-center rounded-lg text-ink-soft transition-colors duration-150',
      'hover:bg-white/8 hover:text-ink disabled:pointer-events-none disabled:opacity-40',
      size === 'sm' ? 'size-8' : 'size-10',
      'pointer-coarse:size-11',
      className,
    )}
    {...props}
  >
    {children}
  </button>
))
IconButton.displayName = 'IconButton'
