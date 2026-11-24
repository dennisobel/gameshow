import { useEffect, useMemo, useRef, useState } from 'react'
import {
  ArrowDownIcon,
  ArrowUpIcon,
  CaretLeftIcon,
  CaretRightIcon,
  FunnelXIcon,
  ListMagnifyingGlassIcon,
  MagnifyingGlassIcon,
  PlusIcon,
  SlidersHorizontalIcon,
  TrayIcon,
  XIcon,
} from '@phosphor-icons/react'
import { api } from '@/api/client'
import {
  ApiError,
  type BulkChange,
  type BulkResult,
  type Difficulty as Level,
  type ListItem,
  type QuestionQuery,
  type SortKey,
  type Source,
  type Status,
  type Usage,
} from '@/api/types'
import { useCategories, useRegionsInUse } from '@/lib/data'
import { useDebounced, useDocumentTitle, useNarrow, useResource } from '@/lib/hooks'
import { Link, useSearchParams } from '@/lib/router'
import { exact, num, plural, relative } from '@/lib/format'
import { cn } from '@/lib/cn'
import { PageHeader, useBadges } from '@/components/Shell'
import { CategorySelect, RegionSelect } from '@/components/Pickers'
import { Button, LinkButton } from '@/components/ui/button'
import { Checkbox, Input, Segmented, Select, Field } from '@/components/ui/form'
import { CategoryDot, Difficulty, RegionTag, SourceTag, StatusBadge } from '@/components/ui/badge'
import { EmptyState, ErrorState } from '@/components/ui/feedback'
import { Modal } from '@/components/ui/modal'
import { useConfirm } from '@/components/ui/confirm'
import { useToast } from '@/components/ui/toast'

const PAGE_SIZE = 50

type Tab = 'all' | Status
const TABS: Tab[] = ['all', 'approved', 'draft', 'review', 'retired']
const SOURCES: Source[] = ['human', 'ai', 'seed']
const USAGES: Usage[] = ['fresh', 'recent', 'idle']
const SORTS: SortKey[] = ['edited', 'created', 'asked', 'last_asked', 'prompt']

// "All" leaves out what has been archived: a bank that has been kept tidy for a year would
// otherwise bury what is being worked on under what was put away.
const ACTIVE: Status[] = ['draft', 'review', 'approved']

const defaultOrder = (sort: SortKey): 'asc' | 'desc' => (sort === 'prompt' ? 'asc' : 'desc')

function pick<T extends string>(value: string | null, allowed: readonly T[]): T | undefined {
  return allowed.includes(value as T) ? (value as T) : undefined
}

