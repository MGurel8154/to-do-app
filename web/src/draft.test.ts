import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { Entry } from './api.ts'
import { changedFields, copyFields, toDraft } from './draft.ts'

const entry: Entry = {
  id: 'a',
  occurrence: '2026-12-22',
  kind: 'task',
  title: 'Ders',
  note: '',
  priority: 0,
  categoryId: '',
  start: '2026-12-22T10:05',
  duration: 60,
  allDay: false,
  deadline: '',
  done: true,
  overdue: false,
  subtasks: [{ id: 's', title: 'Oku', done: true }],
  recurrence: { freq: 'weekly', interval: 1, weekdays: [1], until: '', count: 0 },
  reminders: [{ anchor: 'start', minutes: 60, at: '' }],
  position: 1,
  version: 3,
}

test('dokunulmayan form değişiklik üretmez', () => {
  assert.deepEqual(changedFields(entry, toDraft(entry)), {})
})

test('yalnızca tarih değişince tekrar kuralı gönderilmez', () => {
  assert.deepEqual(changedFields(entry, { ...toDraft(entry), date: '2026-12-23' }), { start: '2026-12-23T10:05' })
})

test('planı silinen görevde tekrar da kalkar', () => {
  assert.deepEqual(changedFields(entry, { ...toDraft(entry), date: '' }), { start: '', recurrence: null })
})

test('kopya tamamlanmamış başlar', () => {
  const copy = copyFields(entry)
  assert.equal(copy.duration, 60)
  assert.deepEqual(copy.subtasks, [{ id: '', title: 'Oku', done: false }])
  assert.equal(copy.recurrence, undefined)
})
