import { useEffect, useState } from 'react'
import { api, type AppRequest, type User } from './api.ts'
import { codeOf } from './fields.tsx'
import { errorText, tr } from './tr.ts'

/** Claude gibi bir uygulama takvime bağlanmak isteyince açılan izin ekranı (/oauth/authorize). */
export function Consent({ user, onSignedOut }: { user: User; onSignedOut: () => void }) {
  const [app, setApp] = useState<AppRequest | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const fail = (e: unknown) => {
    setError(errorText(codeOf(e)))
    setBusy(false)
  }

  useEffect(() => {
    api.appRequest(location.search).then((v) => (v.redirect ? location.replace(v.redirect) : setApp(v)), fail)
  }, [])

  function decide(allow: boolean) {
    setBusy(true)
    setError('')
    api.answerApp(location.search, allow).then((v) => location.replace(v.redirect), fail)
  }

  if (!app && !error) return null
  return (
    <main className="login">
      <h1>{tr.consent.title}</h1>
      {app && (
        <>
          <p>{tr.consent.asks(app.name || app.host)}</p>
          <dl>
            <dt>{tr.consent.app}</dt>
            <dd>{app.local ? tr.consent.local : app.host}</dd>
            <dt>{tr.consent.account}</dt>
            <dd>{user.email}</dd>
          </dl>
          <p className="hint">{tr.consent.warning}</p>
        </>
      )}
      {error && (
        <p className="late" role="alert">
          {error}
        </p>
      )}
      {app && (
        <>
          <button type="button" className="primary" disabled={busy} onClick={() => decide(true)}>
            {tr.consent.allow}
          </button>
          <button type="button" disabled={busy} onClick={() => decide(false)}>
            {tr.consent.deny}
          </button>
          <button type="button" className="quiet" disabled={busy} onClick={() => void api.logout().then(onSignedOut, fail)}>
            {tr.consent.otherAccount}
          </button>
        </>
      )}
    </main>
  )
}