export function Questions() {
  useDocumentTitle('Questions')
  const [params, setParams] = useSearchParams()
  const toast = useToast()
  const confirm = useConfirm()
  const { refresh: refreshBadges } = useBadges()
  const categories = useCategories()
  const regions = useRegionsInUse()
  const narrow = useNarrow(768)

  // What is being looked at lives in the address, so a view can be bookmarked, sent to a
  // colleague, and survives a reload or the back button.
  const tab = pick(params.get('status'), TABS) ?? 'all'
  const category = params.get('category') ?? ''
  const region = params.get('region') ?? ''
  const source = pick(params.get('source'), SOURCES)
  const usage = pick(params.get('usage'), USAGES)
  const sort = pick(params.get('sort'), SORTS) ?? 'edited'
  const order = pick(params.get('order'), ['asc', 'desc'] as const) ?? defaultOrder(sort)
  const page = Math.max(1, Number(params.get('page')) || 1)
  const urlQ = params.get('q') ?? ''

  // The search box is typed into freely and reaches the address once typing pauses. The
  // ref remembers what this screen last wrote, so an address change from outside (the back
  // button) updates the box, but the screen's own write never overwrites a newer keystroke.
  const [search, setSearch] = useState(urlQ)
  const debounced = useDebounced(search, 350)
  const written = useRef(urlQ)
  useEffect(() => {
    if (urlQ !== written.current) {
      written.current = urlQ
      setSearch(urlQ)
    }
  }, [urlQ])
  useEffect(() => {
    if (debounced !== written.current) {
      written.current = debounced
      setParams({ q: debounced || undefined, page: undefined })
    }
  }, [debounced, setParams])

  const query = useMemo<QuestionQuery>(
    () => ({
      status: tab === 'all' ? ACTIVE : [tab],
      category: category || undefined,
      region: region || undefined,
      source,
      usage,
      q: urlQ || undefined,
      sort,
      order,
      limit: PAGE_SIZE,
      offset: (page - 1) * PAGE_SIZE,
    }),
    [tab, category, region, source, usage, urlQ, sort, order, page],
  )
  const key = JSON.stringify(query)
  const list = useResource((signal) => api.questions(query, signal), [key])
  const data = list.data

  const [selected, setSelected] = useState<Set<string>>(new Set())
  useEffect(() => setSelected(new Set()), [key])
  const [busy, setBusy] = useState(false)
  const [changing, setChanging] = useState(false)
  const [skipped, setSkipped] = useState<BulkResult['skipped'] | null>(null)

  const filtered = Boolean(category || region || source || usage || urlQ)
  // Search is always in view; these are the ones that fold away on a phone. A link that arrives
  // with some already on shows them, so nobody wonders why the list is short.
  const activeFilters = [category, region, source, usage].filter(Boolean).length
  const [filtersOpen, setFiltersOpen] = useState(activeFilters > 0)
  const counts = data?.counts ?? {}
  const tabCounts: Record<Tab, number | undefined> = {
    all: data ? (counts.draft ?? 0) + (counts.review ?? 0) + (counts.approved ?? 0) : undefined,
    approved: data ? (counts.approved ?? 0) : undefined,
    draft: data ? (counts.draft ?? 0) : undefined,
    review: data ? (counts.review ?? 0) : undefined,
    retired: data ? (counts.retired ?? 0) : undefined,
  }

  const items = data?.items ?? []
  const selectedItems = items.filter((i) => selected.has(i.id))
  const allOnPage = items.length > 0 && items.every((i) => selected.has(i.id))
  const someOnPage = items.some((i) => selected.has(i.id))

  const toggle = (id: string) =>
    setSelected((s) => {
      const next = new Set(s)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })
  const togglePage = () => setSelected(allOnPage ? new Set() : new Set(items.map((i) => i.id)))

  const onSort = (k: SortKey) => {
    if (k === sort) setParams({ order: order === 'asc' ? 'desc' : 'asc', page: undefined })
    else setParams({ sort: k === 'edited' ? undefined : k, order: undefined, page: undefined })
  }

  const clearFilters = () => {
    setSearch('')
    written.current = ''
    setParams({ category: undefined, region: undefined, source: undefined, usage: undefined, q: undefined, page: undefined })
  }

  const run = async (change: BulkChange, done: (r: BulkResult) => string) => {
    setBusy(true)
    try {
      const res = await api.bulk([...selected], change)
      if (res.updated > 0) toast.success(done(res))
      if (res.skipped.length > 0) setSkipped(res.skipped)
      else if (res.updated === 0) toast.info('Nothing needed changing.')
      setSelected(new Set())
      list.reload()
      refreshBadges()
    } catch (err) {
      toast.error('That did not go through', err instanceof ApiError ? err.message : undefined)
    } finally {
      setBusy(false)
    }
  }

  const n = selected.size
  const publish = async () => {
    const ok = await confirm({
      title: `Publish ${plural(n, 'question')}?`,
      body: 'Players can be asked them as soon as you confirm. Any that are not ready (a live question needs at least four answers) are skipped and listed afterwards.',
      confirmLabel: 'Publish',
    })
    if (ok) await run({ status: 'approved' }, (r) => `${plural(r.updated, 'question')} published`)
  }
  const archive = async () => {
    const ok = await confirm({
      title: `Archive ${plural(n, 'question')}?`,
      body: 'They stop being asked straight away. Nothing is deleted: you can restore them from the Archived tab.',
      confirmLabel: 'Archive',
      tone: 'danger',
    })
    if (ok) await run({ status: 'retired' }, (r) => `${plural(r.updated, 'question')} archived`)
  }

  const gone = tab === 'retired'
  const canPublish = selectedItems.some((i) => i.status !== 'approved')
  const canUnpublish = selectedItems.some((i) => i.status === 'approved')

  return (
    <>
      <PageHeader
        title="Questions"
        subtitle="Everything players can be asked, and everything on its way there."
        actions={
          <LinkButton
            to={`/questions/new${category || region ? `?${new URLSearchParams({ ...(category && { category }), ...(region && { region }) })}` : ''}`}
            variant="primary"
            size="lg"
          >
            <PlusIcon size={18} weight="bold" aria-hidden="true" />
            New question
          </LinkButton>
        }
      />

      <section aria-label="Questions" className="overflow-hidden rounded-2xl border border-line bg-surface">
        <div className="flex flex-col gap-3 border-b border-line p-4">
          <Segmented
            label="Show"
            value={tab}
            onChange={(v) => setParams({ status: v === 'all' ? undefined : v, page: undefined })}
            options={[
              { value: 'all', label: 'Everything active', count: tabCounts.all },
              { value: 'approved', label: 'Live', count: tabCounts.approved },
              { value: 'draft', label: 'Drafts', count: tabCounts.draft },
              { value: 'review', label: 'Awaiting review', count: tabCounts.review },
              { value: 'retired', label: 'Archived', count: tabCounts.retired },
            ]}
          />

          <div className="flex flex-wrap items-center gap-2">
            <div className="relative min-w-0 flex-1 sm:w-64 sm:flex-none">
              <MagnifyingGlassIcon size={16} weight="bold" className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-ink-muted" aria-hidden="true" />
              <Input
                type="search"
                aria-label="Search questions and answers"
                placeholder="Search questions"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                className="pl-9"
              />
            </div>
            {/* On a phone the other filters fold away behind one button that says how many are
                on, so the first question is not a screen's scroll below them. Elsewhere this
                wrapper vanishes (display: contents) and they sit in the row as before. */}
            {narrow && (
              <Button
                aria-expanded={filtersOpen}
                aria-controls="question-filters"
                onClick={() => setFiltersOpen((o) => !o)}
              >
                <SlidersHorizontalIcon size={16} weight="bold" aria-hidden="true" />
                Filters
                {activeFilters > 0 && (
                  <span className="tabular rounded-full bg-gold px-1.5 text-xs font-extrabold leading-5 text-page">
                    {activeFilters}
                    <span className="sr-only"> on</span>
                  </span>
                )}
              </Button>
            )}
            <div id="question-filters" className={cn(narrow ? 'flex w-full flex-col gap-2' : 'contents', narrow && !filtersOpen && 'hidden')}>
              <CategorySelect
                aria-label="Category"
                value={category}
                categories={categories.data ?? []}
                anyLabel="All categories"
                onChange={(v) => setParams({ category: v || undefined, page: undefined })}
                className="w-full sm:w-44"
              />
              <RegionSelect
                aria-label="Region"
                value={region}
                inUse={regions.data ?? []}
                anyLabel="All regions"
                onChange={(v) => setParams({ region: v || undefined, page: undefined })}
                className="w-full sm:w-44"
              />
              <Select
                aria-label="Who wrote it"
                value={source ?? ''}
                onChange={(e) => setParams({ source: e.target.value || undefined, page: undefined })}
                className="w-full sm:w-44"
              >
                <option value="">Written by anyone</option>
                <option value="human">Written by people</option>
                <option value="ai">AI drafts</option>
                <option value="seed">Starter bank</option>
              </Select>
              <Select
                aria-label="How often it has been asked"
                value={usage ?? ''}
                onChange={(e) => setParams({ usage: e.target.value || undefined, page: undefined })}
                className="w-full sm:w-52"
              >
                <option value="">Any number of asks</option>
                <option value="fresh">Never asked</option>
                <option value="recent">Asked in the last 14 days</option>
                <option value="idle">Not asked in 30+ days</option>
              </Select>
              {filtered && (
                <Button variant="ghost" size="sm" onClick={clearFilters} className="self-start">
                  <FunnelXIcon size={16} weight="bold" aria-hidden="true" />
                  Clear filters
                </Button>
              )}
            </div>
          </div>
        </div>

        {n > 0 && (
          <div role="region" aria-label="Actions for the selected questions" className="sticky top-0 z-10 flex flex-wrap items-center gap-2 border-b border-gold/30 bg-high px-4 py-2.5">
            <p className="mr-2 text-sm font-bold text-ink">
              <span className="tabular">{num(n)}</span> selected
            </p>
            {canPublish && (
              <Button size="sm" variant="primary" busy={busy} onClick={publish}>
                Publish
              </Button>
            )}
            {canUnpublish && (
              <Button size="sm" busy={busy} onClick={() => run({ status: 'draft' }, (r) => `${plural(r.updated, 'question')} moved to drafts`)}>
                Move to drafts
              </Button>
            )}
            {gone ? (
              <Button size="sm" busy={busy} onClick={() => run({ status: 'draft' }, (r) => `${plural(r.updated, 'question')} restored as drafts`)}>
                Restore as drafts
              </Button>
            ) : (
              <Button size="sm" variant="danger" busy={busy} onClick={archive}>
                Archive
              </Button>
            )}
            <Button size="sm" busy={busy} onClick={() => setChanging(true)}>
              <SlidersHorizontalIcon size={16} weight="bold" aria-hidden="true" />
              Change region, category or level…
            </Button>
            <Button size="sm" variant="ghost" className="ml-auto" onClick={() => setSelected(new Set())}>
              <XIcon size={14} weight="bold" aria-hidden="true" />
              Clear selection
            </Button>
          </div>
        )}

        {list.error && !data ? (
          <ErrorState error={list.error} onRetry={list.reload} />
        ) : !data ? (
          <ListSkeleton />
        ) : items.length === 0 ? (
          filtered || tab !== 'all' ? (
            <EmptyState
              icon={<ListMagnifyingGlassIcon size={28} weight="bold" aria-hidden="true" />}
              title="No questions match"
              action={
                <Button onClick={() => { clearFilters(); setParams({ status: undefined }) }}>
                  <FunnelXIcon size={16} weight="bold" aria-hidden="true" />
                  Show everything
                </Button>
              }
            >
              Try a different search, or take a filter off.
            </EmptyState>
          ) : (
            <EmptyState
              icon={<TrayIcon size={28} weight="bold" aria-hidden="true" />}
              title="No questions yet"
              action={
                <LinkButton to="/questions/new" variant="primary">
                  <PlusIcon size={18} weight="bold" aria-hidden="true" />
                  Write the first one
                </LinkButton>
              }
            >
              Questions you write appear here, and go to players when you publish them.
            </EmptyState>
          )
        ) : (
          <div className={cn('transition-opacity duration-150', list.loading && 'opacity-55')} aria-busy={list.loading}>
            {narrow ? (
              <ul className="divide-y divide-line">
                {items.map((it) => (
                  <QuestionCard key={it.id} item={it} selected={selected.has(it.id)} onToggle={() => toggle(it.id)} />
                ))}
              </ul>
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full min-w-[56rem] text-left text-sm">
                  <caption className="sr-only">
                    Questions. Press a column heading to sort by it. Showing {items.length} of {data.total}.
                  </caption>
                  <thead>
                    <tr className="text-xs font-bold uppercase tracking-wider text-ink-muted">
                      <th scope="col" className="w-14 border-b border-line p-0">
                        <label className="grid size-12 cursor-pointer place-items-center pl-1">
                          <Checkbox
                            aria-label="Select every question on this page"
                            checked={allOnPage}
                            ref={(el) => {
                              if (el) el.indeterminate = !allOnPage && someOnPage
                            }}
                            onChange={togglePage}
                          />
                        </label>
                      </th>
                      <SortHead label="Question" sortKey="prompt" sort={sort} order={order} onSort={onSort} className="min-w-[18rem]" />
                      <th scope="col" className="border-b border-line px-3 py-3">Category</th>
                      <th scope="col" className="border-b border-line px-3 py-3">Region</th>
                      <th scope="col" className="border-b border-line px-3 py-3">Level</th>
                      <th scope="col" className="border-b border-line px-3 py-3">Status</th>
                      <SortHead label="Asked" sortKey="asked" sort={sort} order={order} onSort={onSort} align="right" />
                      <SortHead label="Last asked" sortKey="last_asked" sort={sort} order={order} onSort={onSort} />
                      <SortHead label="Edited" sortKey="edited" sort={sort} order={order} onSort={onSort} className="pr-4" />
                    </tr>
                  </thead>
                  <tbody>
                    {items.map((it) => (
                      <QuestionRow key={it.id} item={it} selected={selected.has(it.id)} onToggle={() => toggle(it.id)} />
                    ))}
                  </tbody>
                </table>
              </div>
            )}

            <Pager total={data.total} page={page} onPage={(p) => setParams({ page: p > 1 ? String(p) : undefined }, { replace: false })} />
          </div>
        )}
      </section>

      <ChangeDialog
        open={changing}
        onOpenChange={setChanging}
        count={n}
        onApply={async (change) => {
          setChanging(false)
          await run(change, (r) => `${plural(r.updated, 'question')} updated`)
        }}
      />

      <Modal
        open={skipped !== null}
        onOpenChange={(o) => !o && setSkipped(null)}
        title={`${plural(skipped?.length ?? 0, 'question')} could not be changed`}
        description="The rest went through. These are untouched, and why:"
        footer={<Button variant="primary" onClick={() => setSkipped(null)}>Done</Button>}
      >
        <ul className="flex flex-col gap-3">
          {skipped?.map((s) => {
            const q = items.find((i) => i.id === s.id)
            return (
              <li key={s.id} className="rounded-lg border border-line bg-raised px-3 py-2.5 text-sm">
                <p className="font-bold text-ink">{q ? <Link to={`/questions/${s.id}`} className="hover:underline">{q.prompt}</Link> : 'A question that has been removed'}</p>
                <p className="mt-0.5 text-ink-muted">{s.reason}</p>
              </li>
            )
          })}
        </ul>
      </Modal>
    </>
  )
}

