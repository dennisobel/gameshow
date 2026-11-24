import { useState, type FormEvent, type ReactNode } from 'react'
import { EyeIcon, EyeSlashIcon, LockKeyIcon, ShieldWarningIcon, SignOutIcon } from '@phosphor-icons/react'
import { ApiError } from '@/api/types'
import { useAuth } from '@/lib/auth'
import { useDocumentTitle } from '@/lib/hooks'
import { Brand } from '@/components/Shell'
import { Button } from '@/components/ui/button'
import { Field, Input } from '@/components/ui/form'
import { Callout, Spinner } from '@/components/ui/feedback'

/** Signing in over plain http sends the password where anyone on the way can read it. A
 *  page served from this machine is the one exception: nothing leaves it. */
function isInsecure() {
  const h = window.location.hostname
  const local = h === 'localhost' || h === '127.0.0.1' || h === '[::1]' || h.endsWith('.localhost')
  return window.location.protocol === 'http:' && !local
}

function Stage({ children }: { children: ReactNode }) {
  return (
    <main className="relative grid min-h-dvh place-items-center overflow-hidden px-4 py-10">
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-0 bg-[radial-gradient(60rem_40rem_at_50%_-10%,color-mix(in_oklab,var(--color-host-deep)_45%,transparent),transparent_70%)]"
      />
      <div className="relative w-full max-w-sm">{children}</div>
    </main>
  )
}

export function Login({ notice }: { notice?: string }) {
  useDocumentTitle('Sign in')
  const { signIn } = useAuth()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [show, setShow] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (!email.trim() || !password) {
      setError('Enter your email and password.')
      return
    }
    setBusy(true)
    setError(null)
    try {
      await signIn(email.trim(), password)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'Something went wrong. Try again.')
      setBusy(false)
    }
  }

  return (
    <Stage>
      <Brand className="mb-8 justify-center" />
      <div className="rounded-2xl border border-line-strong bg-surface p-6 shadow-[0_30px_80px_-30px_rgba(0,0,0,0.9)]">
        <h1 className="text-xl font-extrabold text-ink">Sign in</h1>
        <p className="mt-1 text-sm text-ink-muted">For the people who write the questions.</p>

        {notice && !error && (
          <Callout tone="info" className="mt-4">
            {notice}
          </Callout>
        )}
        {isInsecure() && (
          <Callout tone="warning" icon={<ShieldWarningIcon size={20} weight="fill" className="text-warning" aria-hidden="true" />} title="This connection is not encrypted" className="mt-4">
            Anyone on the network between you and the server could read your password. Ask whoever runs the server to put the back office behind HTTPS.
          </Callout>
        )}

        <form onSubmit={submit} noValidate className="mt-5 flex flex-col gap-4">
          <Field label="Email">
            {(p) => (
              <Input
                {...p}
                type="email"
                value={email}
                autoComplete="username"
                inputMode="email"
                autoFocus
                spellCheck={false}
                onChange={(e) => setEmail(e.target.value)}
              />
            )}
          </Field>
          <Field label="Password" error={error ?? undefined}>
            {(p) => (
              <div className="relative">
                <Input
                  {...p}
                  type={show ? 'text' : 'password'}
                  value={password}
                  autoComplete="current-password"
                  className="pr-11"
                  onChange={(e) => setPassword(e.target.value)}
                />
                <button
                  type="button"
                  aria-label={show ? 'Hide the password' : 'Show the password'}
                  aria-pressed={show}
                  onClick={() => setShow((s) => !s)}
                  className="absolute right-1 top-1/2 grid size-8 -translate-y-1/2 place-items-center rounded-md text-ink-muted transition-colors hover:bg-white/8 hover:text-ink"
                >
                  {show ? <EyeSlashIcon size={18} weight="bold" /> : <EyeIcon size={18} weight="bold" />}
                </button>
              </div>
            )}
          </Field>
          <Button type="submit" variant="primary" size="lg" busy={busy} className="mt-1 w-full">
            {!busy && <LockKeyIcon size={18} weight="bold" aria-hidden="true" />}
            {busy ? 'Signing in' : 'Sign in'}
          </Button>
        </form>
      </div>
      <p className="mt-5 text-center text-[13px] text-ink-muted">
        No account yet? Whoever runs the server can make one for you.
      </p>
    </Stage>
  )
}

/** Signed in, but not as someone who writes questions. */
export function NoAccess({ name }: { name: string }) {
  useDocumentTitle('No access')
  const { signOut } = useAuth()
  return (
    <Stage>
      <Brand className="mb-8 justify-center" />
      <div className="rounded-2xl border border-line-strong bg-surface p-6 text-center">
        <h1 className="text-xl font-extrabold text-ink">This account cannot use the back office</h1>
        <p className="mt-2 text-sm text-ink-muted text-pretty">
          You are signed in as <strong className="text-ink">{name}</strong>, which is a player account. Ask whoever runs the server to make you an editor.
        </p>
        <Button className="mt-5" onClick={() => void signOut()}>
          <SignOutIcon size={18} weight="bold" aria-hidden="true" />
          Sign out
        </Button>
      </div>
    </Stage>
  )
}

/** The server did not answer, so nobody can be told apart from a stranger yet. */
export function Unreachable({ message, action }: { message: string; action: ReactNode }) {
  useDocumentTitle('Cannot reach the server')
  return (
    <Stage>
      <Brand className="mb-8 justify-center" />
      <div role="alert" className="rounded-2xl border border-line-strong bg-surface p-6 text-center">
        <h1 className="text-xl font-extrabold text-ink">Cannot reach the server</h1>
        <p className="mt-2 text-sm text-ink-muted text-pretty">{message}</p>
        <div className="mt-5">{action}</div>
      </div>
    </Stage>
  )
}

export function Checking() {
  return (
    <Stage>
      <div className="flex justify-center">
        <Spinner label="Checking your session" />
      </div>
    </Stage>
  )
}
