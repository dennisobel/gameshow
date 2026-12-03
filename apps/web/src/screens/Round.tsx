import { useEffect, useId, useRef, useState } from 'react'
import { AnimatePresence, motion, useAnimationControls } from 'motion/react'
import {
  CheckIcon,
  EyeIcon,
  FireIcon,
  HandTapIcon,
  HourglassIcon,
  LightningIcon,
  LockSimpleIcon,
  SnowflakeIcon,
  XIcon,
} from '@phosphor-icons/react'
import { useGame } from '@/game/GameContext'
import type { PlayerId, RoundState, Submission } from '@/game/machine'
import { AnswerBoard } from '@/components/AnswerBoard'
import { RoundTrack } from '@/components/RoundTrack'
import { HostBlock } from '@/components/Host'
import { PlayerAvatar } from '@/components/PlayerAvatar'
import { ScoreBar, TimerRing, type ChipStatus } from '@/components/ScoreBar'
import { CountdownOverlay, StrikeOverlay } from '@/components/Overlays'
import { Column, Dots, ScreenShell, SettingsButton, SoundToggle, TopBar } from '@/components/Stage'
import { Button } from '@/components/ui/button'
import { useMedia, useNow } from '@/lib/hooks'
import { cn } from '@/lib/utils'

const colorOf = (p: PlayerId) => (p === 0 ? 'var(--color-p1)' : 'var(--color-p2)')
const variantOf = (p: PlayerId): 'p1' | 'p2' => (p === 0 ? 'p1' : 'p2')
const hasSub = (r: RoundState, p: PlayerId) => r.subs.some((s) => s.player === p)
const answerOpen = (r: RoundState) => r.frozenAt === null && (r.phase === 'faceoff' || (r.phase === 'steal' && r.stealOpen))

/** May this phone's player lock an answer right now? In the face-off anyone
 *  may; a reply belongs to one player only. */
const myTurn = (r: RoundState) => answerOpen(r) && (r.phase === 'faceoff' ? !hasSub(r, 0) : r.stealBy === 0)

/** The words on the button a locked answer points at, or null while this phone
 *  has not been told which button it was. */
const textOf = (r: RoundState, s: Submission | null) => (s && s.option !== null ? (r.options[s.option]?.text ?? null) : null)

/** The board slot of the answer waiting to be beaten, or -1. */
const heldSlot = (r: RoundState) => r.tiles.findIndex((t) => t.kind === 'held')

/** Is the other player's "choosing" signal on right now? Shows that they are
 *  busy, never which answer they are looking at. */
function useOpponentChoosing(r: RoundState): boolean {
  const { state } = useGame()
  const now = useNow(answerOpen(r), 250)
  const fromSnapshot = r.choosingUntil[1] > 0 && now >= r.choosingFrom[1] && now < r.choosingUntil[1]
  return fromSnapshot || now < state.opponentChoosingUntil
}

/* ------------------------------ header ------------------------------ */

function RoundChip({ r }: { r: RoundState }) {
  const { state } = useGame()
  const label = r.def.kind === 'sudden' ? 'Sudden death' : `Round ${r.number} / ${state.deck.length}`
  return (
    <span className="inline-flex h-9 items-center rounded-full border border-white/10 bg-stage-800/80 px-3 font-display text-base font-extrabold uppercase tracking-[0.14em] text-ink">
      {label}
    </span>
  )
}

function RoundBadge({ r }: { r: RoundState }) {
  if (r.def.kind === 'double')
    return (
      <span className="inline-flex items-center gap-1 rounded-full bg-host px-2.5 py-1 font-display text-sm font-extrabold uppercase tracking-wider text-white">
        <LightningIcon size={14} weight="fill" /> Double ×2
      </span>
    )
  if (r.def.kind === 'final')
    return (
      <span className="inline-flex items-center gap-1 rounded-full bg-linear-to-r from-gold to-ember px-2.5 py-1 font-display text-sm font-extrabold uppercase tracking-wider text-stage-950">
        <FireIcon size={14} weight="fill" /> Final ×3
      </span>
    )
  if (r.def.kind === 'sudden')
    return <span className="rounded-full bg-wrong px-2.5 py-1 font-display text-sm font-extrabold uppercase tracking-wider text-white">Winner takes all</span>
  return null
}