// ------------------------------------------------------------------- table

function SortHead({
  label,
  sortKey,
  sort,
  order,
  onSort,
  align,
  className,
}: {
  label: string
  sortKey: SortKey
  sort: SortKey
  order: 'asc' | 'desc'
  onSort: (k: SortKey) => void
  align?: 'right'
  className?: string
}) {
  const on = sort === sortKey
  return (
    <th scope="col" aria-sort={on ? (order === 'asc' ? 'ascending' : 'descending') : 'none'} className={cn('border-b border-line px-3 py-1.5', align === 'right' && 'text-right', className)}>
      <button
        type="button"
        onClick={() => onSort(sortKey)}
        className={cn(
          'inline-flex h-8 items-center gap-1 whitespace-nowrap rounded-md px-1.5 -mx-1.5 text-xs font-bold uppercase tracking-wider transition-colors hover:bg-white/5 hover:text-ink pointer-coarse:h-11',
          on ? 'text-ink' : 'text-ink-muted',
        )}
      >
        {label}
        {on ? (
          order === 'asc' ? <ArrowUpIcon size={12} weight="bold" aria-hidden="true" /> : <ArrowDownIcon size={12} weight="bold" aria-hidden="true" />
        ) : (
          <span className="size-3" aria-hidden="true" />
        )}
      </button>
    </th>
  )
}

