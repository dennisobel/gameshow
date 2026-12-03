import type { Question } from '@/game/questions'
import type { Player, Tile, TileKind } from '@/game/machine'
import { cn } from '@/lib/utils'

interface Props {
  question: Question
  tiles: Tile[]
  players: [Player, Player]
  theme?: 'default' | 'final' | 'sudden'
  compact?: boolean
  className?: string
}

const pad = (n: number) => String(n).padStart(2, '0')

function describe(tile: Tile, text: string, players: [Player, Player]) {
  const who = tile.by !== null ? players[tile.by].name : null
  switch (tile.kind) {
    case 'hidden':
      return 'hidden'
    case 'held':
      return `${text}, ${tile.points} points, chosen first by ${who}, can still be beaten`
    case 'won':
      return `${text}, ${tile.points} points to ${who}`
    case 'stolen':
      return `${text}, ${tile.points} points stolen by ${who}`
    case 'beaten':
      return `${text}, chosen first by ${who}, beaten by a higher answer`
    case 'short':
      return `${text}, ${who}'s reply, not high enough`
    case 'late':
      return `${text}, also chosen by ${who} but too slow`
    case 'board':
      return `${text}, ${tile.points} points, not claimed`
  }
}

/** How a face-up slot looks. A scoring slot is gold; one waiting to be beaten is
 *  outlined in gold; one that was chosen and did not score is plain. */
const FACE: Record<TileKind, string> = {
  hidden: '',
  held: 'bg-stage-700 text-ink ring-2 ring-inset ring-gold',
  won: 'bg-linear-to-b from-[#fff0bf] via-gold to-gold-deep text-stage-950',
  stolen: 'bg-linear-to-b from-[#fff0bf] via-gold to-ember text-stage-950',
  beaten: 'bg-stage-600 text-ink',
  short: 'bg-stage-600 text-ink',
  late: 'bg-stage-600 text-ink',
  board: 'bg-stage-700 text-ink-soft',
}

/** The small label on a slot somebody chose. It is drawn in that player's
 *  colour, so the ones that did not score say what happened and leave the name
 *  out: the answer itself needs the room. */
function chip(kind: TileKind, name: string): string | null {
  switch (kind) {
    case 'held':
      return 'To beat'
    case 'won':
      return name
    case 'stolen':
      return `Stolen · ${name}`
    case 'beaten':
      return 'Beaten'
    case 'short':
      return 'Not enough'
    case 'late':
      return 'Too slow'
    default:
      return null
  }
}

export function AnswerBoard({ question, tiles, players, theme = 'default', compact, className }: Props) {
  let boardOrder = 0
  const rim =
    theme === 'final'
      ? 'border-ember/50 shadow-[0_0_0_1px_rgba(255,122,47,0.25),0_18px_50px_-18px_rgba(255,122,47,0.7)]'
      : theme === 'sudden'
        ? 'border-wrong/50 shadow-[0_18px_50px_-18px_rgba(255,77,94,0.7)]'
        : 'border-gold/25 shadow-[0_18px_50px_-20px_rgba(255,201,64,0.45)]'

  return (
    <section aria-label="Answer board" className={cn('relative rounded-[26px] border bg-stage-950/75 p-2 roomy:rounded-[30px] roomy:p-3', rim, className)}>
      <div
        className="pointer-events-none absolute inset-x-8 -top-px h-px bg-linear-to-r from-transparent via-gold/70 to-transparent"
        aria-hidden="true"
      />
      <ol className="flex flex-col gap-1.5 roomy:gap-2">
        {tiles.map((tile, i) => {
          const answer = question.answers[i]
          const flipped = tile.kind !== 'hidden'
          const delay = tile.kind === 'board' ? boardOrder++ * 0.26 : 0
          const by = tile.by !== null ? players[tile.by] : null
          const byColor = tile.by === 0 ? 'var(--color-p1)' : 'var(--color-p2)'
          const scored = tile.kind === 'won' || tile.kind === 'stolen'
          const missed = tile.kind === 'beaten' || tile.kind === 'short' || tile.kind === 'late'
          const label = by ? chip(tile.kind, by.name) : null

          return (
            <li key={i} className={cn('perspective relative', compact ? 'h-11 [@media(max-height:700px)]:h-10 [@media(min-height:800px)]:h-12 roomy:h-14 big:h-16' : 'h-12 roomy:h-14 big:h-16')}>
              <span className="sr-only">
                Answer {i + 1}: {describe(tile, answer.text, players)}
              </span>
              <div
                className="flip-inner preserve-3d relative h-full"
                data-flipped={flipped}
                style={{ transitionDelay: `${delay}s` }}
                aria-hidden="true"
              >
                {/* hidden face */}
                <div className="backface-hidden absolute inset-0 flex items-center gap-2.5 rounded-2xl border border-white/8 bg-stage-800 px-2 shadow-[inset_0_-3px_0_rgba(0,0,0,0.35)]">
                  <span className="grid size-8 shrink-0 place-items-center rounded-full border-2 border-gold/60 bg-stage-950 font-display text-base font-extrabold text-gold roomy:size-10 roomy:text-lg">
                    {pad(i + 1)}
                  </span>
                  <span className="tile-static h-4 flex-1 rounded-full" />
                  <span className="w-9 text-center font-display text-lg font-extrabold text-stage-500 roomy:w-14 roomy:text-xl">??</span>
                </div>

                {/* revealed face */}
                <div
                  className={cn(
                    'flip-back backface-hidden absolute inset-0 flex items-center gap-2.5 overflow-hidden rounded-2xl px-2 shadow-[inset_0_-3px_0_rgba(0,0,0,0.25)]',
                    FACE[tile.kind],
                  )}
                >
                  <span
                    className={cn(
                      'grid size-8 shrink-0 place-items-center rounded-full font-display text-base font-extrabold roomy:size-10 roomy:text-lg',
                      scored || tile.kind === 'held' ? 'bg-stage-950 text-gold' : 'bg-stage-900/70 text-ink-muted',
                    )}
                  >
                    {pad(i + 1)}
                  </span>
                  <span className="min-w-0 flex-1 truncate font-display text-[1.35rem] font-extrabold uppercase leading-none tracking-wide roomy:text-[1.7rem] big:text-[2rem]">
                    {answer.text}
                  </span>
                  {label && (
                    <span
                      className="max-w-[45%] shrink-0 truncate rounded-full bg-stage-950 px-2 py-0.5 font-display text-[0.7rem] roomy:px-2.5 roomy:text-xs font-extrabold uppercase tracking-wider"
                      style={{ color: byColor }}
                    >
                      {label}
                    </span>
                  )}
                  <span
                    className={cn(
                      'grid h-8 min-w-11 shrink-0 place-items-center rounded-xl px-1.5 font-display text-xl font-extrabold tabular roomy:h-10 roomy:min-w-14 roomy:text-2xl big:h-11 big:min-w-16 big:text-[1.75rem]',
                      scored
                        ? 'bg-stage-950 text-gold'
                        : tile.kind === 'held'
                          ? 'bg-stage-950 text-ink'
                          : missed
                            ? 'bg-stage-800 text-ink-muted line-through'
                            : 'bg-stage-800/80 text-ink-muted',
                    )}
                  >
                    {scored ? `+${tile.points}` : tile.points}
                  </span>
                </div>
              </div>
            </li>
          )
        })}
      </ol>
    </section>
  )
}
