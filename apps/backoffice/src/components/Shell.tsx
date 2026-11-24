import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { Dialog } from 'radix-ui'
import {
  ArrowSquareOutIcon,
  ListChecksIcon,
  ListIcon,
  SignOutIcon,
  SquaresFourIcon,
  TagIcon,
  UserCircleIcon,
  XIcon,
} from '@phosphor-icons/react'
import { api } from '@/api/client'
import { useAuth, useUser } from '@/lib/auth'
import { Link, useLocation } from '@/lib/router'
import { initials, num } from '@/lib/format'
import { cn } from '@/lib/cn'
import { IconButton } from './ui/button'
import { useToast } from './ui/toast'

// What the shell knows that pages can change: how many AI drafts are waiting for a person.
interface Badges {
  review: number
  /** Ask the server again, after something was approved, archived or written. */
  refresh: () => void
}
const BadgesContext = createContext<Badges>({ review: 0, refresh: () => {} })
export const useBadges = () => useContext(BadgesContext)

export function Brand({ className }: { className?: string }) {
  return (
    <div className={cn('flex items-center gap-3', className)}>
      <img src={`${import.meta.env.BASE_URL}favicon.svg`} alt="" className="size-9" width={36} height={36} />
      <div className="leading-none">
        <p className="font-board text-[1.35rem] font-extrabold uppercase tracking-wide text-gold">On The Board</p>
        <p className="mt-1 text-[11px] font-bold uppercase tracking-[0.22em] text-ink-muted">Back office</p>
      </div>
    </div>
  )
}

const NAV = [
  { to: '/', label: 'Overview', icon: SquaresFourIcon, match: (p: string) => p === '/' },
  { to: '/questions', label: 'Questions', icon: ListChecksIcon, match: (p: string) => p.startsWith('/questions') },
  { to: '/categories', label: 'Categories', icon: TagIcon, match: (p: string) => p.startsWith('/categories') },
] as const

function Nav({ onNavigate }: { onNavigate?: () => void }) {
  const { path } = useLocation()
  const { review } = useBadges()
  return (
    <nav aria-label="Back office" className="flex flex-col gap-1">
      {NAV.map(({ to, label, icon: Icon, match }) => {
        const on = match(path)
        return (
          <Link
            key={to}
            to={to}
            onClick={onNavigate}
            aria-current={on ? 'page' : undefined}
            className={cn(
              'group flex h-10 items-center gap-3 rounded-lg px-3 text-sm font-bold transition-colors duration-150',
              'pointer-coarse:h-11',
              on ? 'bg-high text-ink shadow-[inset_0_0_0_1px_var(--color-line-strong)]' : 'text-ink-muted hover:bg-white/5 hover:text-ink',
            )}
          >
            <Icon size={20} weight={on ? 'fill' : 'bold'} className={cn('shrink-0', on ? 'text-gold' : 'text-ink-muted group-hover:text-ink-soft')} aria-hidden="true" />
            <span className="flex-1">{label}</span>
            {to === '/questions' && review > 0 && (
              <span
                className="tabular rounded-full bg-gold px-2 text-xs font-extrabold leading-5 text-page"
                title={`${review} written by the AI, waiting for a person`}
              >
                {num(review)}
                <span className="sr-only"> waiting for review</span>
              </span>
            )}
          </Link>
        )
      })}
    </nav>
  )
}

function Account({ onNavigate }: { onNavigate?: () => void }) {
  const user = useUser()
  const { signOut } = useAuth()
  const toast = useToast()
  const { path } = useLocation()
  const on = path.startsWith('/account')
  return (
    <div className="flex flex-col gap-1">
      <a
        href="/"
        target="_blank"
        rel="noreferrer"
        className="flex h-10 items-center gap-3 rounded-lg px-3 text-sm font-bold text-ink-muted transition-colors hover:bg-white/5 hover:text-ink pointer-coarse:h-11"
      >
        <ArrowSquareOutIcon size={20} weight="bold" aria-hidden="true" />
        Open the game
        <span className="sr-only"> (opens in a new tab)</span>
      </a>
      <Link
        to="/account"
        onClick={onNavigate}
        aria-current={on ? 'page' : undefined}
        className={cn(
          'flex items-center gap-3 rounded-lg px-3 py-2 transition-colors',
          on ? 'bg-high shadow-[inset_0_0_0_1px_var(--color-line-strong)]' : 'hover:bg-white/5',
        )}
      >
        <span className="grid size-9 shrink-0 place-items-center rounded-full bg-host-deep text-[13px] font-extrabold text-white" aria-hidden="true">
          {initials(user.displayName)}
        </span>
        <span className="min-w-0 flex-1 leading-tight">
          <span className="block truncate text-sm font-bold text-ink">{user.displayName}</span>
          <span className="block text-xs font-semibold capitalize text-ink-muted">{user.role}</span>
        </span>
        <UserCircleIcon size={18} weight="bold" className="shrink-0 text-ink-muted" aria-hidden="true" />
      </Link>
      <button
        type="button"
        onClick={() => {
          void signOut().then(() => toast.info('You are signed out.'))
        }}
        className="flex h-10 items-center gap-3 rounded-lg px-3 text-sm font-bold text-ink-muted transition-colors hover:bg-white/5 hover:text-ink pointer-coarse:h-11"
      >
        <SignOutIcon size={20} weight="bold" aria-hidden="true" />
        Sign out
      </button>
    </div>
  )
}

