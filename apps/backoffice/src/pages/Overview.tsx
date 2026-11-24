import type { ReactNode } from 'react'
import { ArrowRightIcon, CheckCircleIcon, GlobeHemisphereWestIcon, PlusIcon, WarningCircleIcon } from '@phosphor-icons/react'
import { api } from '@/api/client'
import type { CategoryStock, Overview as OverviewData, QuestionLine } from '@/api/types'
import { useDocumentTitle, useResource } from '@/lib/hooks'
import { Link } from '@/lib/router'
import { exact, num, pct, plural, relative } from '@/lib/format'
import { regionName } from '@/lib/regions'
import { cn } from '@/lib/cn'
import { PageHeader } from '@/components/Shell'
import { ActivityChart, Meter, StatTile } from '@/components/charts'
import { LinkButton } from '@/components/ui/button'
import { CategoryDot, RegionTag, StatusBadge } from '@/components/ui/badge'
import { Badge } from '@/components/ui/badge'
import { Callout, EmptyState, ErrorState, Skeleton } from '@/components/ui/feedback'

// A game takes this many questions from one category. A category with fewer live questions
// than this cannot start a game at all, and one with, say, 20 makes four games before any
// question comes round again.
const ROUNDS_PER_GAME = 5

// A repeat rate worked out from a handful of rounds is a rumour, not a rate.
const SMALL_SAMPLE = 30

export function Overview() {
  useDocumentTitle('Overview')
  const res = useResource((signal) => api.overview(signal), [])
  const o = res.data

  return (
    <>
      <PageHeader
        title="Overview"
        subtitle="What is in the bank, how much of it has been used, and what needs you."
        actions={
          <LinkButton to="/questions/new" variant="primary" size="lg">
            <PlusIcon size={18} weight="bold" aria-hidden="true" />
            New question
          </LinkButton>
        }
      />
      {res.error && !o ? (
        <ErrorState error={res.error} onRetry={res.reload} />
      ) : !o ? (
        <OverviewSkeleton />
      ) : (
        // Reloading keeps what is on screen, dimmed, instead of flashing a skeleton.
        <div className={cn('flex flex-col gap-6 transition-opacity duration-150', res.loading && 'opacity-60')} aria-busy={res.loading}>
          <Figures o={o} />
          <section aria-label="Activity" className="rounded-2xl border border-line bg-surface p-5">
            <ActivityChart data={o.activity} title={`Rounds played each day, last ${o.activity.length} days`} />
          </section>
          <Stock o={o} />
          <Coverage o={o} />
          <div className="grid items-start gap-6 xl:grid-cols-2">
            <QuestionList
              title="Asked the most"
              empty="Nothing has been asked yet."
              note="The ones players have met most often are the first to wear out."
              lines={o.mostAsked}
              right={(l) => (
                <span className="tabular text-right">
                  <span className="block font-bold text-ink">{num(l.timesAsked)}</span>
                  <span className="block text-[12px] text-ink-muted">{l.lastAskedAt ? relative(l.lastAskedAt) : ''}</span>
                </span>
              )}
            />
            <QuestionList
              title="Added recently"
              empty="Nothing has been written in a while."
              note="The latest questions, by a person or the AI."
              lines={o.recent}
              right={(l) => (
                <span className="text-right">
                  <StatusBadge status={l.status} />
                  <span className="mt-1 block text-[12px] text-ink-muted" title={exact(l.createdAt)}>{relative(l.createdAt)}</span>
                </span>
              )}
            />
          </div>
        </div>
      )}
    </>
  )
}

// ------------------------------------------------------------------ figures

