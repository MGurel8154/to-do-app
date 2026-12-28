import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { Entry } from './api.ts'
import { planned } from './offline.ts'

test('kopyadan bir günün listesi çıkarılır', () => {
  const entry = (id: string, start: string, duration: number, deadline = '') => ({ id, start, duration, deadline }) as Entry
  const list = [
    entry('dün', '2026-12-26T10:00', 60),
    entry('geceden süren', '2026-12-26T23:30', 60),
    entry('bugün', '2026-12-27T10:00', 60),
    entry('bugün teslim', '2026-12-29T10:00', 60, '2026-12-27T18:00'),
    entry('yarın', '2026-12-28T00:00', 1440),
    entry('saatsiz teslim', '', 60, '2026-12-27'),
    entry('saatsiz sonra', '', 60, '2026-12-28T09:00'),
    entry('saatsiz', '', 60),
  ]
  assert.deepEqual(planned(list, '2026-12-27').map((e) => e.id), ['geceden süren', 'bugün', 'bugün teslim', 'saatsiz teslim'])
})
