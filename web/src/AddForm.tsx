import { useState } from 'react'
import type { Category, Kind, Patch } from './api.ts'
import { Icon } from './Icon.tsx'
import { DAY, nowLocal } from './time.ts'
import { tr } from './tr.ts'
import { addTime, durationUntil } from './when.ts'
import { DateInput, TimeInput } from './WhenInput.tsx'

type Props = { categories: Category[]; lastCategoryId: string; onAdd: (fields: Patch) => Promise<boolean> }

/** Hızlı ekleme: bilgisayarda listelerin üstünde, telefonda kendi sekmesinde durur. */
export function AddForm(props: Props) {
  const [title, setTitle] = useState('')
  const [kind, setKind] = useState<Kind>('task')
  const [date, setDate] = useState('')
  const [time, setTime] = useState('')
  const [duration, setDuration] = useState(60)
  const [allDay, setAllDay] = useState(false)
  /** Görevin zamanı isteğe bağlıdır; düğmeyle açılır. */
  const [dated, setDated] = useState(false)
  // Kullanıcı başka kategori seçmediyse son eklenen öğeninki geçerlidir.
  const [chosen, setChosen] = useState<string | null>(null)
  const category = props.categories.find((c) => c.id === (chosen ?? props.lastCategoryId))

  /** Etkinlik saatli, görev yalnızca tarihli başlar; ikisi de "Tüm gün" kutusundan değişir. */
  function chooseKind(next: Kind) {
    setKind(next)
    setAllDay(next === 'task')
    if (next === 'event') suggest()
  }
  /** Bugün ve sıradaki tam saat önerilir. */
  function suggest() {
    if (date) return
    const now = nowLocal()
    setDate(now.slice(0, 10))
    setTime(`${String(Math.min(23, Number(now.slice(11, 13)) + 1)).padStart(2, '0')}:00`)
  }
  const timed = kind === 'event' || dated
  const when: Patch = !timed ? {} : allDay ? { start: `${date}T00:00`, allDay, duration: DAY } : { start: `${date}T${time}`, duration }

  return (
    <form
      className="quick-add"
      onSubmit={async (e) => {
        e.preventDefault()
        const text = title.trim()
        if (!text) return
        setTitle('')
        if (await props.onAdd({ title: text, kind, categoryId: category?.id ?? '', ...when })) setChosen(null)
        else setTitle(text)
      }}
    >
      <input value={title} maxLength={500} placeholder={tr.quickAdd[kind]} aria-label={tr.quickAdd[kind]} onChange={(e) => setTitle(e.target.value)} />
      <div>
        <div className="segmented" role="radiogroup" aria-label={tr.kind} style={{ ['--at' as string]: (['task', 'event'] as string[]).indexOf(kind), ['--count' as string]: 2 }}>
          {(['task', 'event'] as const).map((k) => (
            <label key={k}>
              <input type="radio" name="new-kind" checked={kind === k} onChange={() => chooseKind(k)} />
              <span>{tr[k]}</span>
            </label>
          ))}
        </div>
      </div>
      {timed && (
        <div className="when">
          <DateInput aria-label={tr.date} value={date} required onChange={setDate} />
          <label className="inline">
            <input type="checkbox" checked={allDay} onChange={(e) => setAllDay(e.target.checked)} />
            {tr.allDay}
          </label>
          {!allDay && (
            <div className="span">
              <TimeInput aria-label={tr.startTime} value={time} required onChange={setTime} />
              <span>–</span>
              <TimeInput
                aria-label={tr.endTime}
                value={time && addTime(time, duration)}
                required
                onChange={(end) => end && time && setDuration(durationUntil(time, end, 0))}
              />
              {time && addTime(time, duration) <= time && <span className="hint">{tr.nextDay}</span>}
            </div>
          )}
          {kind === 'task' && (
            <button type="button" className="icon-button" aria-label={tr.removeDate} title={tr.removeDate} onClick={() => setDated(false)}>
              <Icon name="close" size={16} />
            </button>
          )}
        </div>
      )}
      {!timed && (
        <button
          type="button"
          className="add-date"
          onClick={() => {
            suggest()
            setAllDay(true)
            setDated(true)
          }}
        >
          <Icon name="calendar" size={16} />
          {tr.addDate}
        </button>
      )}
      <div>
        <label className={`category-pick ${category?.color ?? 'gray'}`}>
          <i className="dot" />
          <select aria-label={tr.newTaskCategory} value={category?.id ?? ''} onChange={(e) => setChosen(e.target.value)}>
            <option value="">{tr.noCategory}</option>
            {props.categories.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </select>
        </label>
        <button type="submit" className="primary" disabled={!title.trim()}>
          <Icon name="plus" size={16} />
          {tr.add}
        </button>
      </div>
    </form>
  )
}