/* --------------------------- control deck --------------------------- */

function DeckCard({ children, className, tone }: { children: React.ReactNode; className?: string; tone?: string }) {
  return (
    <motion.div
      initial={{ y: 16, opacity: 0 }}
      animate={{ y: 0, opacity: 1 }}
      exit={{ y: -8, opacity: 0, transition: { duration: 0.12 } }}
      className={cn('rounded-3xl border bg-stage-800/85 p-3 backdrop-blur', className)}
      style={{ borderColor: tone ?? 'rgba(255,255,255,0.1)' }}
    >
      {children}
    </motion.div>
  )
}

/** One player's side of the face-off. Yours brings the choices back up if you
 *  put them away; the other player's says whether they are thinking or choosing. */
function Lane({ r, p, onChoose }: { r: RoundState; p: PlayerId; onChoose: () => void }) {
  const { state } = useGame()
  const player = state.players[p]
  const mine = p === 0
  const computer = state.controllers[p] === 'bot'
  const choosing = useOpponentChoosing(r)
  const color = colorOf(p)

  return (
    <div className="flex min-w-0 flex-col gap-1">
      <p className="truncate px-1 font-display text-sm font-extrabold uppercase tracking-[0.16em]" style={{ color }}>
        {mine ? 'You' : player.name}
        {computer && !mine && player.name.trim().toLowerCase() !== 'computer' ? ' · computer' : ''}
      </p>
      {mine ? (
        <Button variant={variantOf(p)} size="lg" block className="h-16 text-2xl" onClick={onChoose} aria-label="Show the choices">
          <HandTapIcon size={24} weight="bold" /> Choose
        </Button>
      ) : (
        <div className="flex h-16 items-center gap-2 rounded-2xl border border-white/10 bg-stage-950/60 px-3 text-ink-soft" role="status">
          <PlayerAvatar player={p} variant={player.avatar} size={32} mood="neutral" />
          <span className="min-w-0 font-bold">
            <span className="block truncate text-sm">{choosing ? 'Choosing' : 'Thinking'}</span>
            <Dots className="text-ink-muted" />
          </span>
        </div>
      )}
    </div>
  )
}

/** The answer on stage: who chose it, what it says and, once it is turned over,
 *  what that did to the round. */
