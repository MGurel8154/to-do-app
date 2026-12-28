import { expect, type CDPSession, type Locator, type Page } from '@playwright/test'
import { fromDay, nowLocal, toDay } from '../src/time.ts'
import { add, api, reload, showView, test } from './helpers.ts'

test.use({ viewport: { width: 390, height: 780 }, hasTouch: true, isMobile: true })

const month = nowLocal().slice(0, 7)
const nextMonth = fromDay(toDay(`${month}-28`) + 7).slice(0, 7)
type Point = { x: number; y: number }

const middle = async (target: Locator): Promise<Point> => {
  const box = (await target.boundingBox())!
  return { x: box.x + box.width / 2, y: box.y + box.height / 2 }
}
const cell = (page: Page, date: string) => page.locator(`.cell[data-day="${toDay(date)}"]`)
const startOf = async (page: Page, id: string) => (await api<{ start: string }>(page, 'GET', `/items/${id}`)).start

class Finger {
  at: Point = { x: 0, y: 0 }
  page: Page
  cdp: CDPSession
  constructor(page: Page, cdp: CDPSession) {
    this.page = page
    this.cdp = cdp
  }
  send(type: 'touchStart' | 'touchMove' | 'touchEnd', points: (Point & { id: number })[]) {
    return this.cdp.send('Input.dispatchTouchEvent', { type, touchPoints: points })
  }
  /** Göreve basılı tutar. */
  async lift(target: Locator, holdMs = 450) {
    this.at = await middle(target)
    await this.send('touchStart', [{ ...this.at, id: 0 }])
    await this.page.waitForTimeout(holdMs)
  }
  async move(to: Point) {
    const from = this.at
    for (let i = 1; i <= 8; i++) {
      this.at = { x: from.x + ((to.x - from.x) * i) / 8, y: from.y + ((to.y - from.y) * i) / 8 }
      await this.send('touchMove', [{ ...this.at, id: 0 }])
      await this.page.waitForTimeout(16)
    }
  }
  /** İlk parmak dururken ikinciyle dokunur. */
  async tapWithSecond(target: Locator) {
    const at = { ...(await middle(target)), id: 1 }
    await this.send('touchStart', [{ ...this.at, id: 0 }, at])
    await this.page.waitForTimeout(60)
    // Gerçek parmak basarken biraz kayar; bu yakınlaştırma sayılıp taşımayı kesmemeli.
    at.x += 20
    await this.send('touchMove', [{ ...this.at, id: 0 }, at])
    await this.send('touchEnd', [at])
    await this.page.waitForTimeout(60)
  }
  drop() {
    return this.send('touchEnd', [])
  }
}

async function open(page: Page, title: string, fields: Record<string, unknown> = {}) {
  const id = await add(page, { title, ...fields })
  await reload(page)
  await showView(page, 'Ay')
  await page.locator('.tabs').getByRole('button', { name: 'Görevler' }).tap()
  const task = page.locator('.section.unscheduled .task-title', { hasText: title })
  await expect(task).toBeInViewport()
  await page.waitForTimeout(450)
  return { id, task, finger: new Finger(page, await page.context().newCDPSession(page)) }
}

test('göreve basılı tutunca takvim açılır, görev güne bırakılır', async ({ page }) => {
  const { id, task, finger } = await open(page, 'Rapor yaz')
  await finger.lift(task)
  await expect(page.locator('.month')).toBeVisible()
  await expect(page.locator('.ghost')).toHaveText('Rapor yaz')
  await expect(page.locator('.carry-cancel')).toBeVisible()
  await page.waitForTimeout(450)
  await finger.move(await middle(cell(page, `${month}-17`)))
  await expect(cell(page, `${month}-17`)).toHaveClass(/target/)
  await finger.drop()
  await expect.poll(() => startOf(page, id)).toBe(`${month}-17T00:00`)
  await expect(page.locator('.month')).toBeVisible()
  await expect(page.locator('.ghost, .carry-cancel')).toHaveCount(0)
  await expect(page.getByRole('dialog')).toHaveCount(0)
})

