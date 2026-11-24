import { useEffect, useMemo, useRef, useState, type ClipboardEvent, type KeyboardEvent, type ReactNode } from 'react'
import {
  ArchiveIcon,
  ArrowCounterClockwiseIcon,
  ArrowLeftIcon,
  CheckCircleIcon,
  CopySimpleIcon,
  PlusIcon,
  RadioIcon,
  RobotIcon,
  SortDescendingIcon,
  TrashIcon,
  WarningIcon,
} from '@phosphor-icons/react'
import { api } from '@/api/client'
import {
  ApiError,
  type AnswerInput,
  type Difficulty as Level,
  type EditorQuestion,
  type QuestionBody,
  type SimilarQuestion,
  type Status,
} from '@/api/types'
import { useCategories, useRegionsInUse } from '@/lib/data'
import { useDebounced, useDocumentTitle, useResource, useSaveShortcut } from '@/lib/hooks'
import { Link, href, useBlocker, useNavigate, useSearchParams } from '@/lib/router'
import { exact, num, pct, plural, relative } from '@/lib/format'
import { regionName } from '@/lib/regions'
import { LIMITS, checkDraft, isBlank, parsePasted, pointsOf, sortedRows, tidy, type RowDraft } from '@/lib/rules'
import { cn } from '@/lib/cn'
import { BoardPreview } from '@/components/BoardPreview'
import { CategorySelect, RegionSelect } from '@/components/Pickers'
import { useBadges, PageHeader } from '@/components/Shell'
import { Button, IconButton, LinkButton } from '@/components/ui/button'
import { Field, Input, Segmented, Textarea } from '@/components/ui/form'
import { RegionTag, SourceTag, StatusBadge } from '@/components/ui/badge'
import { Callout, EmptyState, ErrorState, Skeleton } from '@/components/ui/feedback'
import { useConfirm } from '@/components/ui/confirm'
import { useToast } from '@/components/ui/toast'

// ---------------------------------------------------------------- the draft

interface Draft {
  prompt: string
  category: string
  region: string
  difficulty: Level
  note: string
  rows: RowDraft[]
}

let seq = 0
const newKey = () => `row-${++seq}`
const blankRow = (): RowDraft => ({ key: newKey(), text: '', points: '' })

/** Rows to show, never fewer than five, so adding the next answer is just typing. */
const padded = (rows: RowDraft[]): RowDraft[] => [...rows, ...Array.from({ length: Math.max(0, 5 - rows.length) }, blankRow)]

function fromQuestion(q: EditorQuestion): Draft {
  return {
    prompt: q.prompt,
    category: q.category.slug,
    region: q.region,
    difficulty: q.difficulty,
    note: q.note,
    rows: padded(q.answers.map((a) => ({ key: newKey(), text: a.text, points: String(a.points) }))),
  }
}

/** What is saved, ignoring what does not matter: blank rows, and spacing the server tidies. */
function snapshot(d: Draft): string {
  return JSON.stringify({
    p: tidy(d.prompt),
    c: d.category,
    r: d.region,
    d: d.difficulty,
    n: d.note.trim(),
    a: d.rows.filter((r) => !isBlank(r)).map((r) => [tidy(r.text), r.points.trim()]),
  })
}

/** The rows as they are sent, and which typed row each one was: the server counts problems by
 *  position in what it was sent, and the form needs them by row. */
function submission(d: Draft): { answers: AnswerInput[]; typedIndex: number[] } {
  const answers: AnswerInput[] = []
  const typedIndex: number[] = []
  d.rows.forEach((r, i) => {
    if (isBlank(r)) return
    answers.push({ text: tidy(r.text), points: pointsOf(r) })
    typedIndex.push(i)
  })
  return { answers, typedIndex }
}

interface ServerErrors {
  fields: Partial<Record<'prompt' | 'category' | 'region' | 'difficulty' | 'note', string>>
  rows: Record<number, { text?: string; points?: string }>
  board?: string
  existingId?: string
}

// ----------------------------------------------------------------- the page

export function QuestionEditor({ id }: { id?: string }) {
  useDocumentTitle(id ? 'Edit question' : 'New question')
  const res = useResource((signal) => (id ? api.question(id, signal) : Promise.resolve(null)), [id])

  if (id && res.error && !res.data) {
    const missing = res.error instanceof ApiError && res.error.status === 404
    return missing ? (
      <EmptyState
        title="That question does not exist"
        action={<LinkButton to="/questions" variant="primary">Back to the questions</LinkButton>}
      >
        It may have been deleted, or the link may be mistyped.
      </EmptyState>
    ) : (
      <ErrorState error={res.error} onRetry={res.reload} />
    )
  }
  if (id && !res.data) return <EditorSkeleton />

  // The revision is part of the key: loading the latest version after somebody else saved
  // starts the form again from it, with nothing carried over from the old one.
  return <EditorForm key={id ? `${id}@${res.data!.revision}` : 'new'} question={res.data ?? null} onReload={res.reload} />
}

