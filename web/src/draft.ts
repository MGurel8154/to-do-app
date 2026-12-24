import type { Entry, Patch, Recurrence } from './api.ts'
import { DAY } from './time.ts'

/** Düzenleme formunun hali. Tarih ve saat ayrı girilir, kaydederken birleşir. */
export type Draft = Omit<Entry, 'start' | 'deadline' | 'id' | 'occurrence' | 'done' | 'overdue' | 'position' | 'version'> & {
  date: string
  time: string
  deadlineDate: string
  deadlineTime: string
}

export function toDraft(e: Entry): Draft {
  return {
    kind: e.kind,
    title: e.title,
    note: e.note,
    priority: e.priority,
    categoryId: e.categoryId,
    duration: e.duration,
    allDay: e.allDay,
    subtasks: e.subtasks,
    recurrence: e.recurrence,
    reminders: e.reminders,
    date: e.start.slice(0, 10),
    time: e.allDay ? '' : e.start.slice(11),
    deadlineDate: e.deadline.slice(0, 10),
    deadlineTime: e.deadline.slice(11),
  }
}

export function toFields(d: Draft): Required<Patch> {
  const repeats = d.date !== '' && d.recurrence !== null
  const allDay = d.date !== '' && d.allDay
  return {
    kind: d.kind,
    title: d.title.trim(),
    note: d.note,
    priority: d.priority,
    categoryId: d.categoryId,
    start: d.date && `${d.date}T${allDay ? '00:00' : d.time || '09:00'}`,
    duration: allDay ? Math.max(1, Math.ceil(d.duration / DAY)) * DAY : d.duration,
    allDay,
    deadline: d.kind === 'event' || repeats || !d.deadlineDate ? '' : d.deadlineDate + (d.deadlineTime && `T${d.deadlineTime}`),
    subtasks: d.subtasks.filter((s) => s.title.trim()),
    recurrence: repeats ? normalizeRule(d.recurrence!) : null,
    reminders: d.reminders.filter((r) => r.anchor !== 'at' || r.at),
  }
}

const normalizeRule = (r: Recurrence): Recurrence => ({ ...r, weekdays: r.freq === 'weekly' ? [...(r.weekdays ?? [])].sort() : null })

/**
 * Yalnızca değişen alanları verir. Bu, seri kaydırmada önemlidir: dokunulmamış tekrar kuralı
 * gönderilirse sunucunun yeni güne kaydırdığı kuralı ezer.
 */
export function changedFields(before: Entry, after: Draft): Patch {
  const old = toFields(toDraft(before)) as Record<string, unknown>
  const next = toFields(after) as Record<string, unknown>
  return Object.fromEntries(Object.entries(next).filter(([key, value]) => JSON.stringify(value) !== JSON.stringify(old[key])))
}

/** Kopya aynı süreli ve tamamlanmamıştır; tekrar ve deadline asıl öğede kalır. */
export function copyFields(e: Entry): Patch {
  return {
    kind: e.kind,
    title: e.title,
    note: e.note,
    priority: e.priority,
    categoryId: e.categoryId,
    duration: e.duration,
    allDay: e.allDay && e.start !== '',
    subtasks: e.subtasks.map((s) => ({ id: '', title: s.title, done: false })),
    reminders: e.reminders.filter((r) => r.anchor !== 'at'),
  }
}
