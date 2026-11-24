import { useEffect, useMemo, useRef, useState, type KeyboardEvent, type PointerEvent, type ReactNode } from 'react'
import { TableIcon, ChartBarIcon } from '@phosphor-icons/react'
import { Link } from '@/lib/router'
import { dayLabel, num, plural } from '@/lib/format'
import { cn } from '@/lib/cn'
import { Button } from './ui/button'

// The one chart colour is --color-series: the brand violet stepped into the data-viz
// lightness band for a dark surface, and measured against the card it sits on. Everything
// else here is surface, hairline or text ink. Text never wears the data colour.

// ------------------------------------------------------------------- figures

/**
 * A single number and what it means. The label is a plain phrase with no colon, the value
 * is the font's own proportional figures (tabular figures make a big number look loose),
 * and `context` says what it is measured against, so the number never stands alone.
 */
export function StatTile({
  label,
  value,
  context,
  to,
  hero,
  className,
  icon,
  footer,
}: {
  label: string
  value: ReactNode
  context?: ReactNode
  /** Makes the whole tile a link to where the number came from. */
  to?: string
  /** The one figure the page leads with: at least 48px. There is one per view. */
  hero?: boolean
  className?: string
  icon?: ReactNode
  /** Pinned to the bottom of the tile: for a tile tall enough to have room, a bar or a rule. */
  footer?: ReactNode
}) {
  const body = (
    <>
      <div className="flex items-center justify-between gap-2">
        <p className="text-[13px] font-bold text-ink-soft">{label}</p>
        {icon && <span className="text-ink-muted" aria-hidden="true">{icon}</span>}
      </div>
      <p className={cn('mt-2 font-extrabold leading-none text-ink', hero ? 'text-[3.5rem]' : 'text-[2rem]')}>{value}</p>
      {context && <p className="mt-2.5 max-w-prose text-[13px] leading-snug text-ink-muted text-pretty">{context}</p>}
      {footer && <div className="mt-auto pt-5">{footer}</div>}
    </>
  )
  const cls = cn(
    'flex flex-col rounded-2xl border border-line bg-surface p-5',
    hero && 'border-host/30 bg-[linear-gradient(160deg,color-mix(in_oklab,var(--color-host-deep)_28%,var(--color-surface)),var(--color-surface)_65%)]',
    to && 'transition-colors hover:border-line-strong hover:bg-raised',
    className,
  )
  return to ? (
    <Link to={to} className={cls}>
      {body}
    </Link>
  ) : (
    <div className={cls}>{body}</div>
  )
}

/** A ratio against a whole: the fill is the one chart colour and the track is a pale tint of
 *  the same, so the whole bar reads as one thing. The numbers are always printed beside it. */
export function Meter({ value, of, label, className }: { value: number; of: number; label: string; className?: string }) {
  const ratio = of > 0 ? Math.min(1, value / of) : 0
  return (
    <div
      role="meter"
      aria-label={label}
      aria-valuemin={0}
      aria-valuemax={of}
      aria-valuenow={value}
      className={cn('h-2 w-full overflow-hidden rounded-full bg-series/20', className)}
    >
      <div className="h-full rounded-full bg-series" style={{ width: `${ratio * 100}%` }} />
    </div>
  )
}

// ---------------------------------------------------------------- the chart

/** Round tick values: 0, 5, 10, 15, 20 rather than 0, 4.3, 8.6. At most five ticks. */
export function niceTicks(max: number): number[] {
  if (max <= 0) return [0, 1]
  const rough = max / 4
  const steps = [1, 2, 5, 10, 20, 25, 50, 100, 200, 250, 500, 1000, 2000, 2500, 5000, 10000]
  const step = steps.find((s) => s >= rough) ?? Math.ceil(rough / 1000) * 1000
  const top = Math.ceil(max / step) * step
  const out: number[] = []
  for (let v = 0; v <= top; v += step) out.push(v)
  return out
}

