import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { Entry } from './api.ts'
import { addMonths, monthGrid, monthRows } from './month.ts'
import { fromDay, toDay } from './time.ts'

test('ay ızgarası tam haftalardan oluşur', () => {
  const december = monthGrid(toDay('2026-12-24'))
  assert.deepEqual([fromDay(december.first), december.weeks], ['2026-11-30', 5])
  assert.equal(monthGrid(toDay('2027-02-10')).weeks, 4) // pazartesi başlayan 28 gün
  assert.equal(monthGrid(toDay('2026-08-31')).weeks, 6)
  assert.equal(fromDay(addMonths(toDay('2026-12-31'), 1)), '2027-01-01')
  assert.equal(fromDay(addMonths(toDay('2027-01-31'), -1)), '2026-12-01')
})

test('gün satırları sıralanır, çok günlü öğe her gününde görünür', () => {
  const entry = (title: string, start: string, duration: number, more = {}) =>
    ({ title, start, duration, allDay: false, deadline: '', ...more }) as Entry
  const entries = [
    entry('Akşam', '2026-12-24T23:00', 120),
    entry('Sabah', '2026-12-24T09:00', 60),
    entry('Tatil', '2026-12-23T00:00', 2880, { allDay: true }),
    entry('Rapor', '', 60, { deadline: '2026-12-24T12:00' }),
  ]
  const titles = (date: string) => monthRows(entries, toDay(date)).map((r) => r.entry.title)
  assert.deepEqual(titles('2026-12-24'), ['Tatil', 'Sabah', 'Rapor', 'Akşam'])
  assert.deepEqual(titles('2026-12-25'), [])
})