function Asked({ item }: { item: ListItem }) {
  return item.timesAsked === 0 ? (
    <span className="text-ink-muted">Never</span>
  ) : (
    <span className="tabular font-bold text-ink">{num(item.timesAsked)}</span>
  )
}

function QuestionRow({ item, selected, onToggle }: { item: ListItem; selected: boolean; onToggle: () => void }) {
  return (
    <tr className={cn('group border-b border-line transition-colors last:border-b-0', selected ? 'bg-host/10' : 'hover:bg-white/[0.03]')}>
      <td className="relative z-10 w-14 p-0 align-top">
        {/* Small to look at, large to hit: the label around the box is the target. */}
        <label className="grid size-12 cursor-pointer place-items-center pl-1">
          <Checkbox aria-label={`Select: ${item.prompt}`} checked={selected} onChange={onToggle} />
        </label>
      </td>
      <td className="relative px-3 py-3 align-top">
        {/* A stretched link: its ::after fills the cell, so the whole cell opens the question. */}
        <Link
          to={`/questions/${item.id}`}
          className="block font-bold leading-snug text-ink text-pretty after:absolute after:inset-0 after:content-[''] hover:text-gold hover:underline"
        >
          {item.prompt}
        </Link>
        <p className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-[13px] text-ink-muted">
          {item.answerCount === 0 ? (
            <span className="font-semibold text-warning">No answers yet</span>
          ) : (
            <span>
              {plural(item.answerCount, 'answer')}
              {item.topAnswer && (
                <>
                  {' · top: '}
                  <span className="text-ink-soft">{item.topAnswer}</span>
                </>
              )}
            </span>
          )}
          {item.source !== 'human' && <SourceTag source={item.source} short />}
        </p>
      </td>
      <td className="px-3 py-3 align-top text-ink-soft">
        <span className="inline-flex items-center gap-2 whitespace-nowrap">
          <CategoryDot color={item.category.accent} />
          {item.category.name}
        </span>
      </td>
      <td className="px-3 py-3 align-top">
        <RegionTag code={item.region} />
      </td>
      <td className="px-3 py-3 align-top whitespace-nowrap">
        <Difficulty level={item.difficulty as Level} />
      </td>
      <td className="px-3 py-3 align-top">
        <StatusBadge status={item.status} />
      </td>
      <td className="px-3 py-3 text-right align-top">
        <Asked item={item} />
      </td>
      <td className="px-3 py-3 align-top whitespace-nowrap text-ink-soft">
        {item.lastAskedAt ? <span title={exact(item.lastAskedAt)}>{relative(item.lastAskedAt)}</span> : <span className="text-ink-muted">—</span>}
      </td>
      <td className="py-3 pl-3 pr-4 align-top whitespace-nowrap">
        <span className="block text-ink-soft" title={exact(item.editedAt)}>
          {relative(item.editedAt)}
        </span>
        {item.editedBy && <span className="block text-[13px] text-ink-muted">{item.editedBy}</span>}
      </td>
    </tr>
  )
}