/** A column with only its top corners rounded: it grows from a square baseline. */
function columnPath(x: number, y: number, w: number, h: number, r: number): string {
  const rr = Math.min(r, h, w / 2)
  return `M${x},${y + h}V${y + rr}Q${x},${y} ${x + rr},${y}H${x + w - rr}Q${x + w},${y} ${x + w},${y + rr}V${y + h}Z`
}

const HEIGHT = 200
const M = { t: 24, r: 8, b: 28, l: 38 }

/**
 * Rounds played each day. One series, so no legend: the title says what it is. Columns are
 * thin, with air between them; the grid is a solid hairline; only the busiest day is labelled,
 * and every other value is in the tooltip and in the table beneath.
 *
 * It works without a pointer: focus the chart and the arrow keys walk the days, with the
 * same readout as hover. "Show as a table" swaps it for the same numbers in rows.
 */
export function ActivityChart({ data, title, className }: { data: { day: string; asked: number }[]; title: string; className?: string }) {
  const box = useRef<HTMLDivElement>(null)
  const [width, setWidth] = useState(720)
  const [active, setActive] = useState<number | null>(null)
  const [asTable, setAsTable] = useState(false)

  useEffect(() => {
    const el = box.current
    if (!el) return
    const ro = new ResizeObserver(([e]) => setWidth(Math.max(300, Math.floor(e.contentRect.width))))
    ro.observe(el)
    return () => ro.disconnect()
  }, [asTable])

  const n = data.length
  const max = Math.max(0, ...data.map((d) => d.asked))
  const total = data.reduce((s, d) => s + d.asked, 0)
  const ticks = useMemo(() => niceTicks(max), [max])
  const top = ticks[ticks.length - 1]
  const plotW = width - M.l - M.r
  const plotH = HEIGHT - M.t - M.b
  const slot = plotW / Math.max(1, n)
  const bar = Math.min(24, Math.max(4, slot * 0.62))
  const x = (i: number) => M.l + slot * i + (slot - bar) / 2
  const y = (v: number) => M.t + plotH - (v / top) * plotH
  const busiest = max > 0 ? data.reduce((best, d, i) => (d.asked >= data[best].asked ? i : best), 0) : -1

  const summary =
    total === 0
      ? `${title}. Nothing was played in these ${n} days.`
      : `${title}. ${plural(total, 'round')} in ${n} days. Busiest day ${dayLabel(data[busiest].day)}, with ${num(max)}.`

  const at = (e: PointerEvent<SVGRectElement>) => {
    const r = e.currentTarget.getBoundingClientRect()
    setActive(Math.min(n - 1, Math.max(0, Math.floor(((e.clientX - r.left) / r.width) * n))))
  }
  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    const keys: Record<string, (i: number) => number> = {
      ArrowRight: (i) => Math.min(n - 1, i + 1),
      ArrowLeft: (i) => Math.max(0, i - 1),
      Home: () => 0,
      End: () => n - 1,
    }
    if (e.key === 'Escape') return setActive(null)
    const f = keys[e.key]
    if (!f) return
    e.preventDefault()
    setActive((i) => f(i ?? n - 1))
  }

  const shown = active !== null ? data[active] : null
  const tipX = active !== null ? Math.min(width - 70, Math.max(70, x(active) + bar / 2)) : 0
  const tipY = shown ? y(shown.asked) : 0

  return (
    <figure className={className}>
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <figcaption className="text-sm font-extrabold text-ink">{title}</figcaption>
        <Button size="sm" variant="ghost" onClick={() => setAsTable((t) => !t)} aria-pressed={asTable}>
          {asTable ? <ChartBarIcon size={15} weight="bold" aria-hidden="true" /> : <TableIcon size={15} weight="bold" aria-hidden="true" />}
          {asTable ? 'Show as a chart' : 'Show as a table'}
        </Button>
      </div>

      {total === 0 && !asTable ? (
        <div className="grid h-[12.5rem] place-items-center rounded-xl border border-dashed border-line-strong text-center">
          <div>
            <p className="font-bold text-ink-soft">Nobody has played in the last {n} days</p>
            <p className="mt-1 text-[13px] text-ink-muted">Rounds appear here as soon as a game is played.</p>
          </div>
        </div>
      ) : asTable ? (
        <div ref={box} className="max-h-72 overflow-auto rounded-xl border border-line">
          <table className="w-full text-sm">
            <caption className="sr-only">{summary}</caption>
            <thead className="sticky top-0 bg-raised text-left text-xs font-bold uppercase tracking-wider text-ink-muted">
              <tr>
                <th scope="col" className="px-3 py-2">Day</th>
                <th scope="col" className="px-3 py-2 text-right">Rounds played</th>
              </tr>
            </thead>
            <tbody>
              {[...data].reverse().map((d) => (
                <tr key={d.day} className="border-t border-line">
                  <th scope="row" className="px-3 py-1.5 text-left font-semibold text-ink-soft">{dayLabel(d.day)}</th>
                  <td className="tabular px-3 py-1.5 text-right text-ink">{num(d.asked)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <div
          ref={box}
          className="relative rounded-xl outline-offset-4"
          tabIndex={0}
          role="group"
          aria-label={`${summary} Use the arrow keys to move between days.`}
          onKeyDown={onKey}
          onFocus={() => setActive((i) => i ?? n - 1)}
          onBlur={() => setActive(null)}
        >
          <svg width={width} height={HEIGHT} viewBox={`0 0 ${width} ${HEIGHT}`} aria-hidden="true" className="block overflow-visible">
            {ticks.map((t) => (
              <g key={t}>
                <line x1={M.l} x2={width - M.r} y1={y(t)} y2={y(t)} stroke={t === 0 ? 'var(--color-axis)' : 'var(--color-grid)'} strokeWidth={1} />
                <text x={M.l - 8} y={y(t)} dy="0.32em" textAnchor="end" fontSize={11} fill="var(--color-ink-faint)" className="tabular">
                  {num(t)}
                </text>
              </g>
            ))}

            {data.map((d, i) => {
              if (d.asked === 0) return null
              const h = plotH - (y(d.asked) - M.t)
              return (
                <path
                  key={d.day}
                  d={columnPath(x(i), y(d.asked), bar, h, 4)}
                  fill="var(--color-series)"
                  style={active === i ? { filter: 'brightness(1.3)' } : undefined}
                />
              )
            })}

            {/* Only the busiest day is labelled. The axis, the tooltip and the table carry the rest. */}
            {busiest >= 0 && (
              <text x={x(busiest) + bar / 2} y={y(max) - 7} textAnchor="middle" fontSize={12} fontWeight={700} fill="var(--color-ink)" className="tabular">
                {num(max)}
              </text>
            )}

            {data.map((d, i) =>
              (n - 1 - i) % 7 === 0 ? (
                <text key={d.day} x={x(i) + bar / 2} y={HEIGHT - 8} textAnchor="middle" fontSize={11} fill="var(--color-ink-faint)">
                  {i === n - 1 ? 'Today' : dayLabel(d.day)}
                </text>
              ) : null,
            )}

            {/* The whole day's column is the hit target, so nobody has to land on a 4px bar. */}
            <rect
              x={M.l}
              y={0}
              width={plotW}
              height={HEIGHT - M.b}
              fill="transparent"
              onPointerMove={at}
              onPointerDown={at}
              onPointerLeave={() => setActive(null)}
            />
          </svg>

          {shown && (
            <div
              aria-hidden="true"
              className="pointer-events-none absolute z-10 -translate-x-1/2 rounded-lg border border-line-strong bg-high px-2.5 py-1.5 text-center shadow-[0_10px_24px_-8px_rgba(0,0,0,0.7)]"
              style={{ left: tipX, top: Math.max(0, tipY - 58) }}
            >
              <p className="tabular text-base font-extrabold leading-none text-ink">{num(shown.asked)}</p>
              <p className="mt-1 whitespace-nowrap text-[11px] text-ink-muted">
                {shown.asked === 1 ? 'round' : 'rounds'} · {dayLabel(shown.day)}
              </p>
            </div>
          )}
          <span className="sr-only" aria-live="polite">
            {shown ? `${dayLabel(shown.day)}: ${plural(shown.asked, 'round')}` : ''}
          </span>
        </div>
      )}
    </figure>
  )
}
