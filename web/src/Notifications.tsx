import { useEffect, useState } from 'react'
import { ApiError } from './api.ts'
import { Modal } from './Modal.tsx'
import { disablePush, enablePush, pushState, testPush, type PushState } from './push.ts'
import { errorText, tr } from './tr.ts'

export function NotificationDialog({ onClose }: { onClose: () => void }) {
  const [state, setState] = useState<PushState | null>(null)
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState<{ text: string; error?: boolean } | null>(null)

  const fail = (e: unknown) => {
    if (!(e instanceof ApiError)) console.error(e)
    setMessage({ text: e instanceof ApiError ? errorText(e.code) : tr.push.failed, error: true })
  }
  useEffect(() => void pushState().then(setState, fail), [])

  async function act(action: () => Promise<void>, done?: string) {
    setBusy(true)
    setMessage(null)
    try {
      await action()
      if (done) setMessage({ text: done })
    } catch (e) {
      fail(e)
    }
    await pushState().then(setState, fail)
    setBusy(false)
  }

  return (
    <Modal title={tr.push.title} className="small" onClose={onClose}>
      {state && <p>{tr.push.states[state]}</p>}
      <div className="choices">
        {state === 'off' && (
          <button type="button" className="primary" disabled={busy} onClick={() => void act(enablePush)}>
            {tr.push.enable}
          </button>
        )}
        {state === 'on' && (
          <>
            <button type="button" disabled={busy} onClick={() => void act(testPush, tr.push.sent)}>
              {tr.push.test}
            </button>
            <button type="button" disabled={busy} onClick={() => void act(disablePush)}>
              {tr.push.disable}
            </button>
          </>
        )}
      </div>
      {message && (
        <p className={message.error ? 'late' : 'hint'} role={message.error ? 'alert' : 'status'}>
          {message.text}
        </p>
      )}
      <footer>
        <button type="button" onClick={onClose}>
          {tr.close}
        </button>
      </footer>
    </Modal>
  )
}