function EditorSkeleton() {
  return (
    <div aria-busy="true">
      <span className="sr-only" role="status">Loading the question</span>
      <Skeleton className="mb-6 h-9 w-72" />
      <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_24rem]">
        <div className="space-y-6">
          <Skeleton className="h-56" />
          <Skeleton className="h-96" />
        </div>
        <Skeleton className="h-[34rem]" />
      </div>
    </div>
  )
}

function EditorForm({ question, onReload }: { question: EditorQuestion | null; onReload: () => void }) {
  const navigate = useNavigate()
  const toast = useToast()
  const confirm = useConfirm()
  const { refresh: refreshBadges } = useBadges()
  const [params] = useSearchParams()
  const categories = useCategories()
  const regions = useRegionsInUse()

  const [saved, setSaved] = useState<EditorQuestion | null>(question)
  const [draft, setDraft] = useState<Draft>(() =>
    question
      ? fromQuestion(question)
      : {
          prompt: '',
          category: params.get('category') ?? '',
          region: params.get('region') ?? 'global',
          difficulty: 'medium',
          note: '',
          rows: padded([]),
        },
  )
  const [base, setBase] = useState(() => snapshot(draft))
  const dirty = snapshot(draft) !== base
  const check = useMemo(() => checkDraft(draft), [draft])

  const [saving, setSaving] = useState<Status | null>(null)
  const [attempted, setAttempted] = useState(false)
  const [touched, setTouched] = useState<Set<string>>(new Set())
  const [server, setServer] = useState<ServerErrors | null>(null)
  const [stale, setStale] = useState(false)
  const touch = (name: string) => setTouched((t) => (t.has(name) ? t : new Set(t).add(name)))
  const shows = (name: string) => attempted || touched.has(name)

  // A form with one category to pick from picks it.
  useEffect(() => {
    const only = categories.data?.length === 1 ? categories.data[0].slug : ''
    if (only && !draft.category) setDraft((d) => (d.category ? d : { ...d, category: only }))
  }, [categories.data, draft.category])

  const update = (patch: Partial<Draft>) => {
    setDraft((d) => ({ ...d, ...patch }))
    setServer(null)
  }

  // ------------------------------------------------------------- leaving
  const skipGuard = useRef(false)
  useBlocker(dirty, async () => {
    if (skipGuard.current) return true
    return confirm({
      title: 'Leave without saving?',
      body: 'You have changes that have not been saved. If you leave now they are lost.',
      confirmLabel: 'Leave and lose them',
      cancelLabel: 'Keep editing',
      tone: 'danger',
    })
  })

  // -------------------------------------------------------- similar wording
  const [similar, setSimilar] = useState<SimilarQuestion[] | null>(null)
  const promptSettled = useDebounced(tidy(draft.prompt), 600)
  useEffect(() => {
    if (promptSettled.split(' ').length < 3) {
      setSimilar(null)
      return
    }
    const ac = new AbortController()
    api
      .similar(promptSettled, saved?.id, ac.signal)
      .then((s) => !ac.signal.aborted && setSimilar(s))
      .catch(() => {
        /* a hint while typing: if it fails there is nothing to say */
      })
    return () => ac.abort()
  }, [promptSettled, saved?.id])

  // -------------------------------------------------------------- saving
  const status: Status = saved?.status ?? 'draft'

  const focusFirstProblem = () =>
    requestAnimationFrame(() => {
      const el = document.querySelector<HTMLElement>('[aria-invalid="true"]')
      el?.scrollIntoView({ block: 'center', behavior: 'smooth' })
      el?.focus({ preventScroll: true })
    })

  const save = async (target?: Status) => {
    const next = target ?? status
    setAttempted(true)
    if (!check.ok || (next === 'approved' && !check.publishable)) {
      focusFirstProblem()
      return
    }
    const { answers, typedIndex } = submission(draft)
    const body: QuestionBody = {
      category: draft.category,
      prompt: tidy(draft.prompt),
      region: draft.region,
      difficulty: draft.difficulty,
      status: next,
      note: draft.note.trim(),
      answers,
      revision: saved?.revision,
    }
    setSaving(next)
    try {
      const q = saved ? await api.saveQuestion(saved.id, body) : await api.createQuestion(body)
      const d = fromQuestion(q)
      setSaved(q)
      setDraft(d)
      setBase(snapshot(d))
      setServer(null)
      setStale(false)
      refreshBadges()
      toast.success(
        !saved ? (next === 'approved' ? 'Question published' : 'Draft saved') :
          next === status ? 'Changes saved' :
            next === 'approved' ? 'Question published' :
              next === 'retired' ? 'Question archived' : 'Moved to drafts',
      )
      if (!saved) {
        skipGuard.current = true
        await navigate(`/questions/${q.id}`, { replace: true })
      }
    } catch (err) {
      if (!(err instanceof ApiError)) {
        toast.error('That did not save', 'Something unexpected went wrong.')
      } else if (err.status === 409 && err.code === 'stale') {
        setStale(true)
      } else if (err.status === 409 && err.code === 'duplicate') {
        setServer({ fields: { prompt: err.message }, rows: {}, existingId: err.existingId })
        focusFirstProblem()
      } else if (err.status === 422) {
        const out: ServerErrors = { fields: {}, rows: {} }
        for (const p of err.problems.length ? err.problems : [{ field: err.field ?? '', message: err.message }]) {
          const row = p.field.match(/^answers\[(\d+)\]\.(text|points)$/)
          if (row) {
            const typed = typedIndex[Number(row[1])]
            if (typed !== undefined) out.rows[typed] = { ...out.rows[typed], [row[2]]: p.message }
          } else if (p.field === 'answers') out.board = p.message
          else if (['prompt', 'category', 'region', 'difficulty', 'note'].includes(p.field)) {
            out.fields[p.field as keyof ServerErrors['fields']] = p.message
          } else toast.error('That did not save', p.message)
        }
        setServer(out)
        focusFirstProblem()
      } else {
        toast.error('That did not save', err.message)
      }
    } finally {
      setSaving(null)
    }
  }

  useSaveShortcut(() => void save(), saving === null)

  const archive = async () => {
    const ok = await confirm({
      title: 'Archive this question?',
      body: 'It stops being asked straight away. Nothing is deleted: you can restore it later from the Archived tab.',
      confirmLabel: 'Archive',
      tone: 'danger',
    })
    if (ok) await save('retired')
  }

  const loadLatest = async () => {
    const ok = await confirm({
      title: 'Load their version?',
      body: 'This replaces what is on screen with the version that was just saved. Your own unsaved changes will be lost.',
      confirmLabel: 'Load their version',
      tone: 'danger',
    })
    if (ok) {
      skipGuard.current = true
      onReload()
    }
  }

  // ----------------------------------------------------- what to show where
  const category = categories.data?.find((c) => c.slug === draft.category)
  const err = {
    prompt: server?.fields.prompt ?? (shows('prompt') ? check.prompt : undefined),
    category: server?.fields.category ?? (shows('category') ? check.category : undefined),
    region: server?.fields.region,
    note: server?.fields.note,
  }
  const rowErrors = (i: number, key: string) => ({
    text: server?.rows[i]?.text ?? (shows(`${key}:text`) ? check.rows[i]?.text : undefined),
    points: server?.rows[i]?.points ?? (shows(`${key}:points`) ? check.rows[i]?.points : undefined),
  })
  const boardError = server?.board ?? check.board
  const tieNames = check.ties.map(([a, b]) => {
    const s = sortedRows(draft.rows)
    return [tidy(s[a].text), tidy(s[b].text), pointsOf(s[a])] as const
  })

  const live = status === 'approved'
  const isNew = !saved

  return (
    <>
      <div className="mb-4">
        <Link to="/questions" className="-ml-1 inline-flex min-h-9 items-center gap-1.5 px-1 text-[13px] font-bold text-ink-muted transition-colors hover:text-ink pointer-coarse:min-h-11">
          <ArrowLeftIcon size={14} weight="bold" aria-hidden="true" />
          All questions
        </Link>
      </div>
      <PageHeader
        title={isNew ? 'New question' : 'Edit question'}
        subtitle={
          isNew
            ? 'Write it the way the host will say it, then fill in the board: the answers people gave, and how many out of a hundred gave each.'
            : undefined
        }
        actions={saved && <StatusBadge status={saved.status} />}
      />

      {stale && (
        <Callout
          tone="warning"
          icon={<WarningIcon size={20} weight="fill" className="text-warning" aria-hidden="true" />}
          title="Somebody else saved this question while you were editing it"
          className="mb-5"
          action={<Button size="sm" onClick={() => void loadLatest()}>Load their version</Button>}
        >
          Your changes were not saved, so nothing of theirs was overwritten. Load their version to see what changed and make yours again, or copy your wording first.
        </Callout>
      )}
      {live && !stale && (
        <Callout tone="info" icon={<RadioIcon size={20} weight="fill" className="text-host-text" aria-hidden="true" />} className="mb-5">
          This question is <strong className="text-ink">live</strong>. Changes you save reach players straight away.
        </Callout>
      )}
      {saved?.source === 'ai' && saved.status === 'review' && (
        <Callout tone="info" icon={<RobotIcon size={20} weight="fill" className="text-host-text" aria-hidden="true" />} className="mb-5">
          The AI wrote this and it is waiting for you. Read it, change anything that is off, then approve it or archive it. Its numbers were simulated, not surveyed.
        </Callout>
      )}

      <div className="grid items-start gap-6 xl:grid-cols-[minmax(0,1fr)_24rem]">
        <div className="flex min-w-0 flex-col gap-6">
          {/* ------------------------------------------------------ question */}
          <section aria-labelledby="h-question" className="rounded-2xl border border-line bg-surface p-5">
            <h2 id="h-question" className="mb-4 text-base font-extrabold text-ink">The question</h2>
            <div className="flex flex-col gap-4">
              <Field
                label="What the host asks"
                required
                error={err.prompt}
                hint={
                  <>
                    One plain sentence, asking about people in general: <em className="not-italic text-ink-soft">“Name something people forget when they leave the house.”</em>
                  </>
                }
                right={<Counter n={[...tidy(draft.prompt)].length} soft={LIMITS.softPrompt} max={LIMITS.maxPrompt} />}
              >
                {(p) => (
                  <Textarea
                    {...p}
                    rows={2}
                    value={draft.prompt}
                    placeholder="Name something people…"
                    onChange={(e) => update({ prompt: e.target.value })}
                    onBlur={() => touch('prompt')}
                    onKeyDown={(e) => {
                      // A question is one line; Enter moves on to the answers instead.
                      if (e.key === 'Enter' && !e.shiftKey) {
                        e.preventDefault()
                        document.querySelector<HTMLInputElement>('[data-row-input="0:text"]')?.focus()
                      }
                    }}
                    autoFocus={isNew}
                    maxLength={LIMITS.maxPrompt * 3}
                  />
                )}
              </Field>
              {err.prompt && server?.existingId && (
                <p className="-mt-2 text-[13px]">
                  <a href={href(`/questions/${server.existingId}`)} target="_blank" rel="noreferrer" className="font-bold text-gold underline underline-offset-2">
                    Open that question in a new tab
                  </a>
                </p>
              )}

              <div className="grid gap-4 sm:grid-cols-2">
                <Field label="Category" required error={err.category}>
                  {(p) => (
                    <CategorySelect
                      {...p}
                      value={draft.category}
                      categories={categories.data ?? []}
                      placeholder={categories.data ? 'Choose a category' : 'Loading…'}
                      onChange={(v) => update({ category: v })}
                      onBlur={() => touch('category')}
                    />
                  )}
                </Field>
                <Field
                  label="Region"
                  error={err.region}
                  hint={
                    draft.region === 'global'
                      ? 'Asked of everyone, wherever they are.'
                      : `Asked of players who choose ${regionName(draft.region)} for their questions, and of nobody else.`
                  }
                >
                  {(p) => <RegionSelect {...p} value={draft.region} inUse={regions.data ?? []} onChange={(v) => update({ region: v })} />}
                </Field>
              </div>

              <div>
                <p id="level-label" className="mb-1.5 text-[13px] font-bold text-ink-soft">Level</p>
                <Segmented
                  label="Level"
                  value={draft.difficulty}
                  onChange={(v) => update({ difficulty: v })}
                  options={[
                    { value: 'easy', label: 'Easy' },
                    { value: 'medium', label: 'Medium' },
                    { value: 'hard', label: 'Hard' },
                    { value: 'insane', label: 'Insane' },
                  ]}
                />
                <p className="mt-1.5 text-[13px] text-ink-muted">A game plays its easier questions first and finishes on its hardest.</p>
              </div>
            </div>
          </section>

          {/* ---------------------------------------------------- the board */}
          <AnswersCard
            rows={draft.rows}
            onChange={(rows) => update({ rows })}
            errors={rowErrors}
            onTouch={touch}
            check={check}
            boardError={boardError}
            ties={tieNames}
          />

          {/* ---------------------------------------------------------- notes */}
          <section aria-labelledby="h-notes" className="rounded-2xl border border-line bg-surface p-5">
            <h2 id="h-notes" className="mb-4 text-base font-extrabold text-ink">Notes for your team</h2>
            <Field
              label="Where the numbers came from, or anything worth remembering"
              error={err.note}
              hint="Players never see this. For example: “From a WhatsApp poll of 120 people, November.”"
              right={<Counter n={[...draft.note].length} max={LIMITS.maxNote} />}
            >
              {(p) => <Textarea {...p} rows={3} value={draft.note} onChange={(e) => update({ note: e.target.value })} />}
            </Field>
          </section>

          {check.warnings.length > 0 && (
            <Callout tone="warning" icon={<WarningIcon size={20} weight="fill" className="text-warning" aria-hidden="true" />} title="Worth a look before it goes out">
              <ul className="list-disc pl-5">
                {check.warnings.map((w) => (
                  <li key={w}>{w}</li>
                ))}
              </ul>
            </Callout>
          )}
        </div>

        {/* ------------------------------------------------------ right side */}
        <aside aria-label="Preview and details" className="flex min-w-0 flex-col gap-6 xl:sticky xl:top-6">
          <section aria-labelledby="h-preview">
            <h2 id="h-preview" className="mb-3 text-base font-extrabold text-ink">How players see it</h2>
            <BoardPreview
              prompt={draft.prompt}
              rows={draft.rows}
              category={category?.name}
              accent={category?.accent}
              region={draft.region}
              level={draft.difficulty}
            />
          </section>
          <SimilarPanel similar={similar} />
          {saved && <StatsPanel q={saved} />}
          {saved?.evidence && <EvidencePanel q={saved} />}
        </aside>
      </div>

      <ActionBar
        status={status}
        isNew={isNew}
        dirty={dirty}
        saving={saving}
        readiness={status !== 'approved' ? check.publish : undefined}
        onSave={(t) => void save(t)}
        onArchive={() => void archive()}
      />
    </>
  )
}

