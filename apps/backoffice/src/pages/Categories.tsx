import { useEffect, useState, type FormEvent } from 'react'
import { ArrowDownIcon, ArrowUpIcon, EyeSlashIcon, PencilSimpleIcon, PlusIcon, WarningCircleIcon } from '@phosphor-icons/react'
import { api } from '@/api/client'
import { ApiError, type AdminCategory } from '@/api/types'
import { useCategories } from '@/lib/data'
import { useDocumentTitle } from '@/lib/hooks'
import { Link } from '@/lib/router'
import { ACCENTS, GAME_TILE, MIN_ACCENT_CONTRAST, contrast, isHex } from '@/lib/color'
import { num } from '@/lib/format'
import { cn } from '@/lib/cn'
import { PageHeader } from '@/components/Shell'
import { Button, IconButton } from '@/components/ui/button'
import { Field, Input, SwitchField } from '@/components/ui/form'
import { Badge, CategoryDot } from '@/components/ui/badge'
import { Callout, EmptyState, ErrorState, Skeleton } from '@/components/ui/feedback'
import { Modal } from '@/components/ui/modal'
import { useToast } from '@/components/ui/toast'

// A game takes five questions from one category (see the Overview).
const MIN_TO_PLAY = 5

export function Categories() {
  useDocumentTitle('Categories')
  const toast = useToast()
  const res = useCategories()
  const list = res.data ?? []
  const [editing, setEditing] = useState<AdminCategory | 'new' | null>(null)
  const [announce, setAnnounce] = useState('')

  const move = async (slug: string, dir: -1 | 1) => {
    const i = list.findIndex((c) => c.slug === slug)
    const j = i + dir
    if (i < 0 || j < 0 || j >= list.length) return
    const next = [...list]
    ;[next[i], next[j]] = [next[j], next[i]]
    res.setData(next) // shown at once; put right if the server says no
    setAnnounce(`${list[i].name} moved to position ${j + 1} of ${list.length}.`)
    try {
      res.setData(await api.reorderCategories(next.map((c) => c.slug)))
    } catch (err) {
      res.reload()
      toast.error('The new order was not saved', err instanceof ApiError ? err.message : undefined)
    }
  }

  const setActive = async (c: AdminCategory, active: boolean) => {
    res.setData((prev) => prev?.map((x) => (x.slug === c.slug ? { ...x, active } : x)))
    try {
      const saved = await api.updateCategory(c.slug, { active })
      res.setData((prev) => prev?.map((x) => (x.slug === c.slug ? saved : x)))
      toast.success(active ? `${c.name} is shown to players` : `${c.name} is hidden from players`)
    } catch (err) {
      res.reload()
      toast.error('That did not save', err instanceof ApiError ? err.message : undefined)
    }
  }

  return (
    <>
      <PageHeader
        title="Categories"
        subtitle="What players choose from when they start a game, in the order they see it."
        actions={
          <Button variant="primary" size="lg" onClick={() => setEditing('new')}>
            <PlusIcon size={18} weight="bold" aria-hidden="true" />
            New category
          </Button>
        }
      />

      {res.error && !res.data ? (
        <ErrorState error={res.error} onRetry={res.reload} />
      ) : !res.data ? (
        <div className="flex flex-col gap-3" aria-busy="true">
          <span className="sr-only" role="status">Loading the categories</span>
          {Array.from({ length: 5 }, (_, i) => (
            <Skeleton key={i} className="h-20" />
          ))}
        </div>
      ) : list.length === 0 ? (
        <div className="rounded-2xl border border-line bg-surface">
          <EmptyState title="No categories yet" action={<Button variant="primary" onClick={() => setEditing('new')}>Add the first one</Button>}>
            Every question belongs to a category, and players pick one to start a game.
          </EmptyState>
        </div>
      ) : (
        <>
          <ul className="flex flex-col gap-3">
            {list.map((c, i) => {
              // Playable, not live: a regional question is live, but a player who has not
              // chosen its region is never asked it, so it does not make a game for them.
              const short = c.playable < MIN_TO_PLAY
              return (
                <li
                  key={c.slug}
                  className={cn(
                    'grid items-center gap-x-4 gap-y-3 rounded-2xl border border-line bg-surface px-4 py-3.5 sm:grid-cols-[auto_minmax(0,1fr)_auto] lg:grid-cols-[auto_minmax(0,1fr)_minmax(0,16rem)_auto_auto]',
                    !c.active && 'opacity-75',
                  )}
                >
                  <div className="flex flex-col">
                    <IconButton label={`Move ${c.name} up`} size="sm" disabled={i === 0} onClick={() => void move(c.slug, -1)}>
                      <ArrowUpIcon size={16} weight="bold" />
                    </IconButton>
                    <IconButton label={`Move ${c.name} down`} size="sm" disabled={i === list.length - 1} onClick={() => void move(c.slug, 1)}>
                      <ArrowDownIcon size={16} weight="bold" />
                    </IconButton>
                  </div>

                  <div className="min-w-0">
                    <p className="flex flex-wrap items-center gap-x-2.5 gap-y-1 text-base font-extrabold text-ink">
                      <CategoryDot color={c.accent} className="size-3" />
                      <span className="min-w-0 break-words">{c.name}</span>
                      {!c.active && (
                        <Badge icon={<EyeSlashIcon size={13} weight="bold" aria-hidden="true" />}>Hidden from players</Badge>
                      )}
                      {c.active && short && (
                        <Badge tone="critical" icon={<WarningCircleIcon size={13} weight="fill" aria-hidden="true" />} title="A game takes five questions from one category. A player who has not chosen a region is asked only the Global ones, so this category cannot start a game for them yet.">
                          Needs {MIN_TO_PLAY} live Global questions to be playable
                        </Badge>
                      )}
                    </p>
                    <p className="mt-0.5 text-[13px] text-ink-muted">{c.tagline || 'No tagline'}</p>
                  </div>

                  <p className="text-[13px] text-ink-soft sm:col-span-2 sm:col-start-2 lg:col-span-1 lg:col-start-auto">
                    <Link to={`/questions?category=${encodeURIComponent(c.slug)}`} className="font-bold hover:text-gold hover:underline">
                      <span className="tabular">{num(c.live)}</span> live
                    </Link>
                    <span className="text-ink-muted">
                      {c.live > c.playable && (
                        <>
                          {' · '}
                          <span className="tabular">{num(c.live - c.playable)}</span> regional
                        </>
                      )}
                      {' · '}
                      <span className="tabular">{num(c.drafts)}</span> drafts
                      {c.review > 0 && <> · <span className="tabular">{num(c.review)}</span> to review</>}
                      {c.retired > 0 && <> · <span className="tabular">{num(c.retired)}</span> archived</>}
                    </span>
                  </p>

                  <div className="sm:col-start-3 sm:row-start-1 lg:col-start-auto lg:row-start-auto">
                    <SwitchField
                      label={c.active ? 'Shown' : 'Hidden'}
                      checked={c.active}
                      onCheckedChange={(v) => void setActive(c, v)}
                    />
                  </div>

                  <Button size="sm" onClick={() => setEditing(c)} aria-label={`Edit ${c.name}`}>
                    <PencilSimpleIcon size={15} weight="bold" aria-hidden="true" />
                    Edit
                  </Button>
                </li>
              )
            })}
          </ul>
          <p className="sr-only" role="status" aria-live="polite">{announce}</p>
          <Callout tone="info" className="mt-5">
            A hidden category keeps its questions but is not offered to players, and games already started in it carry on. A category&rsquo;s link in the game never changes when you rename it.
          </Callout>
        </>
      )}

      <CategoryDialog
        target={editing}
        onClose={() => setEditing(null)}
        onSaved={(c, created) => {
          setEditing(null)
          res.reload()
          toast.success(created ? `${c.name} added` : `${c.name} saved`)
        }}
      />
    </>
  )
}