/** The same row as a card, for a screen too narrow for a table. */
function QuestionCard({ item, selected, onToggle }: { item: ListItem; selected: boolean; onToggle: () => void }) {
  return (
    <li className={cn('relative flex gap-0.5 px-4 py-3', selected && 'bg-host/10')}>
      {/* The checkbox is small to look at and large to hit: the label around it is the target.
          It sits above the link's stretched area (below), so it still gets its own taps. */}
      <label className="relative z-10 -ml-3 -mt-1 grid size-12 shrink-0 cursor-pointer place-items-center">
        <Checkbox aria-label={`Select: ${item.prompt}`} checked={selected} onChange={onToggle} />
      </label>
      <div className="min-w-0 flex-1 pt-0.5">
        {/* A stretched link: its ::after covers the whole card, so a thumb can land anywhere on it. */}
        <Link
          to={`/questions/${item.id}`}
          className="block font-bold leading-snug text-ink text-pretty after:absolute after:inset-0 after:content-[''] hover:text-gold"
        >
          {item.prompt}
        </Link>
        <div className="mt-2 flex flex-wrap items-center gap-2">
          <StatusBadge status={item.status} />
          <RegionTag code={item.region} />
          <span className="inline-flex items-center gap-1.5 text-[13px] text-ink-soft">
            <CategoryDot color={item.category.accent} />
            {item.category.name}
          </span>
        </div>
        <p className="mt-2 text-[13px] text-ink-muted">
          {item.timesAsked === 0 ? 'Never asked' : `Asked ${plural(item.timesAsked, 'time')}, last ${relative(item.lastAskedAt)}`} · edited {relative(item.editedAt)}
        </p>
      </div>
    </li>
  )
}

