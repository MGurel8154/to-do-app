import { useEffect, useState, type FormEvent } from 'react'
import { api, type AccessKey, type Connection, type Invite } from './api.ts'
import { codeOf, Field, Secret } from './fields.tsx'
import { Icon } from './Icon.tsx'
import { Modal } from './Modal.tsx'
import { formatDay, toDay } from './time.ts'
import { errorText, tr } from './tr.ts'

const day = (local: string) => formatDay(toDay(local), tr.locale, { day: 'numeric', month: 'long' })

export function InviteDialog({ onClose }: { onClose: () => void }) {
  const [code, setCode] = useState('')
  const [invites, setInvites] = useState<Invite[]>([])
  const [error, setError] = useState('')
  const load = () => api.invites().then(setInvites, (e: unknown) => setError(errorText(codeOf(e))))
  useEffect(() => void load(), [])

  async function act(action: () => Promise<void>) {
    setError('')
    try {
      await action()
    } catch (e) {
      setError(errorText(codeOf(e)))
    }
    await load()
  }

  return (
    <Modal title={tr.invites.title} className="small trash" onClose={onClose}>
      <p>{tr.invites.note}</p>
      {code ? (
        <>
          <Secret key={code} label={tr.invite} value={code} copy={`${location.origin}/#davet=${code}`} copyLabel={tr.invites.copyLink} />
          <p className="hint">{tr.invites.once}</p>
        </>
      ) : (
        <button type="button" className="primary" onClick={() => void act(async () => setCode((await api.createInvite()).code))}>
          <Icon name="plus" size={16} />
          {tr.invites.create}
        </button>
      )}
      {error && (
        <p className="late" role="alert">
          {error}
        </p>
      )}
      {invites.length > 0 && <h3>{tr.invites.pending}</h3>}
      <ul>
        {invites.map((v) => (
          <li key={v.id}>
            <div>
              <strong>{tr.invites.created(day(v.createdAt))}</strong>
              <small>{tr.invites.expires(day(v.expiresAt))}</small>
            </div>
            <button
              type="button"
              className="danger"
              onClick={() =>
                void act(async () => {
                  await api.deleteInvite(v.id)
                  if (v === invites[0]) setCode('')
                })
              }
            >
              {tr.cancelInvite}
            </button>
          </li>
        ))}
      </ul>
    </Modal>
  )
}

export function AccountDialog({ onClose, onDeleted }: { onClose: () => void; onDeleted: () => void }) {
  return (
    <Modal title={tr.accountSettings.title} className="small account trash" onClose={onClose}>
      <PasswordForm />
      <ConnectionList />
      <KeyForm />
      <DeleteForm onDeleted={onDeleted} />
    </Modal>
  )
}

function PasswordForm() {
  const [problem, setProblem] = useState<{ field: string; text: string } | null>(null)
  const [done, setDone] = useState(false)
  const [busy, setBusy] = useState(false)
  const errorOf = (field: string) => (problem?.field === field ? problem.text : undefined)

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = e.currentTarget
    const data = new FormData(form)
    setDone(false)
    if (data.get('next') !== data.get('repeat')) return setProblem({ field: 'repeat', text: tr.passwordsDiffer })
    setProblem(null)
    setBusy(true)
    try {
      await api.changePassword(String(data.get('current')), String(data.get('next')))
      form.reset()
      setDone(true)
    } catch (error) {
      const code = codeOf(error)
      setProblem({ field: code === 'weak_password' ? 'next' : 'current', text: errorText(code) })
    }
    setBusy(false)
  }

  return (
    <details>
      <summary>{tr.accountSettings.password}</summary>
      <form onSubmit={(e) => void submit(e)}>
        <Field label={tr.accountSettings.current} name="current" type="password" autoComplete="current-password" error={errorOf('current')} required />
        <Field label={tr.accountSettings.next} name="next" type="password" autoComplete="new-password" minLength={6} hint={tr.passwordHint} error={errorOf('next')} required />
        <Field label={tr.passwordRepeat} name="repeat" type="password" autoComplete="new-password" error={errorOf('repeat')} required />
        <p className="hint" role="status">
          {done ? tr.accountSettings.changed : tr.accountSettings.passwordNote}
        </p>
        <button className="primary" disabled={busy}>
          {tr.accountSettings.password}
        </button>
      </form>
    </details>
  )
}

