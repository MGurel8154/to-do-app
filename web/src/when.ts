// Tarih ve saat kutularının metinleri. Tarayıcının kendi kutuları biçimi kendi dilinden alır
// (ör. aa/gg/yyyy ve AM/PM); burada biçim her zaman gg/aa/yyyy ve 24 saattir.
import { clock, DAY, minuteOfDay } from './time.ts'

export const showDate = (iso: string) => iso && iso.split('-').reverse().join('/')

/** "24/12/2026", "24.12.2026", "24122026" veya "4/1/27" okur. Geçersizse null. */
export function readDate(text: string): string | null {
  const m = /^(\d{1,2})[/.\- ](\d{1,2})[/.\- ](\d{4}|\d{2})$/.exec(text.trim()) ?? /^(\d{2})(\d{2})(\d{4})$/.exec(text.trim())
  if (!m) return null
  const iso = `${m[3].padStart(4, '20')}-${m[2].padStart(2, '0')}-${m[1].padStart(2, '0')}`
  const date = new Date(`${iso}T00:00Z`)
  return !Number.isNaN(date.getTime()) && date.toISOString().startsWith(iso) ? iso : null
}

/** "14:30", "14.30", "1430", "930" veya "9" okur. Geçersizse null. */
export function readTime(text: string): string | null {
  const m = /^(\d{1,2})(?:[:. ]?(\d{2})|[:.])?$/.exec(text.trim())
  if (!m || Number(m[1]) > 23 || Number(m[2] ?? 0) > 59) return null
  return `${m[1].padStart(2, '0')}:${m[2] ?? '00'}`
}

const minutes = (time: string) => Number(time.slice(0, 2)) * 60 + Number(time.slice(3))

export const addTime = (time: string, amount: number) => clock(minutes(time) + amount)

/** Bitiş başlangıçtan önceyse ertesi gündür. Birkaç gün süren öğenin tam günleri korunur. */
export function durationUntil(start: string, end: string, previous: number): number {
  const wholeDays = Math.max(0, Math.ceil(previous / DAY) - 1) * DAY
  return wholeDays + (minuteOfDay(minutes(end) - minutes(start)) || DAY)
}
