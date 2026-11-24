const number = new Intl.NumberFormat('en')

/** 1,284 */
export const num = (n: number) => number.format(n)

export const plural = (n: number, one: string, many = `${one}s`) => `${num(n)} ${n === 1 ? one : many}`

/** 18% — whole percent, for ratios between 0 and 1. */
export const pct = (ratio: number) => `${Math.round(ratio * 100)}%`

const MINUTE = 60_000
const HOUR = 60 * MINUTE
const DAY = 24 * HOUR

const dateOnly = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short', year: 'numeric' })
const dateShort = new Intl.DateTimeFormat('en-GB', { day: 'numeric', month: 'short' })
const dateTime = new Intl.DateTimeFormat('en-GB', {
  day: 'numeric',
  month: 'short',
  year: 'numeric',
  hour: '2-digit',
  minute: '2-digit',
})

/** "just now", "5 min ago", "3 h ago", "2 d ago", then a date. */
export function relative(iso: string | null | undefined, now = Date.now()): string {
  if (!iso) return ''
  const t = Date.parse(iso)
  if (Number.isNaN(t)) return ''
  const ago = now - t
  if (ago < MINUTE) return 'just now'
  if (ago < HOUR) return `${Math.floor(ago / MINUTE)} min ago`
  if (ago < DAY) return `${Math.floor(ago / HOUR)} h ago`
  if (ago < 30 * DAY) return `${Math.floor(ago / DAY)} d ago`
  return dateOnly.format(t)
}

/** The exact time, for a tooltip. */
export function exact(iso: string | null | undefined): string {
  if (!iso) return ''
  const t = Date.parse(iso)
  return Number.isNaN(t) ? '' : dateTime.format(t)
}

/** "12 Nov" for a YYYY-MM-DD day (which is UTC: read as the plain date it is). */
export function dayLabel(day: string): string {
  const [y, m, d] = day.split('-').map(Number)
  return dateShort.format(new Date(Date.UTC(y, m - 1, d, 12)))
}

/** The first letters of a name, for an avatar. */
export function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean)
  if (parts.length === 0) return '?'
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase()
  return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase()
}
