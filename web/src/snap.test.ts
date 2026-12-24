import assert from 'node:assert/strict'
import { test } from 'node:test'
import { defaultTuning, SpeedTracker, snapMinutes } from './snap.ts'

const AT_TEN = 600
const FAR = 0

test('hızlı hareket yalnızca 15 dakikalık çizgilere oturur', () => {
  for (let raw = AT_TEN; raw <= AT_TEN + 60; raw += 0.5) assert.equal(snapMinutes(raw, false, defaultTuning.strongRadius, FAR) % 15, 0)
})

test('ince modda 05 ve 10 seçilebilir, 15 çizgisinin alanı belirgin biçimde geniştir', () => {
  const width: Record<number, number> = { 0: 0, 5: 0, 10: 0 }
  for (let i = 0; i < 1500; i++) width[snapMinutes(AT_TEN + i / 100, true, defaultTuning.strongRadius, FAR) % 15]++
  assert.ok(width[5] > 0 && width[10] > 0)
  assert.ok(width[0] > 1.3 * width[5] && width[0] > 1.3 * width[10])
})

test('10:05 kutucuğu dikey oynamadıkça yerini korur', () => {
  assert.equal(snapMinutes(606, false, 3, 605), 605)
  assert.equal(snapMinutes(601, false, 3, 605), 600)
  assert.equal(snapMinutes(618, false, 3, 605), 615)
})

function run(tracker: SpeedTracker, from: number, pxPerSecond: number, ms: number, startT: number) {
  let y = from
  for (let t = 0; t <= ms; t += 10) {
    y = from + (pxPerSecond * t) / 1000
    tracker.move(startT + t, 0, y, 90)
  }
  return y
}

test('hızlı sürükleme ve ardından durmak ince modu açmaz', () => {
  const tracker = new SpeedTracker()
  const y = run(tracker, 0, 600, 300, 0)
  assert.equal(tracker.fine, false)
  tracker.move(1500, 0, y, 90)
  assert.equal(tracker.fine, false)
})

test('yavaş hareket ince modu açar, hızlanınca kapanır', () => {
  const tracker = new SpeedTracker()
  const y = run(tracker, 0, 40, 400, 0)
  assert.equal(tracker.fine, true)
  run(tracker, y, 600, 200, 410)
  assert.equal(tracker.fine, false)
})