function ConnectionList() {
  const [apps, setApps] = useState<Connection[]>([])
  const [error, setError] = useState('')
  const load = () => api.connections().then(setApps, (e: unknown) => setError(errorText(codeOf(e))))
  useEffect(() => void load(), [])

  return (
    <details onToggle={() => void load()}>
      <summary>{tr.accountSettings.apps}</summary>
      <p className="hint">{tr.accountSettings.appsNote}</p>
      <Secret label={tr.accountSettings.appsAddress} value={`${location.origin}/mcp`} />
      {error && (
        <p className="late" role="alert">
          {error}
        </p>
      )}
      <ul>
        {apps.map((c) => (
          <li key={c.id}>
            <div>
              <strong>{c.name || c.host}</strong>
              <small>
                {c.host} · {c.usedAt ? tr.accountSettings.keyUsed(day(c.usedAt)) : tr.accountSettings.keyUnused}
              </small>
            </div>
            <button
              type="button"
              className="danger"
              aria-label={`${c.name || c.host}: ${tr.accountSettings.appRevoke}`}
              onClick={() => {
                setError('')
                void api.disconnect(c.id).then(load, (e: unknown) => setError(errorText(codeOf(e))))
              }}
            >
              {tr.accountSettings.appRevoke}
            </button>
          </li>
        ))}
      </ul>
    </details>
  )
}

function KeyForm() {
  const [keys, setKeys] = useState<AccessKey[]>([])
  const [fresh, setFresh] = useState('')
  const [error, setError] = useState('')
  const load = () => api.keys().then(setKeys, (e: unknown) => setError(errorText(codeOf(e))))
  useEffect(() => void load(), [])

  async function act(action: () => Promise<void>) {
    setError('')
    try {
      await action()
    } catch (e) {
      setError(errorText(codeOf(e)))
    }
    await load()
  }

  return (
    <details onToggle={() => void load()}>
      <summary>{tr.accountSettings.keys}</summary>
      <form
        onSubmit={(e) => {
          e.preventDefault()
          const form = e.currentTarget
          void act(async () => {
            setFresh((await api.createKey(String(new FormData(form).get('name')))).key)
            form.reset()
          })
        }}
      >
        <p className="hint">{tr.accountSettings.keysNote}</p>
        <Field label={tr.accountSettings.keyName} name="name" hint={tr.accountSettings.keyExample} error={error} maxLength={50} autoComplete="off" required />
        <button className="primary">{tr.accountSettings.keyCreate}</button>
      </form>
      {fresh && (
        <>
          <Secret key={fresh} label={tr.accountSettings.keys} value={fresh} />
          <p className="hint">{tr.accountSettings.keyOnce}</p>
        </>
      )}
      <ul>
        {keys.map((k) => (
          <li key={k.id}>
            <div>
              <strong>{k.name}</strong>
              <small>{k.usedAt ? tr.accountSettings.keyUsed(day(k.usedAt)) : tr.accountSettings.keyUnused}</small>
            </div>
            <button
              type="button"
              className="danger"
              aria-label={`${k.name}: ${tr.accountSettings.keyRevoke}`}
              onClick={() =>
                void act(async () => {
                  await api.deleteKey(k.id)
                  setFresh('')
                })
              }
            >
              {tr.accountSettings.keyRevoke}
            </button>
          </li>
        ))}
      </ul>
    </details>
  )
}

function DeleteForm({ onDeleted }: { onDeleted: () => void }) {
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  return (
    <details>
      <summary>{tr.accountSettings.remove}</summary>
      <form
        onSubmit={async (e) => {
          e.preventDefault()
          const password = String(new FormData(e.currentTarget).get('password'))
          setBusy(true)
          setError('')
          try {
            await api.deleteAccount(password)
            onDeleted()
          } catch (err) {
            setError(errorText(codeOf(err)))
            setBusy(false)
          }
        }}
      >
        <p>{tr.accountSettings.removeNote}</p>
        <Field label={tr.accountSettings.current} name="password" type="password" autoComplete="current-password" error={error} required />
        <button className="danger" disabled={busy}>
          {tr.accountSettings.removeConfirm}
        </button>
      </form>
    </details>
  )
}