function Figures({ o }: { o: OverviewData }) {
  const t = o.totals
  const waiting = t.drafts + t.review
  // Questions put to players, not rounds: a live round puts its question to two people.
  const sample = o.repeats.asked
  const rate = sample > 0 ? o.repeats.repeats / sample : null
  const activeCategories = o.categories.filter((c) => c.active).length

  return (
    <section aria-label="The numbers" className="grid gap-4 md:grid-cols-2 lg:grid-cols-4">
      <StatTile
        hero
        className="md:col-span-2 lg:row-span-2"
        label="Fresh questions"
        value={num(t.fresh)}
        context={
          t.live === 0
            ? 'Nothing is live yet. Publish a question and players can be asked it.'
            : t.fresh === 0
              ? `Every one of your ${num(t.live)} live questions has been asked at least once.`
              : `Live and never asked yet, out of ${num(t.live)} live. These are the ones players have not met.`
        }
        footer={
          t.live > 0 && (
            <>
              <Meter value={t.fresh} of={t.live} label={`${t.fresh} of ${t.live} live questions have never been asked`} className="h-2.5" />
              <p className="mt-2 flex justify-between text-[13px] text-ink-muted">
                <span>
                  <span className="tabular font-bold text-ink-soft">{pct(t.fresh / t.live)}</span> never asked
                </span>
                <span>
                  <span className="tabular font-bold text-ink-soft">{num(t.live - t.fresh)}</span> asked at least once
                </span>
              </p>
            </>
          )
        }
      />
      <StatTile
        label="Live"
        value={num(t.live)}
        context={`Players can be asked any of these, across ${plural(activeCategories, 'category', 'categories')}.`}
        to="/questions?status=approved"
      />
      <StatTile
        label="Waiting for you"
        value={num(waiting)}
        context={
          waiting === 0
            ? 'Nothing is waiting.'
            : `${plural(t.review, 'draft')} from the AI to review, ${plural(t.drafts, 'draft')} of your own.`
        }
        to={t.review > 0 ? '/questions?status=review' : '/questions?status=draft'}
      />
      <StatTile
        label={`Added in ${o.windowDays} days`}
        value={num(t.added)}
        context={t.added === 0 ? `Nothing new in the last ${o.windowDays} days.` : `Written in the last ${o.windowDays} days, by a person or the AI.`}
        to="/questions?sort=created"
      />
      <StatTile
        label="Repeat rate"
        value={rate === null ? '—' : pct(rate)}
        context={
          rate === null
            ? `No rounds were played in the last ${o.windowDays} days.`
            : `Of the ${num(sample)} times a question was put to a player in ${o.windowDays} days, ${num(o.repeats.repeats)} were ones that player had played before.${sample < SMALL_SAMPLE ? ' Only a little play so far, so treat it as a hint.' : ''}`
        }
      />
    </section>
  )
}

// -------------------------------------------------------------------- stock

function Card({ title, note, children, className }: { title: string; note?: ReactNode; children: ReactNode; className?: string }) {
  return (
    <section aria-label={title} className={cn('overflow-hidden rounded-2xl border border-line bg-surface', className)}>
      <header className="px-5 pb-3 pt-5">
        <h2 className="text-sm font-extrabold text-ink">{title}</h2>
        {note && <p className="mt-1 max-w-3xl text-[13px] text-ink-muted text-pretty">{note}</p>}
      </header>
      {children}
    </section>
  )
}

const th = 'border-b border-line px-3 py-2.5 text-left text-xs font-bold uppercase tracking-wider text-ink-muted'