// ----------------------------------------------------------------- the bar

function ActionBar({
  status,
  isNew,
  dirty,
  saving,
  readiness,
  onSave,
  onArchive,
}: {
  status: Status
  isNew: boolean
  dirty: boolean
  saving: Status | null
  readiness?: string
  onSave: (target?: Status) => void
  onArchive: () => void
}) {
  const busy = saving !== null
  return (
    <div className="fixed inset-x-0 bottom-0 z-20 border-t border-line-strong bg-surface/95 backdrop-blur lg:left-[15.5rem]">
      <div className="mx-auto flex w-full max-w-[84rem] flex-wrap items-center justify-between gap-x-6 gap-y-2 px-4 py-3 sm:px-6 lg:px-10">
        <p className="min-w-0 text-[13px]" role="status" aria-live="polite">
          {dirty || isNew ? (
            <span className="inline-flex items-center gap-2 font-bold text-ink">
              <span className="size-2 rounded-full bg-gold" aria-hidden="true" />
              {isNew ? 'Not saved yet' : 'Unsaved changes'}
            </span>
          ) : (
            <span className="inline-flex items-center gap-2 font-bold text-ink-soft">
              <CheckCircleIcon size={16} weight="fill" className="text-good-text" aria-hidden="true" />
              All changes saved
            </span>
          )}
          {readiness && <span className="ml-3 text-ink-muted">{readiness}</span>}
        </p>
        <div className="flex flex-wrap items-center justify-end gap-2">
          {/* Anything that exists and is not already put away can be archived. */}
          {!isNew && status !== 'retired' && (
            <Button variant="danger" onClick={onArchive} disabled={busy}>
              <ArchiveIcon size={16} weight="bold" aria-hidden="true" />
              Archive
            </Button>
          )}
          {status === 'approved' && (
            <>
              <Button onClick={() => onSave('draft')} busy={saving === 'draft'} disabled={busy}>
                Move to drafts
              </Button>
              <Button variant="primary" onClick={() => onSave()} busy={saving === 'approved'} disabled={busy || !dirty}>
                Save changes
              </Button>
            </>
          )}
          {status === 'retired' && (
            <>
              <Button onClick={() => onSave()} busy={saving === 'retired'} disabled={busy || !dirty}>
                Save
              </Button>
              <Button variant="primary" onClick={() => onSave('draft')} busy={saving === 'draft'} disabled={busy}>
                <ArrowCounterClockwiseIcon size={16} weight="bold" aria-hidden="true" />
                Restore as draft
              </Button>
            </>
          )}
          {(status === 'draft' || status === 'review') && (
            <>
              <Button onClick={() => onSave()} busy={saving === status} disabled={busy || (!dirty && !isNew)}>
                {status === 'review' ? 'Save' : 'Save draft'}
              </Button>
              <Button variant="primary" onClick={() => onSave('approved')} busy={saving === 'approved'} disabled={busy}>
                {status === 'review' ? 'Approve and publish' : 'Publish'}
              </Button>
            </>
          )}
        </div>
      </div>
    </div>
  )
}

