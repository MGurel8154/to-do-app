import { useState } from 'react'
import { api, type User } from './api.ts'
import { codeOf, Field } from './fields.tsx'
import { errorText, tr } from './tr.ts'

const MIN_PASSWORD = 6
type Problem = { field: 'email' | 'password' | 'repeat' | 'invite' | null; text: string }

/** Sunucunun hatası, düzeltilmesi gereken kutunun altında çıkar. */
const fieldOf: Record<string, Problem['field']> = {
  invalid_email: 'email',
  email_taken: 'email',
  weak_password: 'password',
  bad_invite: 'invite',
}

export function Login({ onSignedIn }: { onSignedIn: (user: User) => void }) {
  // Davet bağlantısındaki kod adresin # kısmındadır; tarayıcı onu sunucuya göndermez.
  const [invite] = useState(() => new URLSearchParams(location.hash.slice(1)).get('davet') ?? '')
  const [joining, setJoining] = useState(invite !== '')
  const [problem, setProblem] = useState<Problem | null>(null)
  const [busy, setBusy] = useState(false)
  const errorOf = (field: Problem['field']) => (problem?.field === field ? problem.text : undefined)

  async function submit(form: HTMLFormElement) {
    const data = new FormData(form)
    const value = (name: string) => String(data.get(name) ?? '')
    if (joining && value('password') !== value('repeat')) return setProblem({ field: 'repeat', text: tr.passwordsDiffer })
    setBusy(true)
    setProblem(null)
    try {
      const user = joining ? await api.register(value('email').trim(), value('password'), value('invite')) : await api.login(value('email'), value('password'))
      if (location.hash) history.replaceState(null, '', '/')
      onSignedIn(user)
    } catch (e) {
      const code = codeOf(e)
      setProblem({ field: fieldOf[code] ?? null, text: errorText(code) })
      setBusy(false)
    }
  }

  return (
    <form
      className="login"
      onSubmit={(e) => {
        e.preventDefault()
        void submit(e.currentTarget)
      }}
    >
      <h1>{joining ? tr.signUp : tr.app}</h1>
      {joining && <Field label={tr.invite} name="invite" defaultValue={invite} hint={tr.inviteHint} error={errorOf('invite')} autoComplete="off" autoCapitalize="characters" spellCheck={false} maxLength={40} required autoFocus={!invite} />}
      <Field label={tr.email} name="email" type="email" autoComplete="username" error={errorOf('email')} required autoFocus={!joining || invite !== ''} />
      <Field
        key={joining ? 'new' : 'current'}
        label={tr.password}
        name="password"
        type="password"
        autoComplete={joining ? 'new-password' : 'current-password'}
        minLength={joining ? MIN_PASSWORD : undefined}
        hint={joining ? tr.passwordHint : undefined}
        error={errorOf('password')}
        required
      />
      {joining && <Field label={tr.passwordRepeat} name="repeat" type="password" autoComplete="new-password" error={errorOf('repeat')} required />}
      {problem?.field === null && (
        <p className="late" role="alert">
          {problem.text}
        </p>
      )}
      <button className="primary" disabled={busy}>
        {joining ? tr.signUp : tr.signIn}
      </button>
      <button
        type="button"
        disabled={busy}
        onClick={() => {
          setJoining(!joining)
          setProblem(null)
        }}
      >
        {joining ? tr.haveAccount : tr.signUp}
      </button>
    </form>
  )
}