// ----------------------------------------------------------------- the form

function CategoryDialog({
  target,
  onClose,
  onSaved,
}: {
  target: AdminCategory | 'new' | null
  onClose: () => void
  onSaved: (c: AdminCategory, created: boolean) => void
}) {
  const creating = target === 'new'
  const existing = target && target !== 'new' ? target : null
  const [name, setName] = useState('')
  const [tagline, setTagline] = useState('')
  const [accent, setAccent] = useState<string>(ACCENTS[0])
  const [busy, setBusy] = useState(false)
  const [errors, setErrors] = useState<Partial<Record<'name' | 'tagline' | 'accent', string>>>({})

  useEffect(() => {
    if (target === null) return
    setName(existing?.name ?? '')
    setTagline(existing?.tagline ?? '')
    setAccent(existing?.accent ?? ACCENTS[(Math.random() * ACCENTS.length) | 0])
    setErrors({})
    setBusy(false)
  }, [target, existing])

  const hexOk = isHex(accent)
  const dim = hexOk && contrast(accent, GAME_TILE) < MIN_ACCENT_CONTRAST

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    const next: typeof errors = {}
    if (name.trim().length < 2) next.name = 'Give the category a name.'
    if (!hexOk) next.accent = 'Choose a colour.'
    if (next.name || next.accent) {
      setErrors(next)
      return
    }
    setBusy(true)
    try {
      const saved = existing
        ? await api.updateCategory(existing.slug, { name: name.trim(), tagline: tagline.trim(), accent })
        : await api.createCategory({ name: name.trim(), tagline: tagline.trim(), accent })
      onSaved(saved, !existing)
    } catch (err) {
      if (err instanceof ApiError && err.status === 422) {
        const out: typeof errors = {}
        for (const p of err.problems.length ? err.problems : [{ field: err.field ?? '', message: err.message }]) {
          if (p.field === 'name' || p.field === 'tagline' || p.field === 'accent') out[p.field] = p.message
        }
        setErrors(out)
      } else {
        setErrors({ name: err instanceof ApiError ? err.message : 'That did not save. Try again.' })
      }
      setBusy(false)
    }
  }

  return (
    <Modal
      open={target !== null}
      onOpenChange={(o) => !o && onClose()}
      title={creating ? 'New category' : `Edit ${existing?.name ?? 'category'}`}
      description="What players see on the button they press to start a game."
      footer={
        <>
          <Button variant="ghost" onClick={onClose} disabled={busy}>Cancel</Button>
          <Button variant="primary" type="submit" form="category-form" busy={busy}>
            {creating ? 'Add category' : 'Save'}
          </Button>
        </>
      }
    >
      <form id="category-form" onSubmit={submit} noValidate className="flex flex-col gap-4">
        <Field label="Name" required error={errors.name} right={<span className="tabular text-[12px] text-ink-muted">{[...name].length}/40</span>}>
          {(p) => <Input {...p} value={name} maxLength={60} autoFocus onChange={(e) => { setName(e.target.value); setErrors((x) => ({ ...x, name: undefined })) }} />}
        </Field>
        <Field label="Tagline" error={errors.tagline} hint="Optional. A few words on what the category is about." right={<span className="tabular text-[12px] text-ink-muted">{[...tagline].length}/80</span>}>
          {(p) => <Input {...p} value={tagline} maxLength={120} onChange={(e) => setTagline(e.target.value)} />}
        </Field>

        <fieldset>
          <legend className="mb-1.5 text-[13px] font-bold text-ink-soft">Colour</legend>
          <div className="flex flex-wrap gap-2" role="radiogroup" aria-label="Colour">
            {ACCENTS.map((c) => (
              <button
                key={c}
                type="button"
                role="radio"
                aria-checked={accent.toLowerCase() === c}
                aria-label={c}
                onClick={() => { setAccent(c); setErrors((x) => ({ ...x, accent: undefined })) }}
                className={cn(
                  'size-8 rounded-full border-2 transition-transform duration-150 hover:scale-110',
                  accent.toLowerCase() === c ? 'border-ink shadow-[0_0_0_2px_var(--color-surface),0_0_0_4px_var(--color-ink)]' : 'border-transparent',
                )}
                style={{ background: c }}
              />
            ))}
          </div>
          <div className="mt-3 flex items-center gap-3">
            <input
              type="color"
              aria-label="Pick any colour"
              value={hexOk ? accent : '#9b7bff'}
              onChange={(e) => setAccent(e.target.value)}
              className="size-10 shrink-0 cursor-pointer rounded-lg border border-line-strong bg-transparent p-0.5"
            />
            <Input
              aria-label="Colour as a hex code"
              value={accent}
              onChange={(e) => setAccent(e.target.value)}
              aria-invalid={errors.accent ? true : undefined}
              spellCheck={false}
              maxLength={7}
              className="w-32 font-mono"
            />
          </div>
          {errors.accent && <p role="alert" className="mt-1.5 text-[13px] font-semibold text-error-text">{errors.accent}</p>}
          {dim && (
            <p className="mt-1.5 flex items-start gap-1.5 text-[13px] text-warning">
              <WarningCircleIcon size={16} weight="fill" className="mt-px shrink-0" aria-hidden="true" />
              This colour is dark. The game writes the category&rsquo;s name in it on a dark button, so it may be hard to read.
            </p>
          )}
        </fieldset>

        <div>
          <p className="mb-1.5 text-[13px] font-bold text-ink-soft">How it looks in the game</p>
          <div
            className="flex h-16 w-40 flex-col justify-center rounded-2xl border-2 px-3"
            style={{ borderColor: hexOk ? accent : 'var(--color-line)', background: GAME_TILE }}
          >
            <span className="truncate font-board text-lg font-extrabold uppercase leading-tight tracking-wide" style={{ color: hexOk ? accent : 'var(--color-ink)' }}>
              {name.trim() || 'Category'}
            </span>
            <span className="text-[0.7rem] font-bold text-ink-muted">{existing ? `${num(existing.live)} questions` : '0 questions'}</span>
          </div>
        </div>
      </form>
    </Modal>
  )
}
