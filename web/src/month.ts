import type { Entry } from './api.ts'
import { DAY, monday, toDay, toMinutes } from './time.ts'

export type MonthRow = { entry: Entry; deadline: boolean }

const firstOf = (day: number, shift = 0) => {
  const date = new Date(day * 86_400_000)
  return Date.UTC(date.getUTCFullYear(), date.getUTCMonth() + shift, 1) / 86_400_000
}

/** Ayı kapsayan tam haftalar. from ve to ayın kendi sınırlarıdır. */
export function monthGrid(day: number) {
  const from = firstOf(day)
  const to = firstOf(day, 1)
  const first = monday(from)
  return { from, to, first, weeks: Math.ceil((to - first) / 7) }
}

export const addMonths = (day: number, count: number) => firstOf(day, count)

/** Bir günün satırları: önce tüm gün öğeleri, sonra saat sırası. Saatsiz deadline tüm gün sayılır. */
export function monthRows(entries: Entry[], day: number): MonthRow[] {
  const rows: (MonthRow & { at: number })[] = []
  for (const entry of entries) {
    if (entry.start) {
      const start = toDay(entry.start)
      // Gece yarısını aşan kısa öğe yalnızca başladığı günde görünür.
      const days = entry.duration >= DAY ? Math.ceil((toMinutes(entry.start) - start * DAY + entry.duration) / DAY) : 1
      if (day >= start && day < start + days) rows.push({ entry, deadline: false, at: entry.allDay ? -1 : toMinutes(entry.start) })
    }
    if (entry.deadline && toDay(entry.deadline) === day) {
      rows.push({ entry, deadline: true, at: entry.deadline.length > 10 ? toMinutes(entry.deadline) : -1 })
    }
  }
  return rows.sort((a, b) => a.at - b.at || a.entry.title.localeCompare(b.entry.title, 'tr'))
}