function RevealCallout({ r }: { r: RoundState }) {
  const { state } = useGame()
  const sub = r.current
  if (!sub) return null
  const p = sub.player
  const player = state.players[p]
  const color = colorOf(p)
  const you = p === 0
  const who = you ? 'You' : player.name
  const no = sub.tile !== null ? `No. ${sub.tile + 1}` : ''
  const said = textOf(r, sub) ?? '…'
  // Board answers run from "ID" to "Someone else's cooking": size the long ones
  // down so the whole answer is always readable.
  const size = said.length > 19 ? 'text-[1.6rem]' : said.length > 13 ? 'text-[2rem]' : 'text-[2.5rem]'

  let tone = 'var(--color-gold)'
  let heading = r.isSteal ? `${who} ${you ? 'go' : 'goes'} for the steal` : `${who} ${you ? 'were' : 'was'} first`
  let status: React.ReactNode

  switch (r.phase) {
    case 'held':
      status = (
        <span className="text-gold">
          {no} on the board · can be beaten
        </span>
      )
      break
    case 'correct':
      tone = 'var(--color-correct)'
      if (r.stolen) heading = `${who} ${you ? 'steal' : 'steals'} it`
      else if (sub.tile !== 0) heading = `${who} ${you ? 'keep' : 'keeps'} it`
      status = (
        <span className="inline-flex items-center gap-1.5 text-correct">
          <CheckIcon size={18} weight="bold" /> {r.stolen ? 'Stolen!' : sub.tile === 0 ? 'Top answer' : 'Not beaten'} · +{r.awarded}
        </span>
      )
      break
    case 'wrong':
      tone = 'var(--color-wrong)'
      status = (
        <span className="inline-flex items-center gap-1.5 text-[#ff9aa4]">
          <XIcon size={18} weight="bold" /> {no} · not enough
        </span>
      )
      break
    case 'late':
      tone = 'var(--color-stage-500)'
      heading = `${who} picked`
      status = (
        <span className="inline-flex items-center gap-1.5 text-ink-soft">
          <HourglassIcon size={18} weight="bold" /> {no} on the board · too slow
        </span>
      )
      break
    default:
      status = (
        <span className="inline-flex items-center gap-2 text-gold">
          Checking the board <Dots />
        </span>
      )
  }

  return (
    <DeckCard tone={tone} className="border-2 [@media(max-height:700px)]:py-2">
      <div className="flex items-center gap-2">
        <PlayerAvatar player={p} variant={player.avatar} size={30} mood={r.phase === 'wrong' ? 'sad' : 'happy'} />
        <p className="flex-1 truncate font-display text-sm font-extrabold uppercase tracking-[0.14em]" style={{ color }}>
          {heading}
        </p>
        {r.phase === 'reveal' && <span className="text-xs font-bold text-ink-muted">{(sub.at / 1000).toFixed(1)}s</span>}
      </div>
      <motion.p
        key={`${sub.player}-${sub.at}-${r.phase}`}
        initial={{ scale: r.phase === 'reveal' ? 0.7 : 1.15, opacity: 0 }}
        animate={{ scale: 1, opacity: 1 }}
        transition={{ type: 'spring', damping: 13, stiffness: 260 }}
        className={cn(
          'my-0.5 text-center font-display font-black uppercase italic leading-[1.1] text-balance [@media(max-height:700px)]:text-[1.5rem]',
          size,
          r.phase === 'wrong' ? 'text-[#ff9aa4] line-through decoration-4' : 'text-ink',
        )}
      >
        “{said}”
      </motion.p>
      <p className="text-center font-display text-lg font-extrabold uppercase tracking-wider" role="status">
        {status}
      </p>
      {r.phase === 'correct' && r.streakBonus && (
        <p className="mt-1.5 flex items-center justify-center gap-1.5 rounded-full bg-ember/20 py-1 font-display text-sm font-extrabold uppercase tracking-wider text-gold">
          <FireIcon size={16} weight="fill" /> {state.players[p].streak} answer streak · ×2 points
        </p>
      )}
    </DeckCard>
  )
}

/** The reply: one player's single chance to beat the answer that is held. */
function StealCard({ r, onChoose }: { r: RoundState; onChoose: () => void }) {
  const { state } = useGame()
  const p = r.stealBy!
  const player = state.players[p]
  const mine = p === 0
  const choosing = useOpponentChoosing(r)
  const slot = heldSlot(r)
  const held = slot >= 0 ? r.def.question.answers[slot].text : ''
  return (
    <DeckCard tone="var(--color-ember)" className="border-2">
      <motion.p
        initial={{ scale: 1.6, opacity: 0 }}
        animate={{ scale: 1, opacity: 1 }}
        transition={{ type: 'spring', damping: 11 }}
        className="ember-text text-center font-display text-4xl font-black uppercase italic leading-none"
      >
        Steal chance!
      </motion.p>
      <p className="mb-2 mt-1 text-center font-display text-lg font-extrabold uppercase leading-tight tracking-wide text-balance" style={{ color: colorOf(p) }}>
        {mine ? 'Pick' : `${player.name} needs`} a higher answer than “{held}”
      </p>
      {!r.stealOpen ? (
        <p className="flex items-center justify-center gap-2 text-sm font-bold text-ink-soft">
          {mine ? 'Your' : `${player.name}'s`} answer is already in <Dots />
        </p>
      ) : mine ? (
        <Button variant={variantOf(p)} size="lg" block className="h-16 text-2xl" onClick={onChoose} aria-label="Show the choices">
          <HandTapIcon size={24} weight="bold" /> Choose
        </Button>
      ) : (
        <p className="flex items-center justify-center gap-2 font-bold text-ink-soft" role="status">
          {player.name} is {choosing ? 'choosing' : 'thinking'} <Dots />
        </p>
      )}
    </DeckCard>
  )
}

