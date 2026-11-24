import { useState, type FormEvent } from 'react'
import { EyeIcon, EyeSlashIcon, KeyIcon, SignOutIcon } from '@phosphor-icons/react'
import { api } from '@/api/client'
import { ApiError } from '@/api/types'
import { useAuth, useUser } from '@/lib/auth'
import { useDocumentTitle } from '@/lib/hooks'
import { PageHeader } from '@/components/Shell'
import { Button } from '@/components/ui/button'
import { Field, Input } from '@/components/ui/form'
import { useToast } from '@/components/ui/toast'

function Password({
  label,
  value,
  onChange,
  autoComplete,
  error,
  hint,
}: {
  label: string
  value: string
  onChange: (v: string) => void
  autoComplete: string
  error?: string
  hint?: string
}) {
  const [show, setShow] = useState(false)
  return (
    <Field label={label} error={error} hint={hint}>
      {(p) => (
        <div className="relative">
          <Input {...p} type={show ? 'text' : 'password'} value={value} autoComplete={autoComplete} className="pr-11" onChange={(e) => onChange(e.target.value)} />
          <button
            type="button"
            aria-label={show ? `Hide ${label.toLowerCase()}` : `Show ${label.toLowerCase()}`}
            aria-pressed={show}
            onClick={() => setShow((s) => !s)}
            className="absolute right-1 top-1/2 grid size-8 -translate-y-1/2 place-items-center rounded-md text-ink-muted transition-colors hover:bg-white/8 hover:text-ink"
          >
            {show ? <EyeSlashIcon size={18} weight="bold" /> : <EyeIcon size={18} weight="bold" />}
          </button>
        </div>
      )}
    </Field>
  )
}

export function Account() {
  useDocumentTitle('Your account')
  const user = useUser()
  const { signOut } = useAuth()
  const toast = useToast()
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [again, setAgain] = useState('')
  const [busy, setBusy] = useState(false)
  const [errors, setErrors] = useState<Partial<Record<'current' | 'next' | 'again', string>>>({})

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    const found: typeof errors = {}
    if (!current) found.current = 'Enter your current password.'
    if (next.length < 8) found.next = 'Use at least 8 characters.'
    else if (next === current) found.next = 'Choose a password you have not used here.'
    if (again !== next) found.again = 'The two do not match.'
    if (found.current || found.next || found.again) {
      setErrors(found)
      return
    }
    setBusy(true)
    setErrors({})
    try {
      await api.changePassword(current, next)
      setCurrent('')
      setNext('')
      setAgain('')
      toast.success('Your password is changed', 'Every other device that was signed in to your account has been signed out.')
    } catch (err) {
      if (err instanceof ApiError && (err.field === 'current' || err.field === 'next')) setErrors({ [err.field]: err.message })
      else toast.error('That did not save', err instanceof ApiError ? err.message : undefined)
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      <PageHeader title="Your account" />
      <div className="grid max-w-3xl gap-6">
        <section aria-labelledby="h-you" className="rounded-2xl border border-line bg-surface p-5">
          <h2 id="h-you" className="mb-4 text-base font-extrabold text-ink">Who you are</h2>
          <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2.5 text-sm">
            <dt className="text-ink-muted">Name</dt>
            <dd className="font-bold text-ink">{user.displayName}</dd>
            <dt className="text-ink-muted">Email</dt>
            <dd className="text-ink-soft">{user.email}</dd>
            <dt className="text-ink-muted">Role</dt>
            <dd className="capitalize text-ink-soft">{user.role}</dd>
          </dl>
          <p className="mt-4 border-t border-line pt-4 text-[13px] text-ink-muted text-pretty">
            You can write, edit, publish and archive questions, and manage categories. The name above is shown beside the questions you write and change.
          </p>
        </section>

        <section aria-labelledby="h-password" className="rounded-2xl border border-line bg-surface p-5">
          <h2 id="h-password" className="mb-1 text-base font-extrabold text-ink">Change your password</h2>
          <p className="mb-4 text-[13px] text-ink-muted">If you were given a password to start with, change it now. Changing it signs you out everywhere else.</p>
          <form onSubmit={submit} noValidate className="flex max-w-sm flex-col gap-4">
            <Password label="Current password" value={current} onChange={setCurrent} autoComplete="current-password" error={errors.current} />
            <Password
              label="New password"
              value={next}
              onChange={setNext}
              autoComplete="new-password"
              error={errors.next}
              hint="At least 8 characters. A few words strung together is easy to remember and hard to guess."
            />
            <Password label="New password again" value={again} onChange={setAgain} autoComplete="new-password" error={errors.again} />
            <Button type="submit" variant="primary" busy={busy} className="self-start">
              {!busy && <KeyIcon size={16} weight="bold" aria-hidden="true" />}
              Change password
            </Button>
          </form>
        </section>

        <section aria-labelledby="h-out" className="rounded-2xl border border-line bg-surface p-5">
          <h2 id="h-out" className="mb-1 text-base font-extrabold text-ink">Sign out</h2>
          <p className="mb-4 text-[13px] text-ink-muted">On a shared computer, always sign out when you are done.</p>
          <Button onClick={() => void signOut()}>
            <SignOutIcon size={16} weight="bold" aria-hidden="true" />
            Sign out
          </Button>
        </section>
      </div>
    </>
  )
}
