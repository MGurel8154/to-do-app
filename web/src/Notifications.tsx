import { useEffect, useState } from 'react'
import { api, ApiError } from './api.ts'
import { Modal } from './Modal.tsx'
import { disablePush, enablePush, pushState, testPush, type PushState } from './push.ts'
import { errorText, tr } from './tr.ts'
import type { Planner } from './usePlanner.ts'

export function NotificationDialog({ planner, onClose }: { planner: Planner; onClose: () => void }) {
  const [state, setState] = useState<PushState | null>(null)
  const [busy, setBusy] = useState(false)
  const [clearing, setClearing] = useState<number | null>(null) // onay beklenirken etkilenecek öğe sayısı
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

  /** Hatırlatma işlemleri sıraya girer; toplu kaldırma alttaki bildirimden veya Ctrl+Z ile geri alınır. */
  async function ask() {
    setMessage(null)
    try {
      const { items } = await api.remindedItems()
      if (items > 0) setClearing(items)
      else setMessage({ text: tr.reminderSettings.nothing })
    } catch (e) {
      fail(e)
    }
  }
  async function clear() {
    setBusy(true)
    if (await planner.run(() => api.clearReminders(), tr.reminderSettings.cleared)) onClose()
    else setBusy(false)
  }
  async function reset() {
    setBusy(true)
    setMessage(null)
    if (await planner.run(() => api.resetReminders(), null)) setMessage({ text: tr.reminderSettings.resetDone })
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
      <h3>{tr.reminders}</h3>
      <p className="hint">{tr.reminderSettings.note}</p>
      {clearing === null ? (
        <div className="choices">
          <button type="button" disabled={busy} onClick={() => void reset()}>
            {tr.reminderSettings.reset}
          </button>
          <button type="button" className="danger" disabled={busy} onClick={() => void ask()}>
            {tr.reminderSettings.clear}
          </button>
        </div>
      ) : (
        <div className="confirm" role="alert">
          <p>{tr.reminderSettings.clearAsk(clearing)}</p>
          <button type="button" disabled={busy} onClick={() => setClearing(null)}>
            {tr.cancel}
          </button>
          <button type="button" className="danger" disabled={busy} onClick={() => void clear()}>
            {tr.reminderSettings.clearConfirm}
          </button>
        </div>
      )}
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
