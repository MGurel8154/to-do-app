import { expect, type CDPSession, type Page } from '@playwright/test'
import { nowLocal } from '../src/time.ts'
import { add, entries, reload, showView, test } from './helpers.ts'

test.use({ viewport: { width: 390, height: 780 }, hasTouch: true, isMobile: true })

const today = nowLocal().slice(0, 10)

async function touch(cdp: CDPSession, type: 'touchStart' | 'touchMove' | 'touchEnd', x = 0, y = 0) {
  await cdp.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [{ x, y }] })
}

async function swipe(page: Page, x: number, y: number, dy: number, holdMs: number) {
  const cdp = await page.context().newCDPSession(page)
  await touch(cdp, 'touchStart', x, y)
  await page.waitForTimeout(holdMs)
  for (let i = 1; i <= 8; i++) {
    await touch(cdp, 'touchMove', x, y + (dy * i) / 8)
    await page.waitForTimeout(16)
  }
  await touch(cdp, 'touchEnd')
}

test('gün görünümü açılır; kaydırma taşımaz, basılı tutmak taşır', async ({ page }) => {
  const id = await add(page, { title: 'Toplantı', start: `${today}T11:00`, duration: 60 })
  await reload(page)
  await showView(page, 'Gün')
  await expect(page.locator('.day')).toHaveCount(1)
  const item = page.locator(`[data-id="${id}"]`)
  const scroller = page.locator('.scroller')
  const before = await scroller.evaluate((el) => el.scrollTop)
  let box = (await item.boundingBox())!
  await swipe(page, box.x + 80, box.y + 40, -60, 0)
  await expect.poll(() => scroller.evaluate((el) => el.scrollTop)).toBeGreaterThan(before)
  await expect(item.locator('time')).toHaveText('11:00–12:00')

  await page.waitForTimeout(500)
  box = (await item.boundingBox())!
  await swipe(page, box.x + 80, box.y + 30, 64, 450)
  await expect(item.locator('time')).toHaveText('12:00–13:00')
})

test('dokununca tutamaçlar ve menü çıkar, menüden kopyalanır', async ({ page }) => {
  const id = await add(page, { title: 'Yürüyüş', start: `${today}T10:00`, duration: 60 })
  await reload(page)
  await showView(page, 'Gün')
  const item = page.locator(`[data-id="${id}"]`)
  await item.tap()
  await expect(item.locator('.handle.end')).toBeVisible()
  const box = (await item.locator('.handle.end').boundingBox())!
  await swipe(page, box.x + 6, box.y + 6, 64, 0)
  await expect(item.locator('time')).toHaveText('10:00–12:00')

  await page.getByRole('button', { name: 'Kopyala' }).tap()
  const column = (await page.locator('.day').boundingBox())!
  await page.touchscreen.tap(column.x + 100, column.y + 13 * 64 + 5)
  await page.getByRole('button', { name: 'Yapıştır' }).tap()
  await expect.poll(async () => (await entries(page)).map((e) => e.start.slice(11)).sort()).toEqual(['10:00', '13:00'])
})

test('sayfa yana taşmaz, görevler ayrı sekmededir', async ({ page }) => {
  await page.locator('.tabs').getByRole('button', { name: 'Görevler' }).tap()
  await expect(page.getByPlaceholder('Yeni görev')).toBeVisible()
  await expect(page.locator('.calendar')).toBeHidden()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
})