// ------------------------------------------------------------- the answers

function AnswersCard({
  rows,
  onChange,
  errors,
  onTouch,
  check,
  boardError,
  ties,
}: {
  rows: RowDraft[]
  onChange: (rows: RowDraft[]) => void
  errors: (i: number, key: string) => { text?: string; points?: string }
  onTouch: (name: string) => void
  check: ReturnType<typeof checkDraft>
  boardError?: string
  ties: (readonly [string, string, number])[]
}) {
  const toast = useToast()
  const sorted = useMemo(() => sortedRows(rows), [rows])
  const full = rows.length >= LIMITS.maxAnswers
  const inOrder = rows.filter((r) => !isBlank(r)).every((r, i) => sorted[i]?.key === r.key)
  const left = LIMITS.maxPoints - check.total

  const positionOf = (r: RowDraft) => {
    const i = sorted.findIndex((s) => s.key === r.key)
    return i < 0 ? null : i + 1
  }
  const setRow = (key: string, patch: Partial<RowDraft>) => onChange(rows.map((r) => (r.key === key ? { ...r, ...patch } : r)))
  const focus = (i: number, field: 'text' | 'points') =>
    requestAnimationFrame(() => document.querySelector<HTMLInputElement>(`[data-row-input="${i}:${field}"]`)?.focus())

  const add = () => {
    if (full) return
    onChange([...rows, blankRow()])
    focus(rows.length, 'text')
  }
  const remove = (key: string) => {
    if (rows.length <= 1) return
    onChange(rows.filter((r) => r.key !== key))
  }

  const onKey = (e: KeyboardEvent<HTMLInputElement>, i: number, field: 'text' | 'points') => {
    if (e.key !== 'Enter') return
    e.preventDefault()
    if (field === 'text') focus(i, 'points')
    else if (i < rows.length - 1) focus(i + 1, 'text')
    else if (!full) {
      onChange([...rows, blankRow()])
      focus(i + 1, 'text')
    }
  }

  // Pasting a list (from a document, or two columns copied out of a spreadsheet) fills the
  // board from this row down. A single phrase pastes as the text it is.
  const onPaste = (e: ClipboardEvent<HTMLInputElement>, i: number) => {
    const parsed = parsePasted(e.clipboardData.getData('text'))
    if (parsed.length < 1) return
    e.preventDefault()
    const next = [...rows]
    let used = 0
    parsed.forEach((p, k) => {
      const at = i + k
      if (at >= LIMITS.maxAnswers) return
      const row = { ...(next[at] ?? blankRow()), text: p.text, points: p.points }
      if (at < next.length) next[at] = row
      else next.push(row)
      used++
    })
    onChange(next)
    toast.info(
      `Filled ${plural(used, 'answer')} from what you pasted`,
      used < parsed.length ? `A board holds at most ${LIMITS.maxAnswers}, so the rest were left out.` : 'Check the points: they are people out of 100.',
    )
  }

  return (
    <section aria-labelledby="h-board" className="rounded-2xl border border-line bg-surface p-5">
      <div className="mb-1 flex flex-wrap items-baseline justify-between gap-2">
        <h2 id="h-board" className="text-base font-extrabold text-ink">The board</h2>
        <p className="text-[13px] text-ink-muted">
          <span className="tabular font-bold text-ink-soft">{check.filled}</span> of {LIMITS.maxAnswers} answers
        </p>
      </div>
      <p className="mb-4 text-[13px] text-ink-muted text-pretty">
        What people said, and how many out of 100 said it. The answer most people gave goes on top; the board puts them in order for you. A live question needs at least {LIMITS.minLive} answers.
      </p>

      <div className="grid grid-cols-[2.25rem_minmax(0,1fr)_5rem_2.25rem] items-end gap-x-2 px-0.5 pb-1.5 text-[11px] font-extrabold uppercase tracking-wider text-ink-muted sm:grid-cols-[2.25rem_minmax(0,1fr)_6rem_2.25rem]">
        <span title="Where it sits on the board">No.</span>
        <span>Answer</span>
        <span className="text-right">Points</span>
        <span />
      </div>

      <ul className="flex flex-col gap-2">
        {rows.map((r, i) => {
          const e = errors(i, r.key)
          const pos = positionOf(r)
          const num_ = i + 1
          return (
            <li key={r.key}>
              <div className="grid grid-cols-[2.25rem_minmax(0,1fr)_5rem_2.25rem] items-start gap-x-2 sm:grid-cols-[2.25rem_minmax(0,1fr)_6rem_2.25rem]">
                <span
                  className={cn(
                    'mt-1.5 grid size-8 place-items-center rounded-full border-2 font-board text-base font-extrabold',
                    pos ? 'border-gold/60 bg-page text-gold' : 'border-line text-ink-muted/60',
                  )}
                  title={pos ? `Number ${pos} on the board` : 'Not on the board yet'}
                >
                  <span aria-hidden="true">{pos ? String(pos).padStart(2, '0') : '·'}</span>
                  <span className="sr-only">{pos ? `Number ${pos} on the board` : 'Not on the board yet'}</span>
                </span>
                <Input
                  data-row-input={`${i}:text`}
                  aria-label={`Answer ${num_}`}
                  aria-invalid={e.text ? true : undefined}
                  aria-describedby={e.text ? `row-${r.key}-text-error` : undefined}
                  value={r.text}
                  placeholder={i === 0 ? 'Top answer' : 'Next answer'}
                  onChange={(ev) => setRow(r.key, { text: ev.target.value })}
                  onBlur={() => onTouch(`${r.key}:text`)}
                  onKeyDown={(ev) => onKey(ev, i, 'text')}
                  onPaste={(ev) => onPaste(ev, i)}
                  maxLength={LIMITS.maxAnswer * 3}
                />
                <Input
                  data-row-input={`${i}:points`}
                  aria-label={`Points for answer ${num_}`}
                  aria-invalid={e.points ? true : undefined}
                  aria-describedby={e.points ? `row-${r.key}-points-error` : undefined}
                  className="text-right tabular"
                  inputMode="numeric"
                  autoComplete="off"
                  value={r.points}
                  placeholder="0"
                  maxLength={3}
                  onChange={(ev) => setRow(r.key, { points: ev.target.value.replace(/\D/g, '').slice(0, 3) })}
                  onBlur={() => onTouch(`${r.key}:points`)}
                  onKeyDown={(ev) => onKey(ev, i, 'points')}
                />
                <IconButton label={`Remove answer ${num_}`} size="sm" className="mt-1" disabled={rows.length <= 1} onClick={() => remove(r.key)}>
                  <TrashIcon size={17} weight="bold" />
                </IconButton>
              </div>
              {(e.text || e.points) && (
                <p role="alert" className="mt-1 pl-[2.75rem] text-[13px] font-semibold text-error-text">
                  {e.text && <span id={`row-${r.key}-text-error`} className="block">{e.text}</span>}
                  {e.points && <span id={`row-${r.key}-points-error`} className="block">{e.points}</span>}
                </p>
              )}
            </li>
          )
        })}
      </ul>

      <div className="mt-3 flex flex-wrap items-center gap-2">
        <Button size="sm" onClick={add} disabled={full}>
          <PlusIcon size={15} weight="bold" aria-hidden="true" />
          Add an answer
        </Button>
        <Button
          size="sm"
          variant="ghost"
          disabled={inOrder}
          onClick={() => onChange([...sorted, ...rows.filter((r) => isBlank(r))])}
          title="Put the rows in the order they will have on the board"
        >
          <SortDescendingIcon size={15} weight="bold" aria-hidden="true" />
          Sort rows by points
        </Button>
        <span className="ml-auto inline-flex items-center gap-1.5 text-[12px] text-ink-muted">
          <CopySimpleIcon size={14} weight="bold" aria-hidden="true" />
          Paste a list from a spreadsheet and it fills the board
        </span>
      </div>

      <PointsMeter total={check.total} left={left} />
      {boardError && (
        <p role="alert" className="mt-2 flex items-start gap-1.5 text-[13px] font-semibold text-error-text">
          <WarningIcon size={16} weight="fill" className="mt-px shrink-0" aria-hidden="true" />
          {boardError}
        </p>
      )}
      {ties.length > 0 && (
        <Callout tone="warning" className="mt-4" icon={<WarningIcon size={20} weight="fill" className="text-warning" aria-hidden="true" />} title="Two answers are worth the same">
          {ties.map(([a, b, p]) => (
            <p key={`${a}-${b}`}>
              “{a}” and “{b}” are both worth {p}. The one higher on the board wins a tie, which can look unfair when the scores match. Move one of them by a point, or leave it if that is the truth.
            </p>
          ))}
        </Callout>
      )}
    </section>
  )
}

