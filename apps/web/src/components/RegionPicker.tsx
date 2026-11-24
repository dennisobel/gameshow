import { useId } from 'react'
import { CheckIcon } from '@phosphor-icons/react'
import { useGame } from '@/game/GameContext'
import { regionName } from '@/game/region'
import { cn } from '@/lib/utils'

/**
 * "Questions from": Global, or one of the regions the editor has written enough for.
 *
 * It is on screen only when there is a choice to make, and it says what the choice does,
 * so nothing is decided for the player behind their back: a region means mostly questions
 * from there with some for everyone, Global means only what is written for everyone.
 * The choice is remembered on this phone. A friend who joins plays the host's choice.
 */
export function RegionPicker({ className }: { className?: string }) {
  const { regions, region, setRegion, play, ready } = useGame()
  const id = useId()
  if (!ready || regions.length === 0) return null

  const options = [{ code: '', label: 'Global' }, ...regions.map((r) => ({ code: r.code, label: regionName(r.code) }))]

  return (
    <div className={className}>
      <p id={id} className="mb-1.5 px-1 font-display text-sm font-bold uppercase tracking-[0.22em] text-ink-muted">
        Questions from
      </p>
      <div className="flex flex-wrap gap-2" role="radiogroup" aria-labelledby={id} aria-describedby={`${id}-note`}>
        {options.map((o) => {
          const selected = o.code === region
          return (
            <button
              key={o.code || 'global'}
              type="button"
              role="radio"
              aria-checked={selected}
              onClick={() => {
                setRegion(o.code)
                play('tap')
              }}
              className={cn(
                'inline-flex min-h-11 items-center gap-1.5 rounded-full border-2 px-4 font-display text-base font-bold uppercase tracking-wide transition-[transform,border-color,background-color] duration-150 active:scale-[0.97]',
                selected ? 'border-gold bg-stage-700 text-gold' : 'border-transparent bg-stage-800/70 text-ink hover:bg-stage-700/80',
              )}
            >
              {selected && <CheckIcon size={14} weight="bold" aria-hidden="true" />}
              {o.label}
            </button>
          )
        })}
      </div>
      <p id={`${id}-note`} className="mt-1.5 px-1 text-xs font-semibold text-ink-muted">
        {region ? `Mostly questions from ${regionName(region)}, with some for everyone.` : 'Questions written for everyone.'}
      </p>
    </div>
  )
}
