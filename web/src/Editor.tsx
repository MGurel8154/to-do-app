import { useState } from 'react'
import type { Category, Entry, Recurrence, Reminder } from './api.ts'
import { toDraft, type Draft } from './draft.ts'
import { Modal } from './Modal.tsx'
import { DAY, toDay, weekday } from './time.ts'
import { tr } from './tr.ts'
import { addTime, durationUntil } from './when.ts'
import { DateInput, TimeInput } from './WhenInput.tsx'

type Props = {
  entry: Entry
  isNew: boolean
  categories: Category[]
  onSave: (draft: Draft) => Promise<boolean>
  onDelete: () => void
  onToggleSubtask: (id: string, done: boolean) => void
  onManageCategories: () => void
  onClose: () => void
}

const number = (text: string) => Math.max(0, Math.floor(Number(text) || 0))

export function Editor(props: Props) {
  const { entry, isNew } = props
  const [draft, setDraft] = useState(() => toDraft(entry))
  const [busy, setBusy] = useState(false)
  const set = (changes: Partial<Draft>) => setDraft((d) => ({ ...d, ...changes }))
  const setSubtask = (index: number, changes: Partial<Entry['subtasks'][number]>) =>
    set({ subtasks: draft.subtasks.map((s, i) => (i === index ? { ...s, ...changes } : s)) })
  const setReminder = (index: number, changes: Partial<Reminder>) =>
    set({ reminders: draft.reminders.map((r, i) => (i === index ? { ...r, ...changes } : r)) })

  const repeats = draft.recurrence !== null && draft.date !== ''
  const rule = draft.recurrence
  const setRule = (changes: Partial<Recurrence>) => set({ recurrence: { ...rule!, ...changes } })
  const ruleDays = rule?.weekdays?.length ? rule.weekdays : draft.date ? [weekday(toDay(draft.date))] : []

  async function save() {
    setBusy(true)
    if (!(await props.onSave(draft))) setBusy(false)
  }

  return (
    <Modal title={isNew ? tr.newItem : tr.editItem} className="editor" onClose={props.onClose}>
      <form
        onSubmit={(e) => {
          e.preventDefault()
          void save()
        }}
      >
        <input
          className="title-input"
          value={draft.title}
          onChange={(e) => set({ title: e.target.value })}
          placeholder={tr.title}
          aria-label={tr.title}
          maxLength={500}
          required
          data-autofocus={isNew || undefined}
        />
        <div className="segmented" style={{ ['--at' as string]: (['task', 'event'] as string[]).indexOf(draft.kind), ['--count' as string]: 2 }}>
          {(['task', 'event'] as const).map((kind) => (
            <label key={kind}>
              <input type="radio" name="kind" checked={draft.kind === kind} onChange={() => set({ kind })} />
              <span>{tr[kind]}</span>
            </label>
          ))}
        </div>

        <fieldset>
          <legend>{tr.plan}</legend>
          <div className="row">
            <DateInput aria-label={tr.date} value={draft.date} required={draft.kind === 'event'} onChange={(date) => set({ date, time: draft.time || (draft.allDay ? '' : '09:00') })} />
            {draft.date && !draft.allDay && (
              <div className="span">
                <TimeInput aria-label={tr.startTime} value={draft.time} required onChange={(time) => set({ time })} />
                <span>–</span>
                <TimeInput
                  aria-label={tr.endTime}
                  value={draft.time && addTime(draft.time, draft.duration)}
                  required
                  onChange={(end) => end && draft.time && set({ duration: durationUntil(draft.time, end, draft.duration) })}
                />
                {draft.time && addTime(draft.time, draft.duration) <= draft.time && <span className="hint">{tr.nextDay}</span>}
              </div>
            )}
            {draft.date && (
              <label className="inline">
                <input
                  type="checkbox"
                  checked={draft.allDay}
                  onChange={(e) => set({ allDay: e.target.checked, duration: e.target.checked ? DAY : 60, time: draft.time || '09:00' })}
                />
                {tr.allDay}
              </label>
            )}
            {draft.date && draft.kind === 'task' && (
              <button type="button" className="link" onClick={() => set({ date: '', time: '', allDay: false, duration: draft.allDay ? 60 : draft.duration })}>
                {tr.clear}
              </button>
            )}
          </div>
          <div className="row">
            <label className="inline">
              {draft.allDay ? tr.dayCount : tr.minutes}
              <input
                type="number"
                min={draft.allDay ? 1 : 5}
                value={(draft.allDay ? draft.duration / DAY : draft.duration) || ''}
                required
                onChange={(e) => set({ duration: number(e.target.value) * (draft.allDay ? DAY : 1) })}
              />
            </label>
          </div>
        </fieldset>

        {draft.date && (
          <fieldset>
            <legend>{tr.repeat}</legend>
            <div className="row">
              <select
                aria-label={tr.repeat}
                value={rule?.freq ?? 'none'}
                onChange={(e) => {
                  const freq = e.target.value as Recurrence['freq'] | 'none'
                  set({ recurrence: freq === 'none' ? null : { interval: 1, weekdays: null, until: '', count: 0, ...rule, freq } })
                }}
              >
                {Object.entries(tr.repeats).map(([value, label]) => (
                  <option key={value} value={value}>
                    {label}
                  </option>
                ))}
              </select>
              {rule && (
                <label className="inline">
                  <input type="number" min={1} max={999} aria-label={tr.every} value={rule.interval || ''} required onChange={(e) => setRule({ interval: number(e.target.value) })} />
                  {tr.units[rule.freq]}
                </label>
              )}
            </div>
            {rule?.freq === 'weekly' && (
              <div className="row weekdays">
                {tr.days.map((name, i) => (
                  <label key={name}>
                    <input
                      type="checkbox"
                      checked={ruleDays.includes(i)}
                      onChange={(e) => {
                        const next = e.target.checked ? [...ruleDays, i] : ruleDays.filter((d) => d !== i)
                        if (next.length > 0) setRule({ weekdays: next })
                      }}
                    />
                    <span>{name}</span>
                  </label>
                ))}
              </div>
            )}
            {rule && (
              <div className="row">
                <select
                  aria-label={tr.ends}
                  value={rule.until ? 'until' : rule.count ? 'count' : 'never'}
                  onChange={(e) =>
                    setRule({ until: e.target.value === 'until' ? draft.date : '', count: e.target.value === 'count' ? 10 : 0 })
                  }
                >
                  <option value="never">{tr.endNever}</option>
                  <option value="until">{tr.endUntil}</option>
                  <option value="count">{tr.endCount}</option>
                </select>
                {rule.until && (
                  <DateInput aria-label={tr.endUntil} value={rule.until} required onChange={(until) => until && setRule({ until })} />
                )}
                {rule.count > 0 && (
                  <input type="number" min={1} aria-label={tr.endCount} value={rule.count} onChange={(e) => setRule({ count: Math.max(1, number(e.target.value)) })} />
                )}
              </div>
            )}
          </fieldset>
        )}

        {draft.kind === 'task' && !repeats && (
          <fieldset>
            <legend>{tr.deadline}</legend>
            <div className="row">
              <DateInput aria-label={`${tr.deadline}: ${tr.date}`} value={draft.deadlineDate} onChange={(deadlineDate) => set({ deadlineDate })} />
              {draft.deadlineDate && (
                <>
                  <TimeInput aria-label={`${tr.deadline}: ${tr.timeOptional}`} title={tr.timeOptional} value={draft.deadlineTime} onChange={(deadlineTime) => set({ deadlineTime })} />
                  <button type="button" className="link" onClick={() => set({ deadlineDate: '', deadlineTime: '' })}>
                    {tr.clear}
                  </button>
                </>
              )}
            </div>
          </fieldset>
        )}

        <div className="pair">
          <label>
            {tr.priority}
            <select aria-label={tr.priority} value={draft.priority} onChange={(e) => set({ priority: Number(e.target.value) })}>
              {tr.priorities.map((name, i) => (
                <option key={name} value={i}>
                  {name}
                </option>
              ))}
            </select>
          </label>
          <label>
            {tr.category}
            <select
              aria-label={tr.category}
              value={props.categories.some((c) => c.id === draft.categoryId) ? draft.categoryId : ''}
              onChange={(e) => set({ categoryId: e.target.value })}
            >
              <option value="">{tr.noCategory}</option>
              {props.categories.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </select>
          </label>
          <button type="button" className="link" onClick={props.onManageCategories}>
            {tr.manage}
          </button>
        </div>

        <fieldset>
          <legend>{tr.subtasks}</legend>
          {draft.subtasks.map((s, i) => (
            <div className="row subtask" key={s.id || `new-${i}`}>
              <input
                type="checkbox"
                aria-label={s.title}
                checked={s.done}
                disabled={!s.id}
                onChange={(e) => {
                  setSubtask(i, { done: e.target.checked })
                  props.onToggleSubtask(s.id, e.target.checked)
                }}
              />
              <input value={s.title} maxLength={500} aria-label={tr.subtasks} autoFocus={!s.id} onChange={(e) => setSubtask(i, { title: e.target.value })} />
              <button type="button" className="link" aria-label={tr.removeNamed(s.title)} onClick={() => set({ subtasks: draft.subtasks.filter((_, n) => n !== i) })}>
                {tr.remove}
              </button>
            </div>
          ))}
          <button type="button" className="link" onClick={() => set({ subtasks: [...draft.subtasks, { id: '', title: '', done: false }] })}>
            {tr.subtaskAdd}
          </button>
        </fieldset>

        <label className="stack">
          {tr.note}
          <textarea rows={3} value={draft.note} onChange={(e) => set({ note: e.target.value })} />
        </label>

        <details>
          <summary>
            {tr.reminders} ({draft.reminders.length})
          </summary>
          {draft.reminders.map((r, i) => {
            const unit = [1440, 60, 1].find((u) => r.minutes > 0 && r.minutes % u === 0) ?? 1
            return (
              <div className="row" key={i}>
                {r.anchor === 'at' ? (
                  <>
                    <DateInput aria-label={`${tr.atMoment}: ${tr.date}`} value={r.at.slice(0, 10)} required onChange={(date) => setReminder(i, { at: date && `${date}T${r.at.slice(11) || '09:00'}` })} />
                    {r.at && (
                      <TimeInput aria-label={`${tr.atMoment}: ${tr.time}`} value={r.at.slice(11)} required onChange={(time) => time && setReminder(i, { at: `${r.at.slice(0, 10)}T${time}` })} />
                    )}
                  </>
                ) : (
                  <>
                    <input type="number" min={0} aria-label={tr.reminders} value={r.minutes / unit} onChange={(e) => setReminder(i, { minutes: number(e.target.value) * unit })} />
                    <select aria-label={tr.minutes} value={unit} onChange={(e) => setReminder(i, { minutes: (r.minutes / unit) * Number(e.target.value) })}>
                      {[1, 60, 1440].map((u) => (
                        <option key={u} value={u}>
                          {tr.timeUnits[u]}
                        </option>
                      ))}
                    </select>
                  </>
                )}
                <select
                  aria-label={tr.reminders}
                  value={r.anchor}
                  onChange={(e) => setReminder(i, { anchor: e.target.value as Reminder['anchor'], at: '', minutes: r.minutes || 60 })}
                >
                  <option value="start">{tr.beforeStart}</option>
                  <option value="deadline">{tr.beforeDeadline}</option>
                  <option value="at">{tr.atMoment}</option>
                </select>
                <button type="button" className="link" onClick={() => set({ reminders: draft.reminders.filter((_, n) => n !== i) })}>
                  {tr.remove}
                </button>
              </div>
            )
          })}
          <button type="button" className="link" onClick={() => set({ reminders: [...draft.reminders, { anchor: 'start', minutes: 60, at: '' }] })}>
            {tr.reminderAdd}
          </button>
          <p className="hint">{tr.remindersNote}</p>
        </details>

        <footer>
          {!isNew && (
            <button type="button" className="danger" title={`${tr.remove} (Del)`} onClick={props.onDelete}>
              {tr.remove}
            </button>
          )}
          <button type="button" onClick={props.onClose}>
            {tr.cancel}
          </button>
          <button type="submit" className="primary" disabled={busy}>
            {tr.save}
          </button>
        </footer>
      </form>
    </Modal>
  )
}
