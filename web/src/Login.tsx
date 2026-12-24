import { useState } from 'react'
import { api, ApiError, type User } from './api.ts'
import { errorText, tr } from './tr.ts'

export function Login({ onSignedIn }: { onSignedIn: (user: User) => void }) {
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  return (
    <form
      className="login"
      onSubmit={async (e) => {
        e.preventDefault()
        const data = new FormData(e.currentTarget)
        setBusy(true)
        setError('')
        try {
          onSignedIn(await api.login(String(data.get('email')), String(data.get('password'))))
        } catch (err) {
          setError(errorText(err instanceof ApiError ? err.code : 'internal'))
          setBusy(false)
        }
      }}
    >
      <h1>{tr.app}</h1>
      <label className="stack">
        {tr.email}
        <input name="email" type="email" autoComplete="username" required autoFocus />
      </label>
      <label className="stack">
        {tr.password}
        <input name="password" type="password" autoComplete="current-password" required />
      </label>
      {error && (
        <p className="late" role="alert">
          {error}
        </p>
      )}
      <button className="primary" disabled={busy}>
        {tr.signIn}
      </button>
    </form>
  )
}