function OutcomeCard({ r }: { r: RoundState }) {
  const { state } = useGame()
  const w = r.winner
  const done = r.phase === 'done'
  const last = r.def.kind === 'sudden'
  return (
    <DeckCard tone={w !== null ? colorOf(w) : undefined} className="flex flex-col gap-2.5">
      {w !== null ? (
        <div className="flex items-center gap-2.5">
          <PlayerAvatar player={w} variant={state.players[w].avatar} size={44} />
          <div className="min-w-0 flex-1">
            <p className="truncate font-display text-2xl font-black uppercase italic leading-none" style={{ color: colorOf(w) }}>
              {w === 0 ? 'You' : state.players[w].name} {r.stolen ? (w === 0 ? 'steal it' : 'steals it') : w === 0 ? 'take it' : 'takes it'}
            </p>
            <p className="text-sm font-bold text-ink-muted">{last ? 'Sudden death winner' : `Round ${r.number} · ${r.stolen ? 'stolen' : 'face-off'}`}</p>
          </div>
          <span className="font-display text-4xl font-black italic text-gold">+{r.awarded}</span>
        </div>
      ) : (
        <div className="text-center">
          <p className="font-display text-3xl font-black uppercase italic leading-none text-ink">Nobody scores</p>
          <p className="text-sm font-bold text-ink-muted">The board keeps these points.</p>
        </div>
      )}
      <p className="flex items-center justify-center gap-2 text-sm font-bold text-ink-soft" role="status">
        <EyeIcon size={18} weight="bold" /> {done ? (last ? 'On to the result' : 'On to the round results') : 'Revealing the board'} <Dots />
      </p>
    </DeckCard>
  )
}

function Deck({ r, onChoose }: { r: RoundState; onChoose: () => void }) {
  const { state } = useGame()
  const key =
    r.phase === 'reveal' || r.phase === 'correct' || r.phase === 'held' || r.phase === 'wrong' || r.phase === 'late'
      ? `callout-${r.current?.player}-${r.current?.at}`
      : r.phase === 'boardReveal' || r.phase === 'done'
        ? 'outcome'
        : r.phase === 'countdown'
          ? 'question'
          : r.phase

  let body: React.ReactNode
  switch (r.phase) {
    case 'question':
    case 'countdown':
      body = (
        <DeckCard className="text-center">
          <p className="font-display text-2xl font-black uppercase italic text-ink">Get ready</p>
          <p className="text-sm font-bold text-ink-muted text-balance">
            First to lock an answer sets the bar. Only a higher answer beats it{r.def.multiplier > 1 ? ` · every answer ×${r.def.multiplier}` : ''}.
          </p>
          <div className="mt-2 flex justify-center gap-2">
            {([0, 1] as PlayerId[]).map((p) => (
              <span key={p} className="inline-flex items-center gap-1.5 rounded-full bg-stage-950/70 px-2.5 py-1 text-sm font-bold" style={{ color: colorOf(p) }}>
                <PlayerAvatar player={p} variant={state.players[p].avatar} size={20} /> {state.players[p].name}
              </span>
            ))}
          </div>
        </DeckCard>
      )
      break
    case 'faceoff':
      body = (
        <motion.div initial={{ y: 16, opacity: 0 }} animate={{ y: 0, opacity: 1 }} className="flex flex-col gap-1.5">
          <div className="grid grid-cols-2 gap-2 max-[359px]:grid-cols-1">
            <Lane r={r} p={0} onChoose={onChoose} />
            <Lane r={r} p={1} onChoose={onChoose} />
          </div>
          <p className="text-center text-xs font-bold uppercase tracking-wider text-ink-muted">The top answer wins outright · anything else can be beaten</p>
        </motion.div>
      )
      break
    case 'reveal':
    case 'correct':
    case 'held':
    case 'wrong':
    case 'late':
      body = <RevealCallout r={r} />
      break
    case 'steal':
      body = <StealCard r={r} onChoose={onChoose} />
      break
    case 'timeUp': {
      const slot = heldSlot(r)
      body = (
        <DeckCard tone="var(--color-wrong)" className="border-2 text-center">
          <HourglassIcon size={34} weight="fill" className="mx-auto text-wrong" />
          <p className="font-display text-4xl font-black uppercase italic leading-none text-ink">Time's up!</p>
          <p className="text-sm font-bold text-ink-muted">
            {r.stealBy !== null
              ? `${r.stealBy === 0 ? 'You' : state.players[r.stealBy].name} ran out of time.${slot >= 0 ? ` “${r.def.question.answers[slot].text}” stands.` : ''}`
              : 'Nobody locked in an answer.'}
          </p>
        </DeckCard>
      )
      break
    }
    default:
      body = <OutcomeCard r={r} />
  }

  return (
    <div className="min-h-34">
      <AnimatePresence mode="wait">
        <motion.div key={key}>{body}</motion.div>
      </AnimatePresence>
    </div>
  )
}