/** How much of the hundred is used. The fill is the one chart colour; going over turns it
 *  red and says so in words, so the state is never colour alone. */
function PointsMeter({ total, left }: { total: number; left: number }) {
  const over = total > LIMITS.maxPoints
  return (
    <div className="mt-5">
      <div className="mb-1.5 flex items-baseline justify-between text-[13px]">
        <span className="font-bold text-ink-soft">Points used</span>
        <span className={cn('tabular font-bold', over ? 'text-error-text' : 'text-ink-soft')}>
          {total} of {LIMITS.maxPoints}
          <span className="ml-2 font-semibold text-ink-muted">
            {over ? `${-left} too many` : left === 0 ? 'all used' : `${left} left`}
          </span>
        </span>
      </div>
      <div
        role="meter"
        aria-label="Points used"
        aria-valuemin={0}
        aria-valuemax={LIMITS.maxPoints}
        aria-valuenow={Math.min(total, LIMITS.maxPoints)}
        aria-valuetext={`${total} of ${LIMITS.maxPoints}${over ? ', too many' : ''}`}
        className="h-2 overflow-hidden rounded-full bg-high"
      >
        <div
          className={cn('h-full rounded-full transition-[width] duration-200', over ? 'bg-critical' : 'bg-series')}
          style={{ width: `${Math.min(100, total)}%` }}
        />
      </div>
      <p className="mt-1.5 text-[12px] text-ink-muted">It does not have to reach 100: not everyone gives an answer that makes the board.</p>
    </div>
  )
}