function Stock({ o }: { o: OverviewData }) {
  if (o.categories.length === 0) {
    return (
      <Card title="Stock by category">
        <EmptyState title="No categories yet" action={<LinkButton to="/categories" variant="primary">Add a category</LinkButton>}>
          Questions live in categories. Add one, then write its first questions.
        </EmptyState>
      </Card>
    )
  }
  const sum = (f: (c: CategoryStock) => number) => o.categories.reduce((n, c) => n + f(c), 0)
  return (
    <Card
      title="Stock by category"
      note={
        <>
          A game takes {ROUNDS_PER_GAME} questions from one category, so <em className="not-italic text-ink-soft">games before a repeat</em> is how many games a category can run before a question comes round again. It counts Global questions, which every player can be asked.
        </>
      }
    >
      <div className="overflow-x-auto">
        <table className="w-full min-w-[46rem] text-sm">
          <caption className="sr-only">Live questions, how many are fresh, what is waiting, and what was asked, for each category.</caption>
          <thead>
            <tr>
              <th scope="col" className={cn(th, 'pl-5')}>Category</th>
              <th scope="col" className={cn(th, 'text-right')}>Live</th>
              <th scope="col" className={th}>Never asked</th>
              <th scope="col" className={cn(th, 'text-right')}>Waiting</th>
              <th scope="col" className={cn(th, 'text-right')}>Asked, {o.windowDays} days</th>
              <th scope="col" className={cn(th, 'pr-5')}>Games before a repeat</th>
            </tr>
          </thead>
          <tbody>
            {o.categories.map((c) => {
              const global = c.regions.global ?? 0
              const games = Math.floor(global / ROUNDS_PER_GAME)
              const waiting = c.drafts + c.review
              return (
                <tr key={c.slug} className={cn('border-b border-line last:border-b-0', !c.active && 'opacity-60')}>
                  <th scope="row" className="py-3 pl-5 pr-3 text-left font-bold text-ink">
                    <Link to={`/questions?category=${encodeURIComponent(c.slug)}`} className="inline-flex items-center gap-2.5 hover:text-gold hover:underline">
                      <CategoryDot color={c.accent} />
                      {c.name}
                    </Link>
                    {!c.active && <span className="ml-2 align-middle"><Badge>Hidden</Badge></span>}
                  </th>
                  <td className="tabular px-3 py-3 text-right font-bold text-ink">{num(c.live)}</td>
                  <td className="px-3 py-3">
                    {c.live === 0 ? (
                      <span className="text-ink-muted">—</span>
                    ) : (
                      <div className="flex items-center gap-3">
                        <Meter value={c.fresh} of={c.live} label={`${c.fresh} of ${c.live} live questions in ${c.name} have never been asked`} className="w-24 shrink-0" />
                        <span className="tabular whitespace-nowrap text-[13px] text-ink-soft">
                          <span className="font-bold text-ink">{num(c.fresh)}</span> of {num(c.live)}
                        </span>
                      </div>
                    )}
                  </td>
                  <td className="tabular px-3 py-3 text-right text-ink-soft" title={`${plural(c.drafts, 'draft')}, ${c.review} awaiting review`}>
                    {waiting === 0 ? <span className="text-ink-muted">—</span> : num(waiting)}
                  </td>
                  <td className="tabular px-3 py-3 text-right text-ink-soft">{c.asked === 0 ? <span className="text-ink-muted">—</span> : num(c.asked)}</td>
                  <td className="py-3 pl-3 pr-5">
                    {global < ROUNDS_PER_GAME ? (
                      c.active ? (
                        <Badge tone="critical" icon={<WarningCircleIcon size={13} weight="fill" aria-hidden="true" />}>
                          Cannot start a game: needs {ROUNDS_PER_GAME} live
                        </Badge>
                      ) : (
                        <span className="text-ink-muted">—</span>
                      )
                    ) : (
                      <span className="tabular font-bold text-ink">{num(games)}</span>
                    )}
                  </td>
                </tr>
              )
            })}
          </tbody>
          <tfoot>
            <tr className="border-t border-line-strong bg-raised/50 text-[13px] font-bold text-ink-soft">
              <th scope="row" className="py-2.5 pl-5 pr-3 text-left">All categories</th>
              <td className="tabular px-3 py-2.5 text-right text-ink">{num(sum((c) => c.live))}</td>
              <td className="tabular px-3 py-2.5">{num(sum((c) => c.fresh))} never asked</td>
              <td className="tabular px-3 py-2.5 text-right">{num(sum((c) => c.drafts + c.review))}</td>
              <td className="tabular px-3 py-2.5 text-right">{num(sum((c) => c.asked))}</td>
              <td className="py-2.5 pl-3 pr-5" />
            </tr>
          </tfoot>
        </table>
      </div>
    </Card>
  )
}

// ----------------------------------------------------------------- coverage

/** Whether players are offered this region yet, in words as well as a mark: a status is
 *  never only a colour. A region can have enough live questions and still not be offered,
 *  when they are all in categories players cannot see. */
function OfferState({ region, min }: { region: { live: number; offered: boolean }; min: number }) {
  if (region.offered) {
    return (
      <span className="mt-0.5 flex items-center justify-end gap-1 text-[11px] font-bold normal-case tracking-normal text-good-text">
        <CheckCircleIcon size={12} weight="fill" aria-hidden="true" />
        Offered to players
      </span>
    )
  }
  const short = min - region.live
  return (
    <span className="mt-0.5 block text-[11px] font-semibold normal-case tracking-normal text-ink-muted">
      {short > 0 ? `Not offered yet · needs ${num(short)} more` : 'Not offered · all in hidden categories'}
    </span>
  )
}