/* ---------------------------- the choices ---------------------------- */

/**
 * The board's answers as buttons. Tap one to pick it, then lock it in; tapping
 * the same one again locks it too. Nothing here says what a choice is worth:
 * the phone is not told until the server turns that answer over.
 *
 * On a phone or tablet the choices rise from the bottom of the screen. On a laptop they
 * are "docked": they take the place of the controls in the column beside the board, so
 * the board stays in view while you choose. With a keyboard, 1 to 8 pick an answer
 * (pressing it again locks it, as a second tap does) and Enter locks the one picked.
 */
function ChoiceSheet({ r, onClose, docked = false }: { r: RoundState; onClose: () => void; docked?: boolean }) {
  const { state, showToast, lockAnswer, sendChoosing, freezeClock } = useGame()
  const titleId = useId()
  const [selected, setSelected] = useState<number | null>(null)
  const [sending, setSending] = useState(false)
  const p = state.players[0]
  const opp = state.players[1]
  const color = colorOf(0)
  const steal = r.phase === 'steal'
  // These buttons stay on screen for a moment while the sheet slides away, still
  // holding the round as it was when it was this player's turn. Whether a press
  // may still count is read from the round as it is now.
  const running = state.round !== null && myTurn(state.round) && !state.paused
  const slot = heldSlot(r)
  const held = slot >= 0 ? r.def.question.answers[slot].text : ''

  // Keys act on the choices as they are now, so the handler is swapped in every render
  // and the listener itself is added once.
  const onKey = useRef<(e: KeyboardEvent) => void>(() => {})
  onKey.current = (e: KeyboardEvent) => {
    if (e.key === 'Escape') {
      onClose()
      return
    }
    if (e.altKey || e.ctrlKey || e.metaKey || e.repeat) return
    const target = e.target as HTMLElement | null
    if (target?.closest('input, textarea, select, [contenteditable]')) return
    if (/^[1-9]$/.test(e.key)) {
      const i = Number(e.key) - 1
      if (i < r.options.length && r.options[i].tile === null) {
        e.preventDefault()
        choose(i)
      }
    } else if (e.key === 'Enter' && selected !== null && target?.tagName !== 'BUTTON') {
      // (Enter on a focused button presses that button, which is what it should do.)
      e.preventDefault()
      lock(selected)
    }
  }
  useEffect(() => {
    const handler = (e: KeyboardEvent) => onKey.current(e)
    window.addEventListener('keydown', handler)
    return () => window.removeEventListener('keydown', handler)
  }, [])

  // A lock that lands closes these choices, because the round moves on. If it
  // does not (the game paused, or the server said no), let the player try again.
  useEffect(() => {
    if (!sending) return
    const id = window.setTimeout(() => setSending(false), 1500)
    return () => window.clearTimeout(id)
  }, [sending])

  const lock = (option: number) => {
    if (!running || sending) return
    // The server decides what happens next, including whether we were first.
    setSending(true)
    lockAnswer(option)
  }

  const choose = (option: number) => {
    if (!running || sending) return
    if (selected === option) {
      lock(option)
      return
    }
    setSelected(option)
    sendChoosing()
  }

  const freeze = () => {
    if (p.freezeUsed) {
      showToast('Freeze already used this game')
      return
    }
    freezeClock()
    showToast('Clock frozen · +3 seconds for both of you')
  }

  return (
    <motion.div
      role="dialog"
      aria-modal="false"
      aria-labelledby={titleId}
      initial={docked ? { y: 18, opacity: 0 } : { y: '100%' }}
      animate={docked ? { y: 0, opacity: 1, transition: { duration: 0.25, ease: [0.16, 1, 0.3, 1] } } : { y: 0, transition: { type: 'spring', damping: 30, stiffness: 340 } }}
      exit={docked ? { y: 10, opacity: 0, transition: { duration: 0.14, ease: 'easeIn' } } : { y: '100%', transition: { duration: 0.18, ease: 'easeIn' } }}
      className={cn(
        'flex flex-col gap-2.5 bg-stage-850',
        docked
          ? 'relative gap-3 rounded-[28px] border-2 p-5 shadow-[0_24px_60px_-20px_rgba(0,0,0,0.75)] short:gap-2 short:p-4'
          : // A strip across the bottom on a phone; a panel centred over the bottom of a tablet.
            'safe-bottom absolute inset-x-0 bottom-0 z-20 rounded-t-[30px] border-t-2 px-4 pt-3 shadow-[0_-24px_60px_-12px_rgba(0,0,0,0.7)] md:inset-x-auto md:bottom-4 md:left-1/2 md:w-[min(40rem,calc(100%-3rem))] md:-translate-x-1/2 md:rounded-[30px] md:border-2 md:px-5 md:pb-4',
      )}
      style={{ borderColor: color }}
    >
      <div className="flex items-center gap-2">
        <div className="min-w-0 flex-1">
          <p id={titleId} className="truncate font-display text-xl font-extrabold uppercase leading-none tracking-[0.1em]" style={{ color }}>
            {steal ? 'Steal it' : 'Pick your answer'}
          </p>
          <p className="truncate text-xs font-bold text-ink-muted">{steal ? `Beat “${held}” · No. ${slot + 1}` : 'Aim for the most popular'}</p>
        </div>
        <button
          type="button"
          onClick={freeze}
          aria-label={p.freezeUsed ? 'Freeze already used' : 'Freeze: adds 3 seconds to the clock, once a game'}
          className={cn(
            'flex h-11 shrink-0 items-center gap-1 rounded-xl border px-2 font-display text-sm font-extrabold uppercase leading-none',
            p.freezeUsed ? 'border-white/10 bg-stage-800 text-ink-muted opacity-70' : 'border-p2/60 bg-p2/15 text-p2',
          )}
        >
          <SnowflakeIcon size={18} weight="bold" /> {p.freezeUsed ? 'Used' : '+3s'}
        </button>
        <button
          type="button"
          onClick={onClose}
          aria-label="Hide the choices"
          className="grid size-11 shrink-0 place-items-center rounded-full bg-stage-700 text-ink-soft hover:text-ink"
        >
          <XIcon size={20} weight="bold" />
        </button>
      </div>

      <div role="group" aria-label={steal ? `Answers that might beat ${held}` : 'Answers to choose from'} className="grid grid-cols-2 gap-2">
        {r.options.map((o, i) => {
          // Already turned over: it is the answer on the board that has to be beaten.
          const taken = o.tile !== null
          const on = selected === i
          return (
            <button
              key={i}
              type="button"
              aria-pressed={on}
              aria-label={taken ? `${o.text}, already on the board` : o.text}
              disabled={taken || !running || sending}
              onClick={() => choose(i)}
              className={cn(
                'relative flex min-h-14 items-center justify-center rounded-2xl border-2 px-2.5 py-1.5 text-center font-display text-[1.1rem] font-extrabold uppercase leading-[1.05] tracking-wide text-balance transition-[transform,background-color,border-color,color] duration-100 last:odd:col-span-2 enabled:active:scale-[0.97] [@media(max-height:700px)]:min-h-12 short:min-h-12',
                taken
                  ? 'border-gold/40 bg-stage-900 text-ink-muted line-through'
                  : on
                    ? 'text-stage-950'
                    : 'border-white/15 bg-stage-800 text-ink disabled:opacity-60',
              )}
              style={on && !taken ? { borderColor: color, background: color, boxShadow: `0 0 0 4px color-mix(in oklab, ${color} 25%, transparent)` } : undefined}
            >
              {i < 9 && !taken && (
                <span className="absolute left-2.5 top-1.5 hidden font-display text-xs font-extrabold leading-none opacity-60 pointer-fine:block" aria-hidden="true">
                  {i + 1}
                </span>
              )}
              {o.text}
              {taken && (
                <span className="absolute -top-2 right-2 rounded-full bg-gold px-1.5 py-0.5 text-[0.65rem] font-extrabold leading-none tracking-wider text-stage-950">
                  No. {o.tile! + 1}
                </span>
              )}
            </button>
          )
        })}
      </div>

      <Button variant={variantOf(0)} size="xl" block className={docked ? 'short:h-14 short:text-[1.4rem]' : undefined} disabled={selected === null || !running || sending} onClick={() => selected !== null && lock(selected)}>
        <LockSimpleIcon size={24} weight="fill" /> {sending ? 'Locking…' : selected === null ? 'Pick an answer' : 'Lock it in'}
      </Button>
      <p className="pb-1 text-center text-xs font-bold uppercase tracking-wider text-ink-muted [@media(max-height:700px)]:hidden" aria-live="polite">
        {opp.name} cannot see what you pick.
        <span className="hidden pointer-fine:inline"> · Keys 1–{Math.min(9, r.options.length)} pick, Enter locks</span>
      </p>
    </motion.div>
  )
}