function ListSkeleton() {
  return (
    <div className="divide-y divide-line" aria-busy="true">
      <span className="sr-only" role="status">Loading questions</span>
      {Array.from({ length: 8 }, (_, i) => (
        <div key={i} className="flex items-center gap-4 px-4 py-4">
          <div className="size-[18px] rounded-[5px] bg-raised" />
          <div className="flex-1 space-y-2">
            <div className="h-4 rounded bg-raised" style={{ width: `${55 + ((i * 13) % 35)}%` }} />
            <div className="h-3 w-1/4 rounded bg-raised/70" />
          </div>
          <div className="hidden h-5 w-20 rounded-full bg-raised md:block" />
          <div className="hidden h-5 w-16 rounded-full bg-raised md:block" />
        </div>
      ))}
    </div>
  )
}

function Pager({ total, page, onPage }: { total: number; page: number; onPage: (p: number) => void }) {
  const pages = Math.max(1, Math.ceil(total / PAGE_SIZE))
  const from = total === 0 ? 0 : (page - 1) * PAGE_SIZE + 1
  const to = Math.min(total, page * PAGE_SIZE)
  return (
    <nav aria-label="Pages" className="flex flex-wrap items-center justify-between gap-3 border-t border-line px-4 py-3">
      <p className="text-[13px] text-ink-muted" aria-live="polite">
        Showing <span className="tabular font-bold text-ink-soft">{num(from)}–{num(to)}</span> of <span className="tabular font-bold text-ink-soft">{num(total)}</span>
      </p>
      {pages > 1 && (
        <div className="flex items-center gap-2">
          <Button size="sm" disabled={page <= 1} onClick={() => onPage(page - 1)}>
            <CaretLeftIcon size={14} weight="bold" aria-hidden="true" />
            Previous
          </Button>
          <span className="tabular px-1 text-[13px] text-ink-muted">
            Page {page} of {pages}
          </span>
          <Button size="sm" disabled={page >= pages} onClick={() => onPage(page + 1)}>
            Next
            <CaretRightIcon size={14} weight="bold" aria-hidden="true" />
          </Button>
        </div>
      )}
    </nav>
  )
}

