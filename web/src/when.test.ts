import assert from 'node:assert/strict'
import { test } from 'node:test'
import { addTime, durationUntil, readDate, readTime, showDate } from './when.ts'

test('tarih gün/ay/yıl okunur ve yazılır', () => {
  assert.equal(showDate('2026-12-24'), '24/12/2026')
  for (const text of ['24/12/2026', '24.12.2026', '24122026', '24-12-26']) assert.equal(readDate(text), '2026-12-24')
  assert.equal(readDate('4/1/2027'), '2027-01-04')
  for (const text of ['12/24/2026', '31/02/2027', '24/12', '']) assert.equal(readDate(text), null)
})

test('saat 24 saat biçiminde okunur', () => {
  assert.deepEqual(['14:30', '1430', '930', '9', '14.05', '9:'].map(readTime), ['14:30', '14:30', '09:30', '09:00', '14:05', '09:00'])
  assert.deepEqual(['24:00', '12:60', '9:3', ''].map(readTime), [null, null, null, null])
})

test('bitiş saati süreye çevrilir', () => {
  assert.equal(durationUntil('14:00', '15:30', 60), 90)
  assert.equal(durationUntil('23:00', '01:00', 60), 120)
  assert.equal(durationUntil('10:00', '12:00', 1440 + 60), 1440 + 120)
  assert.equal(durationUntil('10:00', '10:00', 60), 1440)
  assert.equal(addTime('23:30', 60), '00:30')
})
