import assert from 'node:assert/strict'
import { test } from 'node:test'
import { clock, fromDay, fromMinutes, monday, toDay, toMinutes, weekday } from './time.ts'

test('duvar saati dakikaya çevrilip geri gelir', () => {
  assert.equal(fromMinutes(toMinutes('2026-12-31T23:50') + 15), '2027-01-01T00:05')
  assert.equal(clock(toMinutes('2026-12-24T09:05')), '09:05')
})

test('hafta pazartesi başlar', () => {
  assert.equal(weekday(toDay('2026-12-24')), 3)
  assert.equal(fromDay(monday(toDay('2026-12-27'))), '2026-12-21')
  assert.equal(fromDay(monday(toDay('2026-12-21'))), '2026-12-21')
})
