import type { ReactNode } from 'react'
import {
  ArchiveIcon,
  GlobeHemisphereWestIcon,
  HourglassMediumIcon,
  PencilSimpleLineIcon,
  RadioIcon,
  RobotIcon,
  UserIcon,
  BookOpenTextIcon,
} from '@phosphor-icons/react'
import { cn } from '@/lib/cn'
import { GLOBAL, regionName } from '@/lib/regions'
import type { Difficulty, Source, Status } from '@/api/types'

type Tone = 'neutral' | 'gold' | 'violet' | 'good' | 'warning' | 'critical'

const tones: Record<Tone, string> = {
  neutral: 'bg-white/6 text-ink-soft ring-line',
  gold: 'bg-gold/12 text-gold ring-gold/30',
  violet: 'bg-host/15 text-host-text ring-host/30',
  good: 'bg-good/15 text-good-text ring-good/35',
  warning: 'bg-warning/12 text-warning ring-warning/30',
  critical: 'bg-critical/15 text-error-text ring-critical/40',
}

export function Badge({ tone = 'neutral', icon, children, className, title }: { tone?: Tone; icon?: ReactNode; children: ReactNode; className?: string; title?: string }) {
  return (
    <span
      title={title}
      className={cn('inline-flex h-6 items-center gap-1.5 whitespace-nowrap rounded-full px-2.5 text-xs font-bold ring-1 ring-inset', tones[tone], className)}
    >
      {icon}
      {children}
    </span>
  )
}

const statusLook: Record<Status, { tone: Tone; label: string; icon: ReactNode }> = {
  draft: { tone: 'neutral', label: 'Draft', icon: <PencilSimpleLineIcon size={13} weight="bold" aria-hidden="true" /> },
  review: { tone: 'gold', label: 'Awaiting review', icon: <HourglassMediumIcon size={13} weight="bold" aria-hidden="true" /> },
  approved: { tone: 'good', label: 'Live', icon: <RadioIcon size={13} weight="bold" aria-hidden="true" /> },
  retired: { tone: 'neutral', label: 'Archived', icon: <ArchiveIcon size={13} weight="bold" aria-hidden="true" /> },
}

export const statusLabel = (s: Status) => statusLook[s].label

/** A status is always an icon and a word, so it never depends on telling two colours apart. */
export function StatusBadge({ status, className }: { status: Status; className?: string }) {
  const l = statusLook[status]
  return (
    <Badge tone={l.tone} icon={l.icon} className={cn(status === 'retired' && 'opacity-75', className)}>
      {l.label}
    </Badge>
  )
}

/** Where a question applies: Global, or a country by its code, with the name on hover. */
export function RegionTag({ code, showName }: { code: string; showName?: boolean }) {
  if (code === GLOBAL) {
    return (
      <Badge icon={<GlobeHemisphereWestIcon size={13} weight="bold" aria-hidden="true" />} title="Suits players anywhere">
        Global
      </Badge>
    )
  }
  return (
    <Badge tone="violet" title={regionName(code)}>
      <span className="tabular tracking-wide">{code}</span>
      {showName && <span className="font-semibold">{regionName(code)}</span>}
    </Badge>
  )
}

const sourceLook: Record<Source, { label: string; icon: ReactNode; title: string }> = {
  human: { label: 'Written by a person', icon: <UserIcon size={13} weight="bold" aria-hidden="true" />, title: 'Written in the back office' },
  ai: { label: 'AI draft', icon: <RobotIcon size={13} weight="bold" aria-hidden="true" />, title: 'Written by the AI pipeline' },
  seed: { label: 'Starter bank', icon: <BookOpenTextIcon size={13} weight="bold" aria-hidden="true" />, title: 'From the hand-written starter bank that ships with the game' },
}

export const sourceName = (s: Source) => sourceLook[s].label

export function SourceTag({ source, short }: { source: Source; short?: boolean }) {
  const l = sourceLook[source]
  return (
    <Badge icon={l.icon} title={l.title}>
      {short ? { human: 'Person', ai: 'AI', seed: 'Starter' }[source] : l.label}
    </Badge>
  )
}

export const difficultyLabel: Record<Difficulty, string> = { easy: 'Easy', medium: 'Medium', hard: 'Hard', insane: 'Insane' }
const difficultyPips: Record<Difficulty, number> = { easy: 1, medium: 2, hard: 3, insane: 4 }

/** Four pips and a word. The pips show the order at a glance; the word says it plainly. */
export function Difficulty({ level }: { level: Difficulty }) {
  return (
    <span className="inline-flex items-center gap-2 text-[13px] text-ink-soft">
      <span className="inline-flex gap-0.5" aria-hidden="true">
        {[1, 2, 3, 4].map((i) => (
          <span key={i} className={cn('size-1.5 rounded-full', i <= difficultyPips[level] ? 'bg-gold' : 'bg-white/15')} />
        ))}
      </span>
      {difficultyLabel[level]}
    </span>
  )
}

export function CategoryDot({ color, className }: { color: string; className?: string }) {
  return <span className={cn('inline-block size-2.5 shrink-0 rounded-full', className)} style={{ background: color }} aria-hidden="true" />
}
