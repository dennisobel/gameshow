import {
  forwardRef,
  useId,
  useRef,
  type ComponentProps,
  type InputHTMLAttributes,
  type KeyboardEvent,
  type ReactNode,
  type SelectHTMLAttributes,
  type TextareaHTMLAttributes,
} from 'react'
import { Switch as RadixSwitch } from 'radix-ui'
import { CaretDownIcon, WarningCircleIcon } from '@phosphor-icons/react'
import { cn } from '@/lib/cn'

// ------------------------------------------------------------------ the field

/** What a control needs to be wired to its label, its hint and its error. */
export interface FieldProps {
  id: string
  'aria-describedby'?: string
  'aria-invalid'?: true
}

/**
 * A label, a control, a hint, and an error that sits directly under the control it is
 * about. The hint stays on screen beside an error: it is the part that tells someone
 * how to fix it.
 */
export function Field({
  label,
  hint,
  error,
  required,
  right,
  className,
  children,
}: {
  label: ReactNode
  hint?: ReactNode
  error?: ReactNode
  required?: boolean
  /** Something to the right of the label: a counter, a link. */
  right?: ReactNode
  className?: string
  children: (props: FieldProps) => ReactNode
}) {
  const id = useId()
  const hintId = `${id}-hint`
  const errorId = `${id}-error`
  const describedBy = [error ? errorId : null, hint ? hintId : null].filter(Boolean).join(' ') || undefined
  return (
    <div className={cn('min-w-0', className)}>
      <div className="mb-1.5 flex items-baseline justify-between gap-3">
        <label htmlFor={id} className="text-[13px] font-bold text-ink-soft">
          {label}
          {required && (
            <span className="ml-0.5 text-gold" aria-hidden="true">
              *
            </span>
          )}
        </label>
        {right}
      </div>
      {children({ id, 'aria-describedby': describedBy, 'aria-invalid': error ? true : undefined })}
      {error && (
        <p id={errorId} role="alert" className="mt-1.5 flex items-start gap-1.5 text-[13px] font-semibold text-error-text">
          <WarningCircleIcon size={16} weight="fill" className="mt-px shrink-0" aria-hidden="true" />
          <span>{error}</span>
        </p>
      )}
      {hint && (
        <p id={hintId} className="mt-1.5 text-[13px] text-ink-muted">
          {hint}
        </p>
      )}
    </div>
  )
}

const control =
  'w-full rounded-lg border bg-page/60 px-3 text-[15px] text-ink outline-none transition-[border-color,box-shadow] duration-150 ' +
  'placeholder:text-ink-muted/80 hover:border-line-strong focus:border-host focus:shadow-[0_0_0_3px_color-mix(in_oklab,var(--color-host)_30%,transparent)] ' +
  'aria-[invalid=true]:border-critical aria-[invalid=true]:focus:shadow-[0_0_0_3px_color-mix(in_oklab,var(--color-critical)_35%,transparent)] ' +
  'disabled:cursor-not-allowed disabled:opacity-55 read-only:text-ink-soft'

const border = 'border-line-strong'

export const Input = forwardRef<HTMLInputElement, InputHTMLAttributes<HTMLInputElement>>(({ className, ...props }, ref) => (
  <input ref={ref} className={cn(control, border, 'h-10 pointer-coarse:h-11', className)} {...props} />
))
Input.displayName = 'Input'

export const Textarea = forwardRef<HTMLTextAreaElement, TextareaHTMLAttributes<HTMLTextAreaElement>>(({ className, ...props }, ref) => (
  <textarea ref={ref} className={cn(control, border, 'min-h-20 resize-y py-2.5 leading-relaxed', className)} {...props} />
))
Textarea.displayName = 'Textarea'

/** The browser's own select: it is accessible, it works on a phone, and it types ahead
 *  through a list of two hundred countries, which no custom one here would. */
export const Select = forwardRef<HTMLSelectElement, SelectHTMLAttributes<HTMLSelectElement>>(({ className, children, ...props }, ref) => (
  <div className="relative">
    <select
      ref={ref}
      className={cn(control, border, 'h-10 appearance-none pr-9 pointer-coarse:h-11', className)}
      {...props}
    >
      {children}
    </select>
    <CaretDownIcon
      size={14}
      weight="bold"
      className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-ink-muted"
      aria-hidden="true"
    />
  </div>
))
Select.displayName = 'Select'

