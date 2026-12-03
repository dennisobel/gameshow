import { FireIcon } from '@phosphor-icons/react'
import { useGame } from '@/game/GameContext'
import { cn } from '@/lib/utils'

/**
 * The game's rounds as a row of dots: who won each one played so far (their initial, in
 * their colour), and the round that is `highlight`ed (the one being played, or the one up
 * next) in gold. Every dot says what it shows to a screen reader too.
 */
export function RoundTrack({ highlight, highlightLabel = 'up next', className }: { highlight: number; highlightLabel?: string; className?: string }) {
  const { state } = useGame()
  return (
    <div className={cn('flex items-center gap-2', className)} aria-label="Round history">
      {state.deck.map((def, i) => {
        const rec = state.history.find((h) => h.number === i + 1 && h.kind !== 'sudden')
        const lit = i === highlight
        return (
          <div key={i} className="flex flex-col items-center gap-1">
            <span
              className={cn(
                'grid size-10 place-items-center rounded-full border-2 font-display text-base font-extrabold',
                rec?.winner === 0 && 'border-p1 bg-p1 text-stage-950',
                rec?.winner === 1 && 'border-p2 bg-p2 text-stage-950',
                rec && rec.winner === null && 'border-stage-500 bg-stage-700 text-ink-muted',
                !rec && (lit ? 'border-gold text-gold' : 'border-stage-600 text-ink-muted'),
              )}
              aria-label={
                rec
                  ? `Round ${i + 1}: ${rec.winner === null ? 'nobody' : state.players[rec.winner].name}`
                  : `Round ${i + 1}: ${lit ? highlightLabel : 'to play'}`
              }
            >
              {rec ? (rec.winner === null ? '–' : state.players[rec.winner].name[0].toUpperCase()) : def.kind === 'final' ? <FireIcon size={18} weight="fill" /> : i + 1}
            </span>
            <span className="text-[0.65rem] font-bold uppercase tracking-wider text-ink-muted">R{i + 1}</span>
          </div>
        )
      })}
    </div>
  )
}
