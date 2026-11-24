import { AuthProvider, useAuth } from '@/lib/auth'
import { Router, match, useLocation } from '@/lib/router'
import { useDocumentTitle } from '@/lib/hooks'
import { Shell } from '@/components/Shell'
import { ConfirmProvider } from '@/components/ui/confirm'
import { ToastProvider } from '@/components/ui/toast'
import { EmptyState } from '@/components/ui/feedback'
import { Button, LinkButton } from '@/components/ui/button'
import { Account } from '@/pages/Account'
import { Categories } from '@/pages/Categories'
import { Checking, Login, NoAccess, Unreachable } from '@/pages/Login'
import { Overview } from '@/pages/Overview'
import { QuestionEditor } from '@/pages/QuestionEditor'
import { Questions } from '@/pages/Questions'

function NotFound() {
  useDocumentTitle('Not found')
  return (
    <EmptyState title="There is nothing here" action={<LinkButton to="/" variant="primary">Back to the overview</LinkButton>}>
      That address does not match any page in the back office.
    </EmptyState>
  )
}

function Routes() {
  const { path: raw } = useLocation()
  // "/questions/" is "/questions".
  const path = raw.length > 1 ? raw.replace(/\/+$/, '') : raw

  if (path === '/') return <Overview />
  if (path === '/questions') return <Questions />
  if (path === '/questions/new') return <QuestionEditor key="new" />
  const q = match('/questions/:id', path)
  if (q) return <QuestionEditor key={q.id} id={q.id} />
  if (path === '/categories') return <Categories />
  if (path === '/account') return <Account />
  return <NotFound />
}

/** Nothing of the back office is shown to anyone who is not signed in as an editor or admin. */
function Gate() {
  const { state, retry } = useAuth()
  switch (state.status) {
    case 'loading':
      return <Checking />
    case 'unreachable':
      return <Unreachable message={state.message} action={<Button variant="primary" onClick={retry}>Try again</Button>} />
    case 'signedOut':
      return <Login notice={state.notice} />
    case 'denied':
      return <NoAccess name={state.user.displayName} />
    case 'ready':
      return (
        <Shell>
          <Routes />
        </Shell>
      )
  }
}

export default function App() {
  return (
    <Router>
      <AuthProvider>
        <ToastProvider>
          <ConfirmProvider>
            <Gate />
          </ConfirmProvider>
        </ToastProvider>
      </AuthProvider>
    </Router>
  )
}
