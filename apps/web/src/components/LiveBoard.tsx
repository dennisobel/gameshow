import type { ReactNode } from 'react'
import { BroadcastIcon, CaretRightIcon, ClockCounterClockwiseIcon, RobotIcon, TrophyIcon, UserIcon } from '@phosphor-icons/react'
import { useGame } from '@/game/GameContext'
import { ago, useLiveBoard, useMyRecord } from '@/game/liveBoard'
import type { ApiOnAir, ApiRecent } from '@/api/types'
import { PlayerAvatar } from './PlayerAvatar'
import { cn } from '@/lib/utils'

export type LiveSection = 'onAir' | 'top' | 'recent' | 'you'

/**
 * The Live board: what is being played right now, the top players, the latest results and
 * this player's own record. It shows names and scores, as the leaderboard always has, and
 * never a room code, so it cannot be used to get into anyone's game.
 *
 * `stack` puts the sections one under another (a side column, a sheet); `row` puts them
 * side by side (a strip across a wide screen). `bare` drops the card behind them, for
 * when the board is already inside one.
 */
export function LiveBoard({
  sections = ['onAir', 'top', 'recent', 'you'],
  layout = 'stack',
  bare = false,
  limit = 4,
  className,
}: {
  sections?: LiveSection[]
  layout?: 'stack' | 'row'
  bare?: boolean
  limit?: number
  className?: string
}) {
  const { ready } = useGame()
  const { board, failed } = useLiveBoard()
  const record = useMyRecord(ready && sections.includes('you'))

  const blocks: Record<LiveSection, ReactNode> = {
    onAir: <OnAir key="onAir" games={board?.onAir} online={board?.online ?? 0} limit={limit} />,
    top: <TopPlayers key="top" rows={board?.top} />,
    recent: <Recent key="recent" results={board?.recent} limit={limit} />,
    you: record && record.played > 0 ? <You key="you" played={record.played} won={record.won} best={record.best} /> : null,
  }

  return (
    <section
      aria-label="Live board"
      className={cn(
        layout === 'row' ? 'grid gap-4 md:grid-cols-2 lg:grid-cols-3' : 'flex flex-col gap-5',
        !bare && 'rounded-[28px] border border-white/10 bg-stage-850/60 p-5 shadow-[0_24px_60px_-30px_rgba(0,0,0,0.7)] backdrop-blur',
        className,
      )}
    >
      {failed && !board ? (
        <p className="py-6 text-center text-sm font-semibold text-ink-soft">The live board will be back in a moment.</p>
      ) : (
        sections.map((s) => blocks[s])
      )}
    </section>
  )
}

function Heading({ icon, children, aside }: { icon: ReactNode; children: ReactNode; aside?: ReactNode }) {
  return (
    <div className="mb-2 flex items-center gap-2">
      <span className="text-gold" aria-hidden="true">
        {icon}
      </span>
      <h3 className="flex-1 font-display text-sm font-bold uppercase tracking-[0.22em] text-ink-muted">{children}</h3>
      {aside}
    </div>
  )
}

function Quiet({ children }: { children: ReactNode }) {
  return <p className="rounded-2xl border border-dashed border-white/10 px-3 py-3 text-sm font-semibold text-ink-muted">{children}</p>
}

/* ------------------------------ on air now ------------------------------ */

function OnAir({ games, online, limit }: { games?: ApiOnAir[]; online: number; limit: number }) {
  const shown = games?.slice(0, limit) ?? []
  return (
    <div>
      <Heading
        icon={<BroadcastIcon size={16} weight="bold" />}
        aside={
          online > 0 ? (
            <span className="text-xs font-bold text-ink-muted">
              {online} {online === 1 ? 'player' : 'players'} online
            </span>
          ) : null
        }
      >
        On air now
      </Heading>
      {games === undefined ? (
        <Placeholder rows={2} />
      ) : shown.length === 0 ? (
        <Quiet>Nothing on air right now. Start a game and you will be the first thing people see here.</Quiet>
      ) : (
        <ul className="flex flex-col gap-2">
          {shown.map((g, i) => (
            <li key={i} className="rounded-2xl border border-white/10 bg-stage-900/60 px-3 py-2">
              <div className="flex items-center gap-2">
                <Side name={g.players[0].name} avatar={g.players[0].avatar} seat={0} />
                <span className="font-display text-xl font-extrabold tabular leading-none text-ink">
                  {g.players[0].score}
                  <span className="px-1 text-ink-muted">–</span>
                  {g.players[1].score}
                </span>
                <Side name={g.players[1].computer ? 'Computer' : g.players[1].name} avatar={g.players[1].avatar} seat={1} computer={g.players[1].computer} right />
              </div>
              <p className="mt-1 flex items-center gap-1.5 text-xs font-bold text-ink-muted">
                <span className="relative flex size-2" aria-hidden="true">
                  <span className="absolute inset-0 animate-pulse-ring rounded-full bg-wrong" />
                  <span className="relative size-2 rounded-full bg-wrong" />
                </span>
                <span className="truncate">
                  {g.category} · {g.sudden ? 'Sudden death' : `Round ${g.round} of ${g.rounds}`}
                  {g.mode === 'bot' ? ' · vs the computer' : ''}
                </span>
              </p>
            </li>
          ))}
        </ul>
      )}
      {games && games.length > shown.length && <p className="mt-1.5 text-xs font-bold text-ink-muted">and {games.length - shown.length} more on air</p>}
    </div>
  )
}