// ------------------------------------------------------------ bulk: change

/** One dialog for the three things that can be changed on many questions at once. Anything
 *  left as "Keep" is not touched. */
function ChangeDialog({
  open,
  onOpenChange,
  count,
  onApply,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  count: number
  onApply: (change: BulkChange) => void | Promise<void>
}) {
  const categories = useCategories()
  const regions = useRegionsInUse()
  const [region, setRegion] = useState('')
  const [category, setCategory] = useState('')
  const [level, setLevel] = useState<Level | ''>('')

  useEffect(() => {
    if (open) {
      setRegion('')
      setCategory('')
      setLevel('')
    }
  }, [open])

  const nothing = !region && !category && !level
  return (
    <Modal
      open={open}
      onOpenChange={onOpenChange}
      title={`Change ${plural(count, 'question')}`}
      description="Only what you choose is changed. Leave a field on “Keep” to leave it alone."
      footer={
        <>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>Cancel</Button>
          <Button
            variant="primary"
            disabled={nothing}
            onClick={() => void onApply({ region: region || undefined, category: category || undefined, difficulty: level || undefined })}
          >
            Apply to {plural(count, 'question')}
          </Button>
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <Field label="Region" hint="Who the question is for. Global suits everyone.">
          {(p) => <RegionSelect {...p} value={region} inUse={regions.data ?? []} anyLabel="Keep" onChange={setRegion} />}
        </Field>
        <Field label="Category" hint="A question that already has a twin in the new category is skipped.">
          {(p) => <CategorySelect {...p} value={category} categories={categories.data ?? []} anyLabel="Keep" onChange={setCategory} />}
        </Field>
        <Field label="Level" hint="Easier questions come earlier in a game; the hardest is the final.">
          {(p) => (
            <Select {...p} value={level} onChange={(e) => setLevel(e.target.value as Level | '')}>
              <option value="">Keep</option>
              <option value="easy">Easy</option>
              <option value="medium">Medium</option>
              <option value="hard">Hard</option>
              <option value="insane">Insane</option>
            </Select>
          )}
        </Field>
      </div>
    </Modal>
  )
}
