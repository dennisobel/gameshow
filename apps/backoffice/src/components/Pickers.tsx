import { useMemo } from 'react'
import type { AdminCategory, RegionCount } from '@/api/types'
import { GLOBAL, allCountries, regionName } from '@/lib/regions'
import { Select } from './ui/form'
import type { FieldProps } from './ui/form'

/**
 * Global, then the regions the bank already has questions for (with how many), then every
 * country. A region in use is listed first so the common choice is one click, and left out
 * of the long list so nothing appears twice.
 */
export function RegionSelect({
  value,
  onChange,
  inUse,
  anyLabel,
  className,
  ...field
}: {
  value: string
  onChange: (code: string) => void
  inUse: RegionCount[]
  /** When set, a leading option with this label and an empty value means "do not filter". */
  anyLabel?: string
  className?: string
} & Partial<FieldProps>) {
  const used = useMemo(() => inUse.filter((r) => r.region !== GLOBAL), [inUse])
  const rest = useMemo(() => {
    const taken = new Set(used.map((r) => r.region))
    return allCountries().filter((c) => !taken.has(c.code))
  }, [used])
  // A saved question may carry a region nobody has picked for a while; keep it selectable.
  const known = value === '' || value === GLOBAL || used.some((r) => r.region === value) || rest.some((c) => c.code === value)

  return (
    <Select value={value} onChange={(e) => onChange(e.target.value)} className={className} {...field}>
      {anyLabel !== undefined && <option value="">{anyLabel}</option>}
      <option value={GLOBAL}>Global (everyone)</option>
      {!known && <option value={value}>{value}</option>}
      {used.length > 0 && (
        <optgroup label="Regions with questions">
          {used.map((r) => (
            <option key={r.region} value={r.region}>
              {regionName(r.region)} ({r.region}) · {r.count}
            </option>
          ))}
        </optgroup>
      )}
      <optgroup label="All countries">
        {rest.map((c) => (
          <option key={c.code} value={c.code}>
            {c.label} ({c.code})
          </option>
        ))}
      </optgroup>
    </Select>
  )
}

export function CategorySelect({
  value,
  onChange,
  categories,
  anyLabel,
  placeholder,
  className,
  onBlur,
  ...field
}: {
  value: string
  onChange: (slug: string) => void
  categories: AdminCategory[]
  anyLabel?: string
  /** For a form that must be answered: the empty first option, which cannot be saved. */
  placeholder?: string
  className?: string
  onBlur?: () => void
} & Partial<FieldProps>) {
  return (
    <Select value={value} onChange={(e) => onChange(e.target.value)} onBlur={onBlur} className={className} {...field}>
      {anyLabel !== undefined && <option value="">{anyLabel}</option>}
      {placeholder !== undefined && (
        <option value="" disabled>
          {placeholder}
        </option>
      )}
      {categories.map((c) => (
        <option key={c.slug} value={c.slug}>
          {c.name}
          {!c.active ? ' (hidden from players)' : ''}
        </option>
      ))}
    </Select>
  )
}