/* ------------------------------- screen ------------------------------- */

export function Round() {
  const { state } = useGame()
  // Keep rendering the last round while this screen animates out (state.round may already be null).
  const lastRound = useRef(state.round)
  if (state.round) lastRound.current = state.round
  const r = lastRound.current!
  const shake = useAnimationControls()
  const theme = r.def.kind === 'final' ? 'final' : r.def.kind === 'sudden' ? 'sudden' : 'default'
  const oppChoosing = useOpponentChoosing(r)

  // The choices come up by themselves whenever it is this player's turn to
  // answer, and go away when it stops being. A player can put them aside to look
  // at the board; that lasts until the next time answers open.
  const turn = myTurn(r) ? `${r.def.question.id}:${r.phase}` : ''
  const [putAside, setPutAside] = useState('')
  const sheetOpen = turn !== '' && putAside !== turn
  const desktop = useMedia('(min-width: 1024px)')
  const docked = desktop && sheetOpen

  useEffect(() => {
    if (r.phase === 'wrong') void shake.start({ x: [0, -12, 10, -8, 6, -3, 0], transition: { duration: 0.5 } })
  }, [r.phase, r.phaseStart, shake])

  const status = ([0, 1] as PlayerId[]).map((p): ChipStatus => {
    if (r.winner === p) return 'winner'
    if (r.struck.includes(p)) return 'struck'
    if (hasSub(r, p)) return 'locked'
    return p === 1 && oppChoosing ? 'thinking' : 'idle'
  }) as [ChipStatus, ChipStatus]

  const showTimer = r.deadline !== null && (r.phase === 'faceoff' || (r.phase === 'steal' && r.stealOpen))
  const hostSmall = r.phase === 'faceoff' || (r.phase === 'steal' && r.stealOpen)
  const countdownMs = r.phase === 'countdown' && r.nextAt !== null ? r.nextAt - r.phaseStart : 3300
  const slot = heldSlot(r)

  return (
    <motion.div animate={shake} className="relative h-full">
      <ScreenShell className="gap-2.5 md:gap-4 [@media(max-height:700px)]:gap-1.5">
        <TopBar
          left={<RoundChip r={r} />}
          title={<RoundBadge r={r} />}
          right={
            <>
              <SoundToggle />
              <SettingsButton />
            </>
          }
        />
        {/* A phone or tablet stacks it all: scores, host, question, board, controls. A
            laptop puts the board on the right and everything else on the left, so neither
            has to shrink to fit the height of the screen. */}
        <Column
          size="wide"
          className="flex flex-1 flex-col gap-2.5 md:gap-4 lg:grid lg:grid-cols-[minmax(0,25rem)_minmax(0,1fr)] lg:grid-rows-[auto_1fr] lg:gap-x-10 lg:gap-y-5 xl:grid-cols-[minmax(0,28rem)_minmax(0,1fr)] big:grid-cols-[minmax(0,32rem)_minmax(0,1fr)] big:gap-x-14 [@media(max-height:700px)]:gap-1.5"
        >
          <ScoreBar className="lg:col-span-2" status={status} center={showTimer ? <TimerRing deadline={r.deadline!} duration={r.duration} frozenAt={r.frozenAt} size={desktop ? 66 : 58} /> : undefined} />
          <div className="contents lg:flex lg:flex-col lg:justify-center-safe lg:gap-6 lg:short:gap-3">
            {/* On a laptop there is room to keep the whole game in view: who won each round so far. */}
            <RoundTrack highlight={r.def.kind === 'sudden' ? -1 : state.roundIndex} highlightLabel="being played" className="hidden lg:flex lg:short:hidden" />
            <HostBlock avatar={desktop ? (hostSmall ? 56 : 76) : hostSmall ? 48 : 64} size={desktop ? 'md' : 'sm'} />
            <motion.h2
              key={r.def.question.id}
              initial={{ y: 14, opacity: 0, filter: 'blur(6px)' }}
              animate={{ y: 0, opacity: 1, filter: 'blur(0px)' }}
              transition={{ delay: 0.25, duration: 0.45 }}
              className="px-1 text-center font-display text-[1.7rem] font-extrabold uppercase leading-[1.02] tracking-wide text-ink text-balance roomy:text-[2.2rem] lg:px-0 lg:text-left lg:text-[2.5rem] xl:text-[2.8rem] lg:short:text-[2.1rem] big:text-[3.3rem] [@media(max-height:700px)]:text-[1.3rem]"
            >
              {r.def.question.prompt}
            </motion.h2>
            <div className="max-lg:order-last max-lg:mt-auto">
              <AnimatePresence mode="wait" initial={false}>
                {docked ? (
                  <ChoiceSheet key={`docked-${turn}`} r={r} docked onClose={() => setPutAside(turn)} />
                ) : (
                  <motion.div key="deck" exit={{ opacity: 0, transition: { duration: 0.1 } }}>
                    <Deck r={r} onChoose={() => setPutAside('')} />
                  </motion.div>
                )}
              </AnimatePresence>
            </div>
          </div>
          <div className="lg:col-start-2 lg:row-start-2 lg:flex lg:flex-col lg:justify-center-safe">
            <AnswerBoard question={r.def.question} tiles={r.tiles} players={state.players} theme={theme} compact />
          </div>
        </Column>
      </ScreenShell>

      <AnimatePresence>{r.phase === 'countdown' && <CountdownOverlay key="countdown" phaseStart={r.phaseStart} duration={countdownMs} />}</AnimatePresence>
      <AnimatePresence>
        {r.phase === 'wrong' && <StrikeOverlay key={r.phaseStart} label={slot >= 0 ? `“${r.def.question.answers[slot].text}” stands` : undefined} />}
      </AnimatePresence>
      <AnimatePresence>{sheetOpen && !desktop && <ChoiceSheet key={turn} r={r} onClose={() => setPutAside(turn)} />}</AnimatePresence>
    </motion.div>
  )
}