export function Checkbox({
  className,
  ...props
}: Omit<ComponentProps<'input'>, 'type'>) {
  return (
    <input
      type="checkbox"
      className={cn(
        'size-[18px] shrink-0 cursor-pointer appearance-none rounded-[5px] border border-line-strong bg-page/60 transition-colors',
        'checked:border-gold checked:bg-gold checked:bg-[url("data:image/svg+xml,%3Csvg xmlns=%27http://www.w3.org/2000/svg%27 viewBox=%270 0 16 16%27%3E%3Cpath d=%27M3.5 8.5l3 3 6-7%27 fill=%27none%27 stroke=%27%2306051a%27 stroke-width=%272.4%27 stroke-linecap=%27round%27 stroke-linejoin=%27round%27/%3E%3C/svg%3E")] checked:bg-center checked:bg-no-repeat',
        'indeterminate:border-gold indeterminate:bg-gold indeterminate:bg-[url("data:image/svg+xml,%3Csvg xmlns=%27http://www.w3.org/2000/svg%27 viewBox=%270 0 16 16%27%3E%3Cpath d=%27M4 8h8%27 stroke=%27%2306051a%27 stroke-width=%272.4%27 stroke-linecap=%27round%27/%3E%3C/svg%3E")] indeterminate:bg-center indeterminate:bg-no-repeat',
        'hover:border-host disabled:opacity-50',
        className,
      )}
      {...props}
    />
  )
}

/** A switch with its label. The words say what it does, so the state is never colour alone. */
export function SwitchField({
  label,
  hint,
  checked,
  onCheckedChange,
  disabled,
}: {
  label: ReactNode
  hint?: ReactNode
  checked: boolean
  onCheckedChange: (v: boolean) => void
  disabled?: boolean
}) {
  const id = useId()
  return (
    <div className="flex items-center gap-3">
      <RadixSwitch.Root
        id={id}
        checked={checked}
        disabled={disabled}
        onCheckedChange={onCheckedChange}
        className="relative h-6 w-11 shrink-0 rounded-full border border-line-strong bg-page transition-colors duration-150 data-[state=checked]:border-gold data-[state=checked]:bg-gold disabled:opacity-50"
      >
        <RadixSwitch.Thumb className="block size-[18px] translate-x-[3px] rounded-full bg-ink-soft transition-transform duration-150 data-[state=checked]:translate-x-[22px] data-[state=checked]:bg-page" />
      </RadixSwitch.Root>
      <label htmlFor={id} className="min-w-0 flex-1 cursor-pointer">
        <span className="block text-sm font-bold text-ink">{label}</span>
        {hint && <span className="block text-[13px] text-ink-muted">{hint}</span>}
      </label>
    </div>
  )
}

// --------------------------------------------------------------- segmented

export interface SegmentOption<T extends string> {
  value: T
  label: ReactNode
  /** A count, shown after the label. */
  count?: number
}

/**
 * One choice from a few, shown all at once: a radio group, so arrow keys move through
 * the options and Tab moves on past the group, as in any other radio group.
 */
export function Segmented<T extends string>({
  label,
  value,
  options,
  onChange,
  className,
}: {
  label: string
  value: T
  options: SegmentOption<T>[]
  onChange: (v: T) => void
  className?: string
}) {
  const refs = useRef<(HTMLButtonElement | null)[]>([])
  const move = (e: KeyboardEvent, from: number) => {
    const keys: Record<string, number> = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }
    const step = keys[e.key]
    if (!step) return
    e.preventDefault()
    const next = (from + step + options.length) % options.length
    onChange(options[next].value)
    refs.current[next]?.focus()
  }
  return (
    <div role="radiogroup" aria-label={label} className={cn('inline-flex max-w-full flex-wrap gap-1 rounded-xl border border-line bg-page/50 p-1', className)}>
      {options.map((o, i) => {
        const on = o.value === value
        return (
          <button
            key={o.value}
            ref={(el) => {
              refs.current[i] = el
            }}
            type="button"
            role="radio"
            aria-checked={on}
            tabIndex={on ? 0 : -1}
            onClick={() => onChange(o.value)}
            onKeyDown={(e) => move(e, i)}
            className={cn(
              'inline-flex h-8 items-center gap-1.5 rounded-lg px-3 text-[13px] font-bold transition-colors duration-150 pointer-coarse:h-10',
              on ? 'bg-high text-ink shadow-[inset_0_0_0_1px_var(--color-line-strong)]' : 'text-ink-muted hover:bg-white/5 hover:text-ink-soft',
            )}
          >
            {o.label}
            {o.count !== undefined && (
              <span className={cn('tabular rounded-md px-1.5 text-xs', on ? 'bg-page/70 text-ink-soft' : 'bg-white/5 text-ink-muted')}>{o.count}</span>
            )}
          </button>
        )
      })}
    </div>
  )
}