test('görev eldeyken ileri düğmesinde ve Gün’de durunca görünüm değişir', async ({ page }) => {
  const { id, task, finger } = await open(page, 'Sunum')
  await finger.lift(task)
  await page.waitForTimeout(450)
  await finger.move(await middle(page.getByRole('button', { name: 'Sonraki' })))
  await expect(cell(page, `${nextMonth}-28`)).toBeVisible()
  await finger.move(await middle(page.locator('.toolbar .segmented label', { hasText: 'Gün' })))
  await expect(page.locator('.day')).toHaveCount(1)
  await page.waitForTimeout(450)
  await finger.move({ x: 200, y: 450 })
  // Üstten geçerken kenar kaydırması çalışmış olabilir; saat, durduktan sonraki yere göre seçilir.
  const column = (await page.locator('.day').boundingBox())!
  await finger.move({ x: 200, y: column.y + 11 * 64 + 6 })
  await expect(page.locator('.item.preview')).toContainText('11:00–12:00')
  await finger.drop()
  await expect.poll(() => startOf(page, id)).toMatch(new RegExp(`^${nextMonth}-\\d\\dT11:00$`))
})

test('ikinci parmakla düğmelere dokunulur', async ({ page }) => {
  const { id, task, finger } = await open(page, 'Alışveriş')
  await finger.lift(task)
  await page.waitForTimeout(450)
  await finger.move(await middle(cell(page, `${month}-17`)))
  await finger.tapWithSecond(page.getByRole('button', { name: 'Sonraki' }))
  await expect(cell(page, `${nextMonth}-28`)).toBeVisible()
  await finger.tapWithSecond(page.locator('.toolbar .segmented label', { hasText: 'Hafta' }))
  await expect(page.locator('.day')).toHaveCount(7)
  await finger.tapWithSecond(page.locator('.toolbar .segmented label', { hasText: 'Ay' }))
  await expect(page.locator('.month')).toBeVisible()
  await page.waitForTimeout(450)
  await finger.move(await middle(cell(page, `${nextMonth}-15`)))
  await finger.drop()
  await expect.poll(() => startOf(page, id)).toBe(`${nextMonth}-15T00:00`)
})

test('alta veya yerinde bırakınca vazgeçilir, kısa kaydırma taşımaz', async ({ page }) => {
  const { id, task, finger } = await open(page, 'Kalsın')
  const tasks = page.locator('.section.unscheduled')
  await finger.lift(task)
  await expect(page.locator('.month')).toBeVisible()
  await finger.move(await middle(page.locator('.carry-cancel')))
  await finger.drop()
  await expect(tasks).toBeVisible()
  await page.waitForTimeout(450)

  await finger.lift(task)
  await finger.drop() // kıpırdatmadan
  await expect(tasks).toBeVisible()
  await expect(page.locator('.month')).toBeHidden()
  await page.waitForTimeout(450)

  await finger.lift(task, 0)
  await finger.move({ x: finger.at.x, y: finger.at.y - 80 })
  await page.waitForTimeout(450)
  await expect(page.locator('.ghost')).toHaveCount(0)
  await finger.drop()
  await expect(tasks).toBeVisible()
  await expect(page.getByRole('dialog')).toHaveCount(0)
  expect(await startOf(page, id)).toBe('')
})

test('ay görünümünde dokunulan kutucuğun bütün adı açılır', async ({ page }) => {
  const long = 'Diferansiyel denklemler ödevinin son hali'
  await add(page, { title: long, start: `${month}-13T10:00`, duration: 60 })
  await add(page, { title: 'Kısa', start: `${month}-14T10:00`, duration: 60 })
  await reload(page)
  await showView(page, 'Ay')
  const pill = (title: string) => page.locator('.cell > .pill', { hasText: title })
  const peek = page.locator('.peek:not(.closing)')
  await pill(long).tap()
  await expect(peek).toContainText(long)
  await expect(peek).toContainText('10:00')
  expect(await peek.locator('strong').evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
  const box = (await peek.boundingBox())!
  expect(box.x).toBeGreaterThanOrEqual(0)
  expect(box.x + box.width).toBeLessThanOrEqual(390)
  await pill('Kısa').tap()
  await expect(peek).toHaveText(/Kısa/)
  await expect(page.locator('.peek')).toHaveCount(1)
  await page.locator('.actions').getByRole('button', { name: 'Kapat' }).tap()
  await expect(page.locator('.peek')).toHaveCount(0)

  await pill(long).tap()
  await page.waitForTimeout(100)
  const at = await middle(pill(long))
  await page.touchscreen.tap(at.x, at.y)
  await expect(page.getByRole('dialog', { name: 'Öğeyi düzenle' }).getByLabel('Başlık')).toHaveValue(long)
})