function Coverage({ o }: { o: OverviewData }) {
  const regional = o.regions.filter((r) => r.region !== 'global')
  if (regional.length === 0) {
    return (
      <Card title="Coverage by region" note="Where each live question applies: Global, or one country.">
        <EmptyState
          icon={<GlobeHemisphereWestIcon size={28} weight="bold" aria-hidden="true" />}
          title="Everything is Global so far"
          className="py-10"
          action={<LinkButton to="/questions/new?region=KE">Write a Kenyan question</LinkButton>}
        >
          Choose a country when you write a question and it appears here, so you can see where the bank is thin.
        </EmptyState>
      </Card>
    )
  }
  const cols = o.regions
  return (
    <Card
      title="Coverage by region"
      note="Live questions for each category and region. A dash means none yet."
    >
      <Callout
        tone="info"
        className="mx-5 mb-4"
        icon={<GlobeHemisphereWestIcon size={20} weight="fill" className="text-host-text" aria-hidden="true" />}
        title="Players choose a region before they play"
      >
        A region is offered as a choice once it has {o.offeredMin} live questions in categories players can see. A player who chooses it gets at least half of their rounds from it and the rest from Global. A player who does not is never asked those questions, so a region that is not offered yet is saved, not asked.
      </Callout>
      <div className="overflow-x-auto">
        {/* Only as wide as its numbers need: stretched across the whole card, two or three
            columns of figures end up a long way from the category they belong to. */}
        <table className="w-full max-w-3xl text-sm" style={{ minWidth: `${14 + cols.length * 6}rem` }}>
          <caption className="sr-only">Live questions by category and region.</caption>
          <thead>
            <tr>
              <th scope="col" className={cn(th, 'pl-5')}>Category</th>
              {cols.map((r) => (
                <th key={r.region} scope="col" className={cn(th, 'text-right align-top')} title={regionName(r.region)}>
                  {r.region === 'global' ? 'Global' : regionName(r.region)}
                  {r.region !== 'global' && <OfferState region={r} min={o.offeredMin} />}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {o.categories
              .filter((c) => c.active || c.live > 0)
              .map((c) => (
                <tr key={c.slug} className="border-b border-line last:border-b-0">
                  <th scope="row" className="py-2.5 pl-5 pr-3 text-left font-semibold text-ink-soft">
                    <span className="inline-flex items-center gap-2.5">
                      <CategoryDot color={c.accent} />
                      {c.name}
                    </span>
                  </th>
                  {cols.map((r) => {
                    const n = c.regions[r.region] ?? 0
                    return (
                      <td key={r.region} className="tabular px-3 py-2.5 text-right">
                        {n === 0 ? (
                          <span className="text-ink-muted" aria-label="none">—</span>
                        ) : (
                          <Link to={`/questions?category=${encodeURIComponent(c.slug)}&region=${r.region}&status=approved`} className="font-bold text-ink hover:text-gold hover:underline">
                            {num(n)}
                          </Link>
                        )}
                      </td>
                    )
                  })}
                </tr>
              ))}
          </tbody>
          <tfoot>
            <tr className="border-t border-line-strong bg-raised/50 text-[13px] font-bold text-ink-soft">
              <th scope="row" className="py-2.5 pl-5 pr-3 text-left">All categories</th>
              {cols.map((r) => (
                <td key={r.region} className="tabular px-3 py-2.5 text-right text-ink">{num(r.live)}</td>
              ))}
            </tr>
          </tfoot>
        </table>
      </div>
    </Card>
  )
}

// -------------------------------------------------------------------- lists

function QuestionList({
  title,
  note,
  empty,
  lines,
  right,
}: {
  title: string
  note: string
  empty: string
  lines: QuestionLine[]
  right: (l: QuestionLine) => ReactNode
}) {
  return (
    <Card title={title} note={note}>
      {lines.length === 0 ? (
        <p className="px-5 pb-6 text-sm text-ink-muted">{empty}</p>
      ) : (
        <ol className="divide-y divide-line border-t border-line">
          {lines.map((l) => (
            <li key={l.id} className="flex items-start gap-4 px-5 py-3">
              <div className="min-w-0 flex-1">
                <Link to={`/questions/${l.id}`} className="block text-sm font-bold leading-snug text-ink text-pretty hover:text-gold hover:underline">
                  {l.prompt}
                </Link>
                <p className="mt-1 flex flex-wrap items-center gap-2 text-[12px] text-ink-muted">
                  {l.category}
                  {l.region !== 'global' && <RegionTag code={l.region} />}
                </p>
              </div>
              <div className="shrink-0">{right(l)}</div>
            </li>
          ))}
        </ol>
      )}
      <footer className="border-t border-line px-5 py-3">
        <Link to="/questions" className="inline-flex items-center gap-1.5 text-[13px] font-bold text-ink-soft hover:text-gold">
          See all questions
          <ArrowRightIcon size={14} weight="bold" aria-hidden="true" />
        </Link>
      </footer>
    </Card>
  )
}

function OverviewSkeleton() {
  return (
    <div aria-busy="true" className="flex flex-col gap-6">
      <span className="sr-only" role="status">Loading the overview</span>
      <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-4">
        <Skeleton className="h-44 md:col-span-2 lg:row-span-2" />
        {Array.from({ length: 4 }, (_, i) => (
          <Skeleton key={i} className="h-[5.5rem]" />
        ))}
      </div>
      <Skeleton className="h-64" />
      <Skeleton className="h-72" />
    </div>
  )
}
