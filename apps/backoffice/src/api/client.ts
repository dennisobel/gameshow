import {
  ApiError,
  type AdminCategory,
  type ApiUser,
  type BulkChange,
  type BulkResult,
  type CategoryChange,
  type EditorQuestion,
  type Overview,
  type Problem,
  type QuestionBody,
  type QuestionPage,
  type QuestionQuery,
  type RegionCount,
  type Session,
  type SimilarQuestion,
} from './types'

// Same origin, always. In Docker nginx serves this app under /admin/ and proxies /v1 to
// the API; in development Vite does the same. There is no API address to configure.

// The game keeps its session under another key. They share an origin, so one shared key
// would let signing in here sign a player out of the game (and the other way round).
const STORAGE_KEY = 'otb-backoffice-session-v1'

interface StoredSession {
  user: ApiUser
  accessToken: string
  expiresAt: string
  refreshToken: string
}

function loadStored(): StoredSession | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    return raw ? (JSON.parse(raw) as StoredSession) : null
  } catch {
    return null
  }
}

function saveStored(session: StoredSession | null) {
  try {
    if (session) localStorage.setItem(STORAGE_KEY, JSON.stringify(session))
    else localStorage.removeItem(STORAGE_KEY)
  } catch {
    /* private mode, or storage disabled: the session lasts until the tab closes */
  }
}

function safeParse(text: string): unknown {
  try {
    return JSON.parse(text)
  } catch {
    return null
  }
}

type Listener = () => void

interface RequestOptions {
  auth?: boolean
  retry?: boolean
  signal?: AbortSignal
}

/**
 * Typed client for the back office API.
 *
 * Owns the access token and renews it transparently, one renewal at a time: the server
 * treats a refresh token presented twice as a stolen one and ends the whole session.
 */
class ApiClient {
  private session: StoredSession | null = loadStored()
  private refreshing: Promise<boolean> | null = null
  private listeners = new Set<Listener>()

  get user(): ApiUser | null {
    return this.session?.user ?? null
  }

  get hasSession() {
    return this.session !== null
  }

  /** Told whenever the session appears, changes or ends. */
  onChange(fn: Listener) {
    this.listeners.add(fn)
    return () => {
      this.listeners.delete(fn)
    }
  }

  private setSession(session: StoredSession | null) {
    this.session = session
    saveStored(session)
    this.listeners.forEach((l) => l())
  }

  // ------------------------------------------------------------- transport

  private async request<T>(method: string, path: string, body?: unknown, opts: RequestOptions = {}): Promise<T> {
    const { auth = true, retry = true, signal } = opts
    const headers: Record<string, string> = {}
    if (body !== undefined) headers['Content-Type'] = 'application/json'
    if (auth && this.session) headers.Authorization = `Bearer ${this.session.accessToken}`

    let response: Response
    try {
      response = await fetch(path, {
        method,
        headers,
        credentials: 'include',
        body: body === undefined ? undefined : JSON.stringify(body),
        signal,
      })
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') throw err
      throw new ApiError(0, 'offline', 'Could not reach the server. Check your connection and try again.')
    }

    if (response.status === 401 && auth && retry && this.session) {
      if (await this.refresh()) return this.request<T>(method, path, body, { auth, retry: false, signal })
      this.setSession(null)
    }
    if (response.status === 204) return undefined as T

    const text = await response.text()
    const payload = text ? safeParse(text) : null
    if (!response.ok) {
      const e = (payload ?? {}) as {
        error?: string
        message?: string
        field?: string
        problems?: Problem[]
        existingId?: string
      }
      throw new ApiError(
        response.status,
        e.error ?? 'error',
        e.message ?? `Something went wrong (${response.status}).`,
        e.field,
        e.problems ?? [],
        e.existingId,
      )
    }
    return payload as T
  }

  private refresh(): Promise<boolean> {
    if (!this.refreshing) {
      this.refreshing = (async () => {
        try {
          const session = await this.request<Session>(
            'POST',
            '/v1/auth/refresh',
            { refreshToken: this.session?.refreshToken ?? '' },
            { auth: false, retry: false },
          )
          this.setSession(session)
          return true
        } catch {
          return false
        } finally {
          this.refreshing = null
        }
      })()
    }
    return this.refreshing
  }