function Counter({ n, soft, max }: { n: number; soft?: number; max: number }) {
  const over = n > max
  const warn = !over && soft !== undefined && n > soft
  return (
    <span
      className={cn('tabular text-[12px] font-bold', over ? 'text-error-text' : warn ? 'text-warning' : 'text-ink-muted')}
      aria-label={`${n} of ${max} characters${over ? ', too long' : warn ? ', getting long' : ''}`}
    >
      {n}/{max}
    </span>
  )
}

// ------------------------------------------------------------ side panels

function Panel({ title, children, className }: { title: string; children: ReactNode; className?: string }) {
  return (
    <section className={cn('rounded-2xl border border-line bg-surface p-4', className)}>
      <h2 className="mb-3 text-sm font-extrabold text-ink">{title}</h2>
      {children}
    </section>
  )
}

function SimilarPanel({ similar }: { similar: SimilarQuestion[] | null }) {
  if (similar === null) return null
  return (
    <Panel title="Already in the bank">
      {similar.length === 0 ? (
        <p className="text-[13px] text-ink-muted">Nothing worded much like this. It looks new.</p>
      ) : (
        <>
          <p className="mb-2.5 text-[13px] text-ink-muted">
            {similar.length === 1 ? 'This is worded much like one you have' : `These are worded much like ${similar.length} you have`}. Players repeat a question they have already played, so check it is not the same one.
          </p>
          <ul className="flex flex-col gap-2">
            {similar.map((s) => (
              <li key={s.id} className="rounded-lg border border-line bg-raised px-3 py-2.5">
                <a href={href(`/questions/${s.id}`)} target="_blank" rel="noreferrer" className="text-[13px] font-bold leading-snug text-ink text-pretty hover:text-gold hover:underline">
                  {s.prompt}
                  <span className="sr-only"> (opens in a new tab)</span>
                </a>
                <p className="mt-1.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-[12px] text-ink-muted">
                  <StatusBadge status={s.status} />
                  <RegionTag code={s.region} />
                  <span>
                    {s.category} · {s.timesAsked === 0 ? 'never asked' : `asked ${plural(s.timesAsked, 'time')}`} · <span className="tabular">{pct(s.similarity)}</span> alike
                  </span>
                </p>
              </li>
            ))}
          </ul>
        </>
      )}
    </Panel>
  )
}

