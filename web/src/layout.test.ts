import assert from 'node:assert/strict'
import { test } from 'node:test'
import { layoutDay } from './layout.ts'

const item = (id: string, start: number, end: number) => ({ id, start, end })
const shape = (items: ReturnType<typeof item>[]) =>
  Object.fromEntries(layoutDay(items).map((p) => [p.item.id, [p.column, p.columns]]))

test('çakışanlar yan yana, art arda gelenler tam genişlikte durur', () => {
  assert.deepEqual(shape([item('a', 0, 60), item('b', 30, 90), item('c', 90, 120)]), { a: [0, 2], b: [1, 2], c: [0, 1] })
})

test('boşalan sütun yeniden kullanılır', () => {
  assert.deepEqual(shape([item('a', 0, 120), item('b', 0, 30), item('c', 30, 60)]), { a: [0, 2], b: [1, 2], c: [1, 2] })
})
