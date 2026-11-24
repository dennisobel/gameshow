import { cn } from '@/lib/cn'
import { pointsOf, sortedRows, tidy, isBlank, type RowDraft } from '@/lib/rules'
import { RegionTag, Difficulty } from '@/components/ui/badge'
import type { Difficulty as Level } from '@/api/types'

const pad = (n: number) => String(n).padStart(2, '0')

/**
 * The question as a player meets it: the host reading it, the board turned over, and the
 * buttons they tap. It is drawn in the game's own typeface and proportions (a phone's width)
 * so an answer that is too long to fit shows up here, while it can still be shortened.
 *
 * The rows are what was typed, ranked by points, exactly as the server will store them.
 */
export function BoardPreview({
  prompt,
  rows,
  category,
  accent,
  region,
  level,
  className,
}: {
  prompt: string
  rows: RowDraft[]
  category?: string
  accent?: string
  region: string
  level: Level
  className?: string
}) {
  const board = sortedRows(rows)
  const typed = rows.filter((r) => !isBlank(r) && tidy(r.text) !== '')
  // Five places to show even when fewer are filled in, so the shape of a board is visible
  // from the first keystroke. The ones not yet written say so.
  const slots = Math.max(5, board.length)
  const text = tidy(prompt)

  return (
    <div className={cn('mx-auto w-full max-w-[22rem]', className)}>
      <div className="overflow-hidden rounded-[1.75rem] border border-line-strong bg-surface shadow-[0_24px_60px_-28px_rgba(91,63,217,0.6)]">
        <div className="flex items-center justify-between gap-2 border-b border-line bg-raised/60 px-4 py-2.5">
          <span className="flex min-w-0 items-center gap-2 text-[11px] font-extrabold uppercase tracking-[0.18em] text-ink-soft">
            <span className="size-2 shrink-0 rounded-full" style={{ background: accent ?? 'var(--color-host)' }} aria-hidden="true" />
            <span className="truncate">{category || 'Pick a category'}</span>
          </span>
          <span className="flex shrink-0 items-center gap-2">
            <RegionTag code={region} />
          </span>
        </div>

        <div className="px-4 pb-4 pt-3.5">
          <p className="text-[11px] font-extrabold uppercase tracking-[0.22em] text-host-text">Nova asks</p>
          <p
            className={cn(
              'mt-1.5 min-h-[3.5rem] rounded-2xl border border-host/30 bg-host/10 px-3.5 py-3 text-[1.05rem] font-bold leading-snug text-pretty',
              text ? 'text-ink' : 'italic text-ink-muted',
            )}
          >
            {text || 'Your question appears here.'}
          </p>

          <p className="mb-1.5 mt-5 flex items-center justify-between text-[11px] font-extrabold uppercase tracking-[0.18em] text-ink-muted">
            <span>The board, turned over</span>
            <Difficulty level={level} />
          </p>
          <ol className="flex flex-col gap-1.5 rounded-[1.4rem] border border-gold/25 bg-page/80 p-2">
            {Array.from({ length: slots }, (_, i) => {
              const r = board[i]
              const points = r ? pointsOf(r) : Number.NaN
              return r && tidy(r.text) ? (
                <li
                  key={r.key}
                  className="flex h-12 items-center gap-2.5 overflow-hidden rounded-2xl bg-linear-to-b from-[#fff0bf] via-gold to-gold-deep px-2 text-page shadow-[inset_0_-3px_0_rgba(0,0,0,0.25)]"
                >
                  <span className="grid size-8 shrink-0 place-items-center rounded-full bg-page font-board text-base font-extrabold text-gold">{pad(i + 1)}</span>
                  <span className="min-w-0 flex-1 truncate font-board text-[1.35rem] font-extrabold uppercase leading-none tracking-wide">{tidy(r.text)}</span>
                  <span className="grid h-8 min-w-11 shrink-0 place-items-center rounded-xl bg-page px-1.5 font-board text-xl font-extrabold text-gold tabular">
                    {Number.isNaN(points) ? '—' : points}
                  </span>
                </li>
              ) : (
                <li key={`empty-${i}`} className="flex h-12 items-center gap-2.5 rounded-2xl border border-white/8 bg-high px-2 shadow-[inset_0_-3px_0_rgba(0,0,0,0.35)]">
                  <span className="grid size-8 shrink-0 place-items-center rounded-full border-2 border-gold/50 bg-page font-board text-base font-extrabold text-gold">{pad(i + 1)}</span>
                  <span className="h-4 flex-1 rounded-full bg-white/6" />
                  <span className="w-9 text-center font-board text-lg font-extrabold text-axis">??</span>
                </li>
              )
            })}
          </ol>

          <p className="mb-1.5 mt-5 text-[11px] font-extrabold uppercase tracking-[0.18em] text-ink-muted">What players tap</p>
          {typed.length === 0 ? (
            <p className="rounded-2xl border border-dashed border-line-strong px-3 py-4 text-center text-[13px] text-ink-muted">The answers become buttons here.</p>
          ) : (
            <div className="grid grid-cols-2 gap-2">
              {typed.map((r) => (
                <span
                  key={r.key}
                  className="flex min-h-14 items-center justify-center rounded-2xl border-2 border-white/15 bg-high px-2.5 py-1.5 text-center font-board text-[1.1rem] font-extrabold uppercase leading-[1.05] tracking-wide text-balance text-ink last:odd:col-span-2"
                >
                  {tidy(r.text)}
                </span>
              ))}
            </div>
          )}
          <p className="mt-2 text-center text-[12px] text-ink-muted">Shuffled for every round, and never shown with points.</p>
        </div>
      </div>
    </div>
  )
}