function StatsPanel({ q }: { q: EditorQuestion }) {
  const s = q.stats
  const answered = s.timesAsked > 0 ? s.timesSolved / s.timesAsked : null
  return (
    <Panel title="How it has done">
      {s.timesAsked === 0 ? (
        <p className="mb-3 text-[13px] text-ink-muted">
          {q.status === 'approved' ? 'Live, and never asked yet. It is as fresh as a question gets.' : 'Never asked. Questions are only asked once they are live.'}
        </p>
      ) : (
        <p className="mb-3 text-[13px] text-ink-muted">
          Asked <strong className="tabular text-ink">{num(s.timesAsked)}</strong> {s.timesAsked === 1 ? 'time' : 'times'}
          {s.lastAskedAt && <>, most recently <span title={exact(s.lastAskedAt)}>{relative(s.lastAskedAt)}</span></>}.
        </p>
      )}
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 text-[13px]">
        {answered !== null && (
          <>
            <dt className="text-ink-muted">Answered in time</dt>
            <dd className="tabular text-right text-ink-soft" title="Rounds where somebody locked an answer before the clock ran out">
              {s.timesSolved} of {s.timesAsked} ({pct(answered)})
            </dd>
          </>
        )}
        <dt className="text-ink-muted">Drawn into games</dt>
        <dd className="tabular text-right text-ink-soft" title="Including games that were never played">{num(s.timesServed)}</dd>
        <dt className="text-ink-muted">Written</dt>
        <dd className="text-right text-ink-soft" title={exact(q.createdAt)}>
          {q.createdBy ? q.createdBy.name : <SourceTag source={q.source} />} · {relative(q.createdAt)}
        </dd>
        <dt className="text-ink-muted">Last edited</dt>
        <dd className="text-right text-ink-soft" title={exact(q.editedAt)}>
          {q.editedBy ? `${q.editedBy.name} · ` : ''}
          {relative(q.editedAt)}
        </dd>
        <dt className="text-ink-muted">Version</dt>
        <dd className="tabular text-right text-ink-soft">{q.revision}</dd>
      </dl>
    </Panel>
  )
}