function Side({ name, avatar, seat, computer, right }: { name: string; avatar: number; seat: 0 | 1; computer?: boolean; right?: boolean }) {
  return (
    <span className={cn('flex min-w-0 flex-1 items-center gap-1.5', right && 'flex-row-reverse text-right')}>
      {computer ? (
        <span className="grid size-7 shrink-0 place-items-center rounded-full bg-stage-700 text-p2" aria-hidden="true">
          <RobotIcon size={16} weight="fill" />
        </span>
      ) : (
        <PlayerAvatar player={seat} variant={avatar} size={28} />
      )}
      <span className="truncate text-sm font-bold" style={{ color: seat === 0 ? 'var(--color-p1)' : 'var(--color-p2)' }}>
        {name}
      </span>
    </span>
  )
}

/* ------------------------------- top players ------------------------------- */

function TopPlayers({ rows }: { rows?: { name: string; avatar: number; won: number; played: number }[] }) {
  const { setOverlay } = useGame()
  return (
    <div>
      <Heading
        icon={<TrophyIcon size={16} weight="fill" />}
        aside={
          rows && rows.length > 0 ? (
            <button
              type="button"
              onClick={() => setOverlay('leaderboard')}
              className="-my-2 inline-flex min-h-11 items-center gap-0.5 px-1 text-xs font-bold uppercase tracking-wider text-ink-soft hover:text-ink"
            >
              See all <CaretRightIcon size={12} weight="bold" />
            </button>
          ) : null
        }
      >
        Top players
      </Heading>
      {rows === undefined ? (
        <Placeholder rows={3} />
      ) : rows.length === 0 ? (
        <Quiet>Nobody is on the board yet. Win a live game against a friend to be first.</Quiet>
      ) : (
        <ol className="flex flex-col gap-1">
          {rows.map((r, i) => (
            <li key={`${r.name}-${i}`} className="flex items-center gap-2.5 rounded-xl px-1 py-1">
              <span className={cn('w-5 text-center font-display text-lg font-black', i === 0 ? 'text-gold' : 'text-ink-muted')}>{i + 1}</span>
              <PlayerAvatar player={(i % 2) as 0 | 1} variant={r.avatar} size={28} />
              <span className="min-w-0 flex-1 truncate text-sm font-bold text-ink">{r.name}</span>
              <span className="text-xs font-bold text-ink-muted">
                <span className="font-display text-base font-extrabold tabular text-ink">{r.won}</span> {r.won === 1 ? 'win' : 'wins'}
              </span>
            </li>
          ))}
        </ol>
      )}
    </div>
  )
}

/* ------------------------------ recent results ------------------------------ */

function Recent({ results, limit }: { results?: ApiRecent[]; limit: number }) {
  const shown = results?.slice(0, limit) ?? []
  return (
    <div>
      <Heading icon={<ClockCounterClockwiseIcon size={16} weight="bold" />}>Recent results</Heading>
      {results === undefined ? (
        <Placeholder rows={2} />
      ) : shown.length === 0 ? (
        <Quiet>No games between two players have finished yet.</Quiet>
      ) : (
        <ul className="flex flex-col gap-1.5">
          {shown.map((r, i) => {
            const [a, b] = r.players
            const w = r.winner
            const first = w === 1 ? b : a
            const second = w === 1 ? a : b
            return (
              <li key={i} className="text-sm leading-snug">
                <span className="font-bold text-ink">{first.name}</span>{' '}
                <span className="text-ink-soft">{w === null ? 'drew with' : 'beat'}</span> <span className="font-bold text-ink">{second.name}</span>{' '}
                <span className="font-display font-extrabold tabular text-gold">
                  {first.score}–{second.score}
                </span>
                <span className="block text-xs font-semibold text-ink-muted">
                  {r.category} · {ago(r.endedAt)}
                </span>
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}

/* ------------------------------------ you ------------------------------------ */

function You({ played, won, best }: { played: number; won: number; best: number }) {
  const { profile } = useGame()
  const stats: [string, number][] = [
    ['Played', played],
    ['Won', won],
    ['Best', best],
  ]
  return (
    <div>
      <Heading icon={<UserIcon size={16} weight="bold" />}>{profile.name ? `${profile.name}'s record` : 'Your record'}</Heading>
      <dl className="grid grid-cols-3 gap-2">
        {stats.map(([label, value]) => (
          <div key={label} className="rounded-2xl border border-white/10 bg-stage-900/60 px-2 py-2 text-center">
            <dt className="text-[0.65rem] font-bold uppercase tracking-wider text-ink-muted">{label}</dt>
            <dd className="font-display text-2xl font-extrabold tabular leading-none text-ink">{value}</dd>
          </div>
        ))}
      </dl>
    </div>
  )
}

function Placeholder({ rows }: { rows: number }) {
  return (
    <div className="flex flex-col gap-2" aria-hidden="true">
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="h-11 animate-pulse rounded-2xl bg-stage-800/70" />
      ))}
    </div>
  )
}

/** "LIVE · 3 on air": the show's on-air sign, which opens the Live board. */
export function LiveChip() {
  const { setOverlay } = useGame()
  const { board } = useLiveBoard()
  const n = board?.onAir.length ?? 0
  return (
    <button
      type="button"
      onClick={() => setOverlay('live')}
      aria-label={n > 0 ? `Live board: ${n} ${n === 1 ? 'game' : 'games'} on air` : 'Live board'}
      className="inline-flex h-11 items-center gap-1.5 rounded-full border border-wrong/40 bg-wrong/15 px-3 font-display text-sm font-extrabold uppercase tracking-[0.18em] text-[#ff9aa4] transition-colors hover:bg-wrong/25"
    >
      <span className="relative flex size-2" aria-hidden="true">
        <span className="absolute inset-0 animate-pulse-ring rounded-full bg-wrong" />
        <span className="relative size-2 rounded-full bg-wrong" />
      </span>
      Live
      {n > 0 && <span className="tracking-[0.08em] text-ink">· {n} on air</span>}
    </button>
  )
}
