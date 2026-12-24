import { expect } from '@playwright/test'
import { add, day, entries, glide, grab, reload, test } from './helpers.ts'

test('hızlı sürükleme 15 dakikaya, yavaş sürükleme 5 dakikaya oturur ve kaydedilir', async ({ page }) => {
  const id = await add(page, { title: 'Ödev', start: `${day(1)}T13:00`, duration: 120 })
  await reload(page)
  const item = `[data-id="${id}"]`
  let p = await grab(page, item)
  await glide(page, p.x, p.y, p.y + 70, 14)
  await page.mouse.up()
  await expect(page.locator(`${item} time`)).toHaveText('14:00–16:00')

  p = await grab(page, item)
  await glide(page, p.x, p.y, p.y + 22, 0.5)
  await expect(page.locator('.guide-label')).toHaveClass(/weak/)
  await page.mouse.up()
  await expect(page.locator(`${item} time`)).toHaveText('14:20–16:20')
  await reload(page)
  await expect(page.locator(`${item} time`)).toHaveText('14:20–16:20')
})

test('iki tutamaç da süreyi değiştirir, peş peşe değişiklikler çakışmaz', async ({ page }) => {
  const id = await add(page, { title: 'Proje', start: `${day(4)}T11:00`, duration: 180 })
  await reload(page)
  let p = await grab(page, `[data-id="${id}"] .handle.end`)
  await glide(page, p.x, p.y, p.y + 64, 16)
  await page.mouse.up()
  p = await grab(page, `[data-id="${id}"] .handle.start`)
  await glide(page, p.x, p.y, p.y + 32, 16)
  await page.mouse.up()
  await expect(page.locator(`[data-id="${id}"] time`)).toHaveText('11:30–15:00')
  await expect.poll(async () => (await entries(page))[0]).toMatchObject({ start: `${day(4)}T11:30`, duration: 210 })
})

test('09:05 kutucuğu başka güne taşınınca saatini korur', async ({ page }) => {
  const id = await add(page, { title: 'Matematik', start: `${day(2)}T09:05`, duration: 90 })
  await reload(page)
  const p = await grab(page, `[data-id="${id}"]`)
  const width = (await page.locator('.day').first().boundingBox())!.width
  await page.mouse.move(p.x + width * 3, p.y, { steps: 5 })
  await page.mouse.up()
  await expect(page.locator('.day').nth(5).locator(`[data-id="${id}"] time`)).toHaveText('09:05–10:35')
})

test('Escape sürüklemeyi iptal eder, kenarda takvim kayar', async ({ page }) => {
  const id = await add(page, { title: 'Ödev', start: `${day(1)}T13:00`, duration: 60 })
  await reload(page)
  const p = await grab(page, `[data-id="${id}"]`)
  const scroller = page.locator('.scroller')
  const before = await scroller.evaluate((el) => el.scrollTop)
  await page.mouse.move(p.x, 890, { steps: 5 })
  await expect.poll(() => scroller.evaluate((el) => el.scrollTop)).toBeGreaterThan(before + 50)
  await page.keyboard.press('Escape')
  await page.mouse.up()
  await expect(page.locator(`[data-id="${id}"] time`)).toHaveText('13:00–14:00')
  await expect(page.locator('.slot')).toHaveCount(0)
})

test('gece yarısını aşan öğe iki günde görünür', async ({ page }) => {
  const id = await add(page, { title: 'Uyku', start: `${day(2)}T23:00`, duration: 480 })
  await reload(page)
  await expect(page.locator(`[data-id="${id}"]`)).toHaveCount(2)
  await expect(page.locator('.day').nth(3).locator(`[data-id="${id}"] .handle`)).toHaveCount(1)
})