  // ------------------------------------------------------------------ session

  async signIn(email: string, password: string): Promise<ApiUser> {
    const session = await this.request<Session>('POST', '/v1/auth/login', { email, password }, { auth: false })
    this.setSession(session)
    return session.user
  }

  /** Confirms the stored session still works and says who it is. */
  async me(signal?: AbortSignal): Promise<ApiUser> {
    const user = await this.request<ApiUser>('GET', '/v1/me', undefined, { signal })
    if (this.session) this.setSession({ ...this.session, user })
    return user
  }

  async signOut() {
    try {
      await this.request<void>('POST', '/v1/auth/logout', { refreshToken: this.session?.refreshToken ?? '' })
    } catch {
      /* signing out here is what matters */
    }
    this.setSession(null)
  }

  /** Changes the password. The server ends every session and hands back a new one for this device. */
  async changePassword(current: string, next: string) {
    const session = await this.request<Session>('POST', '/v1/me/password', { current, next })
    this.setSession(session)
    return session.user
  }

  // ----------------------------------------------------------------- overview

  overview(signal?: AbortSignal) {
    return this.request<Overview>('GET', '/v1/admin/overview', undefined, { signal })
  }

  async regions(signal?: AbortSignal) {
    const { regions } = await this.request<{ regions: RegionCount[] }>('GET', '/v1/admin/regions', undefined, { signal })
    return regions
  }

  // ---------------------------------------------------------------- questions

  questions(q: QuestionQuery, signal?: AbortSignal) {
    const p = new URLSearchParams()
    if (q.status?.length) p.set('status', q.status.join(','))
    for (const k of ['category', 'region', 'source', 'usage', 'q', 'sort', 'order'] as const) {
      const v = q[k]
      if (v) p.set(k, v)
    }
    if (q.limit) p.set('limit', String(q.limit))
    if (q.offset) p.set('offset', String(q.offset))
    const qs = p.toString()
    return this.request<QuestionPage>('GET', `/v1/admin/questions${qs ? `?${qs}` : ''}`, undefined, { signal })
  }

  question(id: string, signal?: AbortSignal) {
    return this.request<EditorQuestion>('GET', `/v1/admin/questions/${encodeURIComponent(id)}`, undefined, { signal })
  }

  createQuestion(body: QuestionBody) {
    return this.request<EditorQuestion>('POST', '/v1/admin/questions', body)
  }

  saveQuestion(id: string, body: QuestionBody) {
    return this.request<EditorQuestion>('PUT', `/v1/admin/questions/${encodeURIComponent(id)}`, body)
  }

  async similar(prompt: string, excludeId: string | undefined, signal?: AbortSignal) {
    const p = new URLSearchParams({ prompt })
    if (excludeId) p.set('exclude', excludeId)
    const { similar } = await this.request<{ similar: SimilarQuestion[] }>(
      'GET',
      `/v1/admin/questions/similar?${p}`,
      undefined,
      { signal },
    )
    return similar
  }

  bulk(ids: string[], change: BulkChange) {
    return this.request<BulkResult>('POST', '/v1/admin/questions/bulk', { ids, ...change })
  }

  // --------------------------------------------------------------- categories

  async categories(signal?: AbortSignal) {
    const { categories } = await this.request<{ categories: AdminCategory[] }>(
      'GET',
      '/v1/admin/categories',
      undefined,
      { signal },
    )
    return categories
  }

  createCategory(body: { name: string; tagline: string; accent: string }) {
    return this.request<AdminCategory>('POST', '/v1/admin/categories', body)
  }

  updateCategory(slug: string, change: CategoryChange) {
    return this.request<AdminCategory>('PATCH', `/v1/admin/categories/${encodeURIComponent(slug)}`, change)
  }

  async reorderCategories(slugs: string[]) {
    const { categories } = await this.request<{ categories: AdminCategory[] }>('PUT', '/v1/admin/categories/order', { slugs })
    return categories
  }
}

export const api = new ApiClient()
export { ApiError }