function EvidencePanel({ q }: { q: EditorQuestion }) {
  const e = q.evidence!
  const entries = Object.entries(e.judge ?? {}).filter(([, v]) => typeof v === 'number' || typeof v === 'string')
  const reason = entries.find(([k]) => k === 'reason')?.[1]
  const scores = entries.filter(([k, v]) => k !== 'reason' && typeof v === 'number') as [string, number][]
  return (
    <Panel title="Written by the AI">
      <p className="mb-3 text-[13px] text-ink-muted text-pretty">
        A model wrote this question, then asked a simulated panel of {e.panelSize} people to answer it. The points are that panel&rsquo;s tally, not a real survey. If you change the points, yours replace the panel&rsquo;s.
      </p>
      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 text-[13px]">
        <dt className="text-ink-muted">Panel covered</dt>
        <dd className="tabular text-right text-ink-soft" title="The share of what the panel said that made the board">{pct(e.coverage)}</dd>
        <dt className="text-ink-muted">Judge&rsquo;s overall</dt>
        <dd className="tabular text-right text-ink-soft">{e.quality.toFixed(1)} / 5</dd>
        {scores.map(([k, v]) => (
          <div key={k} className="contents">
            <dt className="capitalize text-ink-muted">{k.replace(/_/g, ' ')}</dt>
            <dd className="tabular text-right text-ink-soft">{v} / 5</dd>
          </div>
        ))}
      </dl>
      {typeof reason === 'string' && reason && <p className="mt-3 border-t border-line pt-3 text-[13px] italic text-ink-muted text-pretty">“{reason}”</p>}
    </Panel>
  )
}

