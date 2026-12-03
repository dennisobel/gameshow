import type { ReactNode } from 'react'
import { ArrowLeftIcon, GearSixIcon, SpeakerHighIcon, SpeakerSlashIcon } from '@phosphor-icons/react'
import { IconButton } from './ui/button'
import { useGame } from '@/game/GameContext'
import { cn } from '@/lib/utils'

export type StageTheme = 'default' | 'final' | 'sudden' | 'win'

const THEME_GLOW: Record<StageTheme, [string, string]> = {
  default: ['var(--color-host)', 'var(--color-p2)'],
  final: ['var(--color-ember)', 'var(--color-gold)'],
  sudden: ['#e2244a', 'var(--color-ember)'],
  win: ['var(--color-gold)', 'var(--color-host)'],
}

/** Studio backdrop: top spotlight, sweeping beams and a floor glow. */
export function StageBackdrop({ theme = 'default', bulbs = false }: { theme?: StageTheme; bulbs?: boolean }) {
  const [a, b] = THEME_GLOW[theme]
  return (
    <div className="pointer-events-none absolute inset-0 overflow-hidden" aria-hidden="true">
      <div
        className="absolute inset-0 transition-[background] duration-700"
        style={{
          background: `radial-gradient(120% 60% at 50% -10%, color-mix(in oklab, ${a} 38%, transparent), transparent 60%),
             radial-gradient(90% 40% at 50% 115%, color-mix(in oklab, ${b} 22%, transparent), transparent 70%),
             linear-gradient(180deg, var(--color-stage-900), var(--color-stage-950))`,
        }}
      />
      <div
        className="absolute -left-1/4 -top-10 h-[70%] w-2/3 origin-top animate-sweep opacity-40 blur-2xl"
        style={{ background: `linear-gradient(180deg, color-mix(in oklab, ${a} 45%, transparent), transparent 80%)`, clipPath: 'polygon(45% 0, 55% 0, 100% 100%, 0 100%)' }}
      />
      <div
        className="absolute -right-1/4 -top-10 h-[70%] w-2/3 origin-top animate-sweep opacity-30 blur-2xl [animation-direction:alternate-reverse]"
        style={{ background: `linear-gradient(180deg, color-mix(in oklab, ${b} 45%, transparent), transparent 80%)`, clipPath: 'polygon(45% 0, 55% 0, 100% 100%, 0 100%)' }}
      />
      {bulbs && <Marquee />}
    </div>
  )
}

/** A row of chasing marquee bulbs along the top edge — classic TV-studio signage. */
export function Marquee({ className }: { className?: string }) {
  return (
    // Fourteen bulbs on a phone; a wider screen gets one more in every gap, so they stay as
    // close together as they look on a phone instead of spreading thin.
    <div className={cn('absolute inset-x-6 top-2 flex justify-between', className)}>
      {Array.from({ length: 27 }, (_, i) => (
        <span
          key={i}
          className={cn('size-1.5 animate-chase rounded-full bg-gold shadow-[0_0_8px_2px_rgba(255,201,64,0.6)]', i % 2 === 1 && 'max-md:hidden')}
          style={{ animationDelay: (i >> 1) % 2 ? '0.8s' : '0s' }}
        />
      ))}
    </div>
  )
}

/** A screen: the whole window, with the safe areas and side margins every screen needs.
 *  The header spans it; the content sits in a Column. */
export function ScreenShell({ children, className }: { children: ReactNode; className?: string }) {
  return <div className={cn('safe-top safe-bottom relative flex h-full flex-col px-4 sm:px-6 lg:px-10', className)}>{children}</div>
}

const COLUMN = {
  /** The width of a comfortable form, centred on bigger screens. */
  narrow: 'max-w-lg',
  /** One column that grows a little on a tablet: results and announcements. */
  medium: 'max-w-xl md:max-w-2xl',
  /** One column on a phone or tablet, and room for two side by side on a laptop. */
  wide: 'max-w-xl md:max-w-2xl lg:max-w-6xl big:max-w-7xl',
}

/** On a laptop, the side-by-side parts of a screen sit on cards of their own, so two
 *  columns read as two groups rather than as one wide sprawl. On smaller screens there is
 *  one column and no card. */
export const LAPTOP_PANEL =
  'lg:rounded-[28px] lg:border lg:border-white/10 lg:bg-stage-850/60 lg:p-6 lg:shadow-[0_24px_60px_-30px_rgba(0,0,0,0.7)] lg:backdrop-blur'

/** Where a screen's content goes: as wide as the screen on a phone, centred and kept to a
 *  readable width on anything bigger. */
export function Column({ size = 'narrow', className, children }: { size?: keyof typeof COLUMN; className?: string; children: ReactNode }) {
  return <div className={cn('mx-auto w-full', COLUMN[size], className)}>{children}</div>
}

/** "ON AIR" badge. */
export function LiveBadge() {
  return (
    <span
      role="img"
      aria-label="Live show"
      className="inline-flex h-8 items-center gap-1.5 rounded-full border border-wrong/40 bg-wrong/15 px-3 font-display text-sm font-extrabold uppercase tracking-[0.18em] text-[#ff9aa4]"
    >
      <span className="relative flex size-2">
        <span className="absolute inset-0 animate-pulse-ring rounded-full bg-wrong" />
        <span className="relative size-2 rounded-full bg-wrong" />
      </span>
      Live
    </span>
  )
}

export function SoundToggle() {
  const { settings, updateSettings } = useGame()
  const muted = !settings.sound && !settings.hostVoice && !settings.music
  return (
    <IconButton
      label={muted ? 'Unmute sound' : 'Mute sound'}
      aria-pressed={muted}
      onClick={() => updateSettings({ sound: muted, hostVoice: muted, music: muted })}
    >
      {muted ? <SpeakerSlashIcon size={22} weight="bold" /> : <SpeakerHighIcon size={22} weight="bold" />}
    </IconButton>
  )
}

export function SettingsButton() {
  const { setOverlay } = useGame()
  return (
    <IconButton label="Settings" onClick={() => setOverlay('settings')}>
      <GearSixIcon size={22} weight="bold" />
    </IconButton>
  )
}

interface TopBarProps {
  onBack?: () => void
  title?: ReactNode
  left?: ReactNode
  right?: ReactNode
}

export function TopBar({ onBack, title, left, right }: TopBarProps) {
  return (
    <header className="relative z-10 flex h-12 shrink-0 items-center gap-2">
      <div className="flex min-w-12 items-center">
        {onBack ? (
          <IconButton label="Back" onClick={onBack}>
            <ArrowLeftIcon size={22} weight="bold" />
          </IconButton>
        ) : (
          left
        )}
      </div>
      <div className="min-w-0 flex-1 text-center">{title}</div>
      <div className="flex min-w-12 items-center justify-end gap-2">
        {right ?? (
          <>
            <SoundToggle />
            <SettingsButton />
          </>
        )}
      </div>
    </header>
  )
}

/** Animated dots: somebody is busy answering. */
export function Dots({ className }: { className?: string }) {
  return (
    <span className={cn('inline-flex items-center gap-1', className)} aria-hidden="true">
      {[0, 1, 2].map((i) => (
        <span key={i} className="size-1.5 animate-dots rounded-full bg-current" style={{ animationDelay: `${i * 0.15}s` }} />
      ))}
    </span>
  )
}

/** Small uppercase label used above sections. */
export function Eyebrow({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <p className={cn('font-display text-sm font-bold uppercase tracking-[0.22em] text-ink-muted', className)}>{children}</p>
  )
}
