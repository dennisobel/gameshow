import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type AnchorHTMLAttributes,
  type ReactNode,
} from 'react'

// A small history-API router. The back office has six screens and one rule that
// matters more than any of them (never lose what somebody was typing), so this does
// exactly two jobs: put the screen in the address bar, so a view can be bookmarked or
// sent to a colleague, and let a screen veto a move away from it.

/** "/admin" when served under /admin/, whatever the build was told its base is. */
const BASE = import.meta.env.BASE_URL.replace(/\/$/, '')

export interface Loc {
  /** The path inside the app: "/questions/abc", never "/admin/questions/abc". */
  path: string
  /** "?status=draft", or "". */
  search: string
}

function read(): Loc {
  let p = window.location.pathname
  if (p === BASE || p.startsWith(BASE + '/')) p = p.slice(BASE.length)
  return { path: p === '' ? '/' : p, search: window.location.search }
}

/** Asked before leaving a screen. Resolve false to stay. */
type Guard = () => boolean | Promise<boolean>

interface RouterApi {
  loc: Loc
  navigate: (to: string, opts?: { replace?: boolean }) => Promise<boolean>
  addGuard: (guard: Guard) => () => void
}

const RouterContext = createContext<RouterApi | null>(null)

export function Router({ children }: { children: ReactNode }) {
  const [loc, setLoc] = useState<Loc>(read)
  const guards = useRef(new Set<Guard>())
  const current = useRef(loc)
  current.current = loc

  const allowed = useCallback(async () => {
    for (const g of [...guards.current]) {
      if (!(await g())) return false
    }
    return true
  }, [])

  const navigate = useCallback(
    async (to: string, opts: { replace?: boolean } = {}) => {
      const here = current.current
      const target = to.startsWith('/') ? to : `/${to}`
      // Going nowhere (the same address) is not a reason to interrupt anyone.
      if (target === here.path + here.search) return true
      if (!(await allowed())) return false
      const url = BASE + target
      if (opts.replace) window.history.replaceState(null, '', url)
      else window.history.pushState(null, '', url)
      setLoc(read())
      return true
    },
    [allowed],
  )

  const addGuard = useCallback((g: Guard) => {
    guards.current.add(g)
    return () => {
      guards.current.delete(g)
    }
  }, [])

  useEffect(() => {
    // Back and forward have already moved the address by the time this runs. If a
    // screen objects, put the address back where it was.
    const onPop = async () => {
      const next = read()
      const here = current.current
      if (next.path === here.path && next.search === here.search) return
      if (guards.current.size > 0 && !(await allowed())) {
        window.history.pushState(null, '', BASE + here.path + here.search)
        return
      }
      setLoc(next)
    }
    window.addEventListener('popstate', onPop)
    return () => window.removeEventListener('popstate', onPop)
  }, [allowed])

  const api = useMemo<RouterApi>(() => ({ loc, navigate, addGuard }), [loc, navigate, addGuard])
  return <RouterContext.Provider value={api}>{children}</RouterContext.Provider>
}

function useRouter(): RouterApi {
  const r = useContext(RouterContext)
  if (!r) throw new Error('useRouter must be used inside <Router>')
  return r
}

export const useLocation = () => useRouter().loc
export const useNavigate = () => useRouter().navigate

/** Where to send someone, as a path this router understands. */
export const href = (to: string) => BASE + to

/** A link that moves within the app without reloading, and still works with a
 *  middle-click, a new tab, or "copy link address". */
export function Link({
  to,
  replace,
  onClick,
  ...rest
}: { to: string; replace?: boolean } & Omit<AnchorHTMLAttributes<HTMLAnchorElement>, 'href'>) {
  const { navigate } = useRouter()
  return (
    <a
      {...rest}
      href={href(to)}
      onClick={(e) => {
        onClick?.(e)
        if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || rest.target === '_blank') return
        e.preventDefault()
        void navigate(to, { replace })
      }}
    />
  )
}

/** The query string as a value, and a way to change parts of it. An empty value removes
 *  the key, so a cleared filter leaves no trace in the address. */
export function useSearchParams(): [URLSearchParams, (changes: Record<string, string | undefined>, opts?: { replace?: boolean }) => void] {
  const { loc, navigate } = useRouter()
  const params = useMemo(() => new URLSearchParams(loc.search), [loc.search])
  const set = useCallback(
    (changes: Record<string, string | undefined>, opts: { replace?: boolean } = { replace: true }) => {
      const next = new URLSearchParams(window.location.search)
      for (const [k, v] of Object.entries(changes)) {
        if (v === undefined || v === '') next.delete(k)
        else next.set(k, v)
      }
      const qs = next.toString()
      void navigate(`${read().path}${qs ? `?${qs}` : ''}`, opts)
    },
    [navigate],
  )
  return [params, set]
}

/**
 * While `when` is true, leaving the screen (a link, back, closing the tab) asks first.
 * `ask` shows the question and says whether to go ahead; the browser's own prompt
 * handles closing the tab, where it cannot be replaced.
 */
export function useBlocker(when: boolean, ask: () => Promise<boolean>) {
  const { addGuard } = useRouter()
  const askRef = useRef(ask)
  askRef.current = ask
  useEffect(() => {
    if (!when) return
    const off = addGuard(() => askRef.current())
    const warn = (e: BeforeUnloadEvent) => {
      e.preventDefault()
      e.returnValue = ''
    }
    window.addEventListener('beforeunload', warn)
    return () => {
      off()
      window.removeEventListener('beforeunload', warn)
    }
  }, [when, addGuard])
}

/** Matches "/questions/:id" against a path, returning the named parts or null. */
export function match(pattern: string, path: string): Record<string, string> | null {
  const a = pattern.split('/').filter(Boolean)
  const b = path.split('/').filter(Boolean)
  if (a.length !== b.length) return null
  const out: Record<string, string> = {}
  for (let i = 0; i < a.length; i++) {
    if (a[i].startsWith(':')) out[a[i].slice(1)] = decodeURIComponent(b[i])
    else if (a[i] !== b[i]) return null
  }
  return out
}
