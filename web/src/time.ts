// Bütün saatler Türkiye saatidir (UTC+3, yaz/kış saati yok) ve "2026-12-24T10:05" biçiminde gelir.
// Burada bu metinler dakika sayısına çevrilip hesaplanır.

export const DAY = 1440

export const toMinutes = (local: string) => Date.parse(`${local}Z`) / 60_000
export const fromMinutes = (minutes: number) => new Date(minutes * 60_000).toISOString().slice(0, 16)

export const toDay = (date: string) => Date.parse(date.slice(0, 10)) / 86_400_000
export const fromDay = (day: number) => new Date(day * 86_400_000).toISOString().slice(0, 10)

/** 0 pazartesi, 6 pazar. 1 Ocak 1970 perşembedir. */
export const weekday = (day: number) => (((day + 3) % 7) + 7) % 7
export const monday = (day: number) => day - weekday(day)

export const minuteOfDay = (minutes: number) => ((minutes % DAY) + DAY) % DAY

export function clock(minutes: number): string {
  const m = minuteOfDay(minutes)
  return `${String(Math.floor(m / 60)).padStart(2, '0')}:${String(m % 60).padStart(2, '0')}`
}

/** Cihaz başka bir ülkenin saatinde olsa da Türkiye'deki an. */
export const nowLocal = () => new Date(Date.now() + 3 * 3_600_000).toISOString().slice(0, 16)

export const formatDay = (day: number, locale: string, options: Intl.DateTimeFormatOptions) =>
  new Date(day * 86_400_000).toLocaleDateString(locale, { ...options, timeZone: 'UTC' })