export function Shell({ children }: { children: ReactNode }) {
  const { path } = useLocation()
  const [menu, setMenu] = useState(false)
  const main = useRef<HTMLElement>(null)
  const [review, setReview] = useState(0)

  const refresh = useCallback(() => {
    api
      .questions({ status: ['review'], limit: 1 })
      .then((p) => setReview(p.counts.review ?? 0))
      .catch(() => {
        /* a badge is not worth an error message */
      })
  }, [])
  useEffect(refresh, [refresh])

  // Moving to another screen puts focus at the top of it, so a keyboard or screen-reader
  // user starts reading from the heading, not from wherever the last page left them.
  // Changing only a filter (the query string) does not move anyone.
  //
  // A screen that has already put the cursor somewhere useful keeps it. The new-question
  // form does: this effect runs after the form has mounted, and would otherwise take the
  // cursor out of the first field the moment it arrived.
  const first = useRef(true)
  useEffect(() => {
    if (first.current) {
      first.current = false
      return
    }
    window.scrollTo({ top: 0 })
    const el = main.current
    const focused = document.activeElement
    if (el && focused && focused !== el && el.contains(focused)) return
    el?.focus({ preventScroll: true })
  }, [path])

  const badges = useMemo<Badges>(() => ({ review, refresh }), [review, refresh])

  return (
    <BadgesContext.Provider value={badges}>
      <a
        href="#main"
        onClick={(e) => {
          e.preventDefault()
          main.current?.focus()
        }}
        className="sr-only z-[90] rounded-lg bg-gold px-4 py-2 text-sm font-bold text-page focus:not-sr-only focus:fixed focus:left-3 focus:top-3"
      >
        Skip to the content
      </a>

      {/* Wide screens: a sidebar that stays put. */}
      <aside aria-label="Sidebar" className="fixed inset-y-0 left-0 z-30 hidden w-[15.5rem] flex-col border-r border-line bg-surface px-3 py-4 lg:flex">
        <Brand className="px-2 pb-6 pt-1" />
        <Nav />
        <div className="mt-auto pt-6">
          <Account />
        </div>
      </aside>

      {/* Narrow screens: a top bar, and the same menu in a drawer. */}
      <header className="sticky top-0 z-30 flex h-14 items-center justify-between border-b border-line bg-surface/95 px-4 backdrop-blur lg:hidden">
        <Brand />
        <Dialog.Root open={menu} onOpenChange={setMenu}>
          <Dialog.Trigger asChild>
            <IconButton label="Open the menu">
              <ListIcon size={22} weight="bold" />
            </IconButton>
          </Dialog.Trigger>
          <Dialog.Portal>
            <Dialog.Overlay className="fixed inset-0 z-40 bg-page/80 backdrop-blur-[3px] data-[state=open]:animate-[fade-in_0.15s_ease-out]" />
            <Dialog.Content className="fixed inset-y-0 right-0 z-50 flex w-[min(20rem,calc(100vw-3rem))] flex-col border-l border-line-strong bg-surface px-3 py-4 outline-none data-[state=open]:animate-[rise-in_0.2s_var(--ease-out-expo)]">
              <div className="mb-4 flex items-center justify-between px-2">
                <Dialog.Title className="text-sm font-extrabold uppercase tracking-[0.18em] text-ink-muted">Menu</Dialog.Title>
                <Dialog.Close asChild>
                  <IconButton label="Close the menu" size="sm">
                    <XIcon size={18} weight="bold" />
                  </IconButton>
                </Dialog.Close>
              </div>
              <Dialog.Description className="sr-only">Move between the parts of the back office</Dialog.Description>
              <Nav onNavigate={() => setMenu(false)} />
              <div className="mt-auto pt-6">
                <Account onNavigate={() => setMenu(false)} />
              </div>
            </Dialog.Content>
          </Dialog.Portal>
        </Dialog.Root>
      </header>

      <main ref={main} id="main" tabIndex={-1} className="min-h-dvh outline-none lg:pl-[15.5rem]">
        <div className="mx-auto w-full max-w-[84rem] px-4 pb-24 pt-6 sm:px-6 lg:px-10 lg:pt-9">{children}</div>
      </main>
    </BadgesContext.Provider>
  )
}

/** A page's title, what it is for, and what to do from it. */
export function PageHeader({ title, subtitle, actions }: { title: string; subtitle?: ReactNode; actions?: ReactNode }) {
  return (
    <div className="mb-6 flex flex-wrap items-end justify-between gap-x-6 gap-y-3">
      <div className="min-w-0">
        <h1 className="text-[1.75rem] font-extrabold leading-tight text-ink">{title}</h1>
        {subtitle && <p className="mt-1 max-w-2xl text-[15px] text-ink-muted text-pretty">{subtitle}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </div>
  )
}
