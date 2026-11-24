import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { api } from '@/api/client'
import { ApiError, type ApiUser } from '@/api/types'

/**
 * Who is using the back office.
 *
 *  loading     checking a saved session
 *  signedOut   nobody; `notice` says why if it was not their choice
 *  denied      signed in, but not as an editor or admin
 *  ready       an editor or admin
 *  unreachable the server cannot be reached, so nothing is known yet
 */
export type AuthState =
  | { status: 'loading' }
  | { status: 'signedOut'; notice?: string }
  | { status: 'denied'; user: ApiUser }
  | { status: 'ready'; user: ApiUser }
  | { status: 'unreachable'; message: string }

interface AuthApi {
  state: AuthState
  signIn: (email: string, password: string) => Promise<void>
  signOut: () => Promise<void>
  retry: () => void
}

const AuthContext = createContext<AuthApi | null>(null)

const isStaff = (u: ApiUser) => u.role === 'editor' || u.role === 'admin'

export function AuthProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<AuthState>(() => (api.hasSession ? { status: 'loading' } : { status: 'signedOut' }))
  const [attempt, setAttempt] = useState(0)

  // A saved session is checked with the server before anything is shown: the role in
  // it may have changed, and the token may be long expired.
  useEffect(() => {
    if (!api.hasSession) return
    const ac = new AbortController()
    setState({ status: 'loading' })
    api
      .me(ac.signal)
      .then((user) => {
        if (!ac.signal.aborted) setState(isStaff(user) ? { status: 'ready', user } : { status: 'denied', user })
      })
      .catch((err: unknown) => {
        if (ac.signal.aborted) return
        if (err instanceof ApiError && err.isOffline) setState({ status: 'unreachable', message: err.message })
        else setState({ status: 'signedOut', notice: 'Your session has ended. Sign in again to carry on.' })
      })
    return () => ac.abort()
  }, [attempt])

  // The client ends the session itself when a token can no longer be renewed.
  useEffect(
    () =>
      api.onChange(() => {
        if (!api.hasSession) {
          setState((s) => (s.status === 'ready' ? { status: 'signedOut', notice: 'Your session has ended. Sign in again to carry on.' } : s))
        } else if (api.user) {
          const user = api.user
          setState((s) => (s.status === 'ready' && s.user.id === user.id ? { status: 'ready', user } : s))
        }
      }),
    [],
  )

  const signIn = useCallback(async (email: string, password: string) => {
    const user = await api.signIn(email, password)
    setState(isStaff(user) ? { status: 'ready', user } : { status: 'denied', user })
  }, [])

  const signOut = useCallback(async () => {
    await api.signOut()
    setState({ status: 'signedOut' })
  }, [])

  const retry = useCallback(() => setAttempt((n) => n + 1), [])

  const value = useMemo(() => ({ state, signIn, signOut, retry }), [state, signIn, signOut, retry])
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth(): AuthApi {
  const a = useContext(AuthContext)
  if (!a) throw new Error('useAuth must be used inside <AuthProvider>')
  return a
}

/** The signed-in editor. Only call this below the sign-in gate. */
export function useUser(): ApiUser {
  const { state } = useAuth()
  if (state.status !== 'ready') throw new Error('useUser called when nobody is signed in')
  return state.user
}
