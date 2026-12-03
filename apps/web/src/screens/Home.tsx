import { motion } from 'motion/react'
import { RankingIcon, RobotIcon, SignInIcon, UsersThreeIcon } from '@phosphor-icons/react'
import { useGame } from '@/game/GameContext'
import { HostBlock } from '@/components/Host'
import { Column, ScreenShell, TopBar } from '@/components/Stage'
import { Button } from '@/components/ui/button'
import { unlockAudio } from '@/lib/sound'
import { useMedia, useSized, useTier } from '@/lib/hooks'
import { CategoryStrip } from '@/components/CategoryStrip'
import { LiveBoard, LiveChip } from '@/components/LiveBoard'
import { regionName } from '@/game/region'

export function Wordmark({ size = 'lg' }: { size?: 'lg' | 'sm' }) {
  const big = size === 'lg'
  return (
    <h1 className="flex flex-col items-center font-display font-black uppercase italic leading-[0.82]">
      <span className={big ? 'text-2xl tracking-[0.42em] text-ink-soft md:text-3xl' : 'text-base tracking-[0.4em] text-ink-soft'}>On the</span>
      <span className={big ? 'gold-text text-[5.4rem] drop-shadow-[0_6px_0_rgba(0,0,0,0.35)] md:text-[7rem] 2xl:text-[8rem]' : 'gold-text text-5xl'}>Board</span>
      <span className="mt-1.5 flex gap-1 md:mt-2.5 md:gap-1.5" aria-hidden="true">
        {[1, 1, 0, 0, 0].map((lit, i) => (
          <span key={i} className={lit ? 'h-1.5 w-7 rounded-full bg-gold md:w-9' : 'h-1.5 w-7 rounded-full bg-stage-600 md:w-9'} />
        ))}
      </span>
    </h1>
  )
}

function Tile({ icon, title, sub, onClick }: { icon: React.ReactNode; title: string; sub: string; onClick: () => void }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="flex min-h-16 items-center gap-2.5 rounded-2xl border border-white/10 bg-stage-800/70 px-3 text-left transition-[transform,background-color] duration-150 hover:bg-stage-700/80 active:scale-[0.98]"
    >
      <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-stage-950 text-gold">{icon}</span>
      <span className="min-w-0">
        <span className="block font-display text-lg font-bold uppercase leading-tight tracking-wide text-ink">{title}</span>
        <span className="block truncate text-xs font-semibold text-ink-muted">{sub}</span>
      </span>
    </button>
  )
}

/**
 * The front door. On a phone: the host and the title, then everything you can do below.
 * On a tablet the same, with more room. On a laptop the two sit side by side: the show on
 * the left, and on the right a panel with the categories and the ways to play.
 *
 * The Live board (what is on air, the top players, recent results, your record) is a
 * sheet behind the LIVE sign on a phone; below the panel on a tablet; a strip across the
 * bottom on a small laptop; and a column of its own on a wide one.
 */
export function Home() {
  const { act, setOverlay, sharedGame, clearShared, ready } = useGame()
  const tier = useTier()
  const host = useSized(148, 176, 196)
  const wide = useMedia('(min-width: 1280px)')
  const go = (screen: 'setup' | 'create' | 'join') => {
    unlockAudio()
    act({ type: 'NAV', screen })
  }

  return (
    <ScreenShell>
      <TopBar left={<LiveChip />} />
      <Column
        size="wide"
        className="flex flex-1 flex-col lg:grid lg:grid-cols-[minmax(0,1fr)_minmax(0,27rem)] lg:items-center lg:gap-x-14 lg:gap-y-8 lg:py-4 xl:max-w-7xl xl:grid-cols-[minmax(0,1fr)_minmax(0,25rem)_minmax(0,22rem)] xl:gap-x-10"
      >
        <div className="flex flex-1 flex-col items-center justify-center gap-4 py-2 text-center md:gap-6 lg:py-0">
          <HostBlock layout="stage" avatar={host} size={tier === 'phone' ? 'sm' : 'md'} />
          <motion.div initial={{ scale: 0.85, opacity: 0 }} animate={{ scale: 1, opacity: 1 }} transition={{ type: 'spring', damping: 14, delay: 0.1 }}>
            <Wordmark />
          </motion.div>
          <p className="max-w-[18rem] text-base font-semibold text-ink-soft md:max-w-md md:text-lg">
            The AI-hosted answer showdown. <span className="text-ink">Challenge another player.</span>
          </p>
        </div>

        <div className="flex flex-col gap-3 pb-1 md:mx-auto md:w-full md:max-w-xl lg:max-w-none lg:rounded-[32px] lg:border lg:border-white/10 lg:bg-stage-850/70 lg:p-6 lg:shadow-[0_30px_80px_-30px_rgba(91,63,217,0.55)] lg:backdrop-blur">
          {sharedGame ? (
            <div className="flex items-center justify-between gap-2 rounded-2xl border border-gold/40 bg-stage-800/70 px-3 py-2.5 text-sm font-semibold text-ink-soft">
              <span>
                A friend shared a <span className="text-ink">{sharedGame.title}</span> board
                {sharedGame.region && (
                  <>
                    {' '}
                    with questions from <span className="text-ink">{regionName(sharedGame.region)}</span>
                  </>
                )}
                . You will play the same questions.
              </span>
              <button type="button" onClick={clearShared} className="shrink-0 rounded-full bg-stage-700 px-3 py-1 font-display text-sm font-bold uppercase tracking-wider text-ink">
                Not now
              </button>
            </div>
          ) : (
            <CategoryStrip />
          )}
          <Button size="xl" block className="animate-glow" disabled={!ready} onClick={() => go('create')}>
            <UsersThreeIcon size={26} weight="fill" /> Play a friend
          </Button>
          <div className="grid grid-cols-2 gap-3 large:grid-cols-1">
            <Button variant="outline" size="md" disabled={!ready} onClick={() => go('join')}>
              <SignInIcon size={20} weight="bold" /> Join game
            </Button>
            <Button variant="outline" size="md" disabled={!ready} onClick={() => go('setup')}>
              <RobotIcon size={22} weight="fill" /> Play computer
            </Button>
          </div>
          <Tile icon={<RankingIcon size={22} weight="fill" />} title="Leaderboard" sub="Wins in live games" onClick={() => setOverlay('leaderboard')} />
        </div>

        {tier !== 'phone' && (
          <LiveBoard
            layout={wide ? 'stack' : 'row'}
            className="mt-6 md:mx-auto md:w-full md:max-w-xl lg:col-span-2 lg:mt-0 lg:max-w-none xl:col-span-1 xl:self-center"
          />
        )}
      </Column>
    </ScreenShell>
  )
}
