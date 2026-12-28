import { expect, type CDPSession, type Locator, type Page } from '@playwright/test'
import { nowLocal, toDay } from '../src/time.ts'
import { add, api, day, entries, reload, showView, test } from './helpers.ts'

test.use({ viewport: { width: 390, height: 780 }, hasTouch: true, isMobile: true })

const today = nowLocal().slice(0, 10)

async function touch(cdp: CDPSession, type: 'touchStart' | 'touchMove' | 'touchEnd', x = 0, y = 0) {
  await cdp.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [{ x, y }] })
}

async function swipe(page: Page, x: number, y: number, dy: number, holdMs: number, dx = 0) {
  const cdp = await page.context().newCDPSession(page)
  await touch(cdp, 'touchStart', x, y)
  await page.waitForTimeout(holdMs)
  for (let i = 1; i <= 8; i++) {
    await touch(cdp, 'touchMove', x + (dx * i) / 8, y + (dy * i) / 8)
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

test('hafta yana kayınca saatler ve "tüm gün" yazısı solda kalır', async ({ page }) => {
  await add(page, { title: 'Erken', start: `${day(0)}T09:00`, duration: 60 })
  await add(page, { title: 'Bütün gün', start: `${day(0)}T00:00`, allDay: true, duration: 1440 })
  await reload(page)
  const scroller = page.locator('.scroller')
  const edge = (await scroller.boundingBox())!.x
  const labels = [page.locator('.hours'), page.locator('.all-day > span'), page.locator('.day-names > span')]
  for (const left of [0, 150, 9999]) {
    await scroller.evaluate((el, x) => (el.scrollLeft = x), left)
    for (const label of labels) expect((await label.boundingBox())!.x).toBeCloseTo(edge, 0)
    // Altından geçen kutucuk yazıları örtmez.
    const box = (await page.locator('.hours span', { hasText: '09:00' }).boundingBox())!
    expect(await page.evaluate(([x, y]) => Boolean(document.elementFromPoint(x, y)?.closest('.hours')), [box.x + 5, box.y + 12] as const)).toBe(true)
  }
  expect(await scroller.evaluate((el) => el.scrollLeft)).toBeGreaterThan(200)
})

test('haftada dokunulan kutucuk bütün yazısıyla büyür; tutamaçları ve tamamlama düğmesi orada çalışır', async ({ page }) => {
  const id = await add(page, { title: 'Diferansiyel denklemler ödevinin son hali', start: `${day(0)}T10:00`, duration: 45 })
  await reload(page)
  const item = page.locator(`[data-id="${id}"]`)
  const peek = page.locator('.peek')
  await item.tap()
  await expect(peek).toContainText('10:00–10:45')
  const [from, box] = [(await item.boundingBox())!, (await peek.boundingBox())!]
  expect(box.width).toBeGreaterThan(from.width * 2)
  expect(box.x + box.width).toBeLessThanOrEqual(390)
  // Asıl kutucuğun kesilen yazısı dışarı taşmaz.
  expect(await item.locator('.text').evaluate((el) => getComputedStyle(el).overflow)).toBe('hidden')

  const handle = (await peek.locator('.handle.end').boundingBox())!
  await swipe(page, handle.x + 6, handle.y + 6, 64, 0)
  await expect(item.locator('time')).toHaveText('10:00–11:45')
  await expect(peek).toHaveCount(0)

  await page.waitForTimeout(500)
  await item.tap()
  await expect(peek).toHaveCount(1)
  await peek.locator('.check').tap()
  await expect(item).toHaveClass(/done/)
  const column = (await page.locator('.day').nth(2).boundingBox())!
  await page.touchscreen.tap(column.x + 40, box.y + 200)
  await expect(peek).toHaveCount(0)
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
  const tabs = page.locator('.tabs')
  await expect(tabs.getByRole('button')).toHaveText(['Takvim', 'Ekle', 'Görevler'])
  await tabs.getByRole('button', { name: 'Görevler' }).tap()
  await expect(page.locator('.section.today')).toBeVisible()
  await expect(page.getByPlaceholder('Yeni görev')).toBeHidden()
  await expect(page.locator('.calendar')).toBeHidden()

  await tabs.getByRole('button', { name: 'Ekle' }).tap()
  await expect(page.locator('.section.today')).toBeHidden()
  await page.getByPlaceholder('Yeni görev').fill('Süt al')
  await page.locator('.quick-add').getByRole('button', { name: 'Ekle', exact: true }).tap()
  await expect(page.getByPlaceholder('Yeni görev')).toHaveValue('')
  await tabs.getByRole('button', { name: 'Görevler' }).tap()
  await expect(page.locator('.section.unscheduled')).toContainText('Süt al')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
})

/** Kutucuğu parmakla başka günün ortasına götürür. */
async function carry(page: Page, pill: Locator, day: string, holdMs: number) {
  const from = (await pill.boundingBox())!
  const to = (await page.locator(`.cell[data-day="${toDay(day)}"]`).boundingBox())!
  const [x, y] = [from.x + from.width / 2, from.y + from.height / 2]
  await swipe(page, x, y, to.y + to.height / 2 - y, holdMs, to.x + to.width / 2 - x)
}

const startOf = async (page: Page, id: string) =>
  (await api<{ entries: { id: string; start: string }[] }>(page, 'GET', `/view?from=${month}-01&to=${month}-28`)).entries.find((e) => e.id === id)?.start

const month = today.slice(0, 7)

test('ay görünümünde basılı tutmak öğeyi başka güne taşır, kısa kaydırma taşımaz', async ({ page }) => {
  const id = await add(page, { title: 'Toplantı', start: `${month}-10T11:00`, duration: 60 })
  await reload(page)
  await showView(page, 'Ay')
  const pill = page.locator(`.cell > [data-id="${id}"]`)
  await carry(page, pill, `${month}-19`, 0)
  await page.waitForTimeout(500)
  expect(await startOf(page, id)).toBe(`${month}-10T11:00`)
  await carry(page, pill, `${month}-19`, 450)
  await expect.poll(() => startOf(page, id)).toBe(`${month}-19T11:00`)
  await expect(page.locator('.ghost')).toHaveCount(0)
})

test('ay görünümünde "+N" listesinden de basılı tutup taşınır', async ({ page }) => {
  const ids: string[] = []
  for (let i = 0; i < 9; i++) ids.push(await add(page, { title: `Öğe ${i}`, start: `${month}-10T1${i}:00`, duration: 30 }))
  await reload(page)
  await showView(page, 'Ay')
  await page.locator(`.cell[data-day="${toDay(`${month}-10`)}"] .more`).tap()
  await carry(page, page.locator(`.more-panel [data-id="${ids[5]}"]`), `${month}-19`, 450)
  await expect.poll(() => startOf(page, ids[5])).toBe(`${month}-19T15:00`)
  await expect(page.locator('.more-panel')).toHaveCount(0)
})

test('seçilen öğenin düğmeleri takvimi kapatmaz, sekmelerin yerine gelir', async ({ page }) => {
  const id = await add(page, { title: 'Toplantı', start: `${month}-10T11:00`, duration: 60 })
  await reload(page)
  await showView(page, 'Ay')
  const tabs = (await page.locator('.tabs').boundingBox())!
  await page.locator(`.cell > [data-id="${id}"]`).tap()
  const bar = page.locator('.actions')
  await expect(bar.getByRole('button')).toHaveText(['Düzenle', 'Kopyala', 'Tamamla', 'Sil', 'Kapat'])
  expect(await bar.boundingBox()).toEqual(tabs)
  const calendarTab = page.locator('.tabs').getByText('Takvim')
  await expect(calendarTab).toBeHidden()
  await bar.getByRole('button', { name: 'Kapat' }).tap()
  await expect(bar).toHaveCount(0)
  await expect(calendarTab).toBeVisible()
})

test('sekmeler yan yana sayfalar gibi kayar, kutucuklar yeniden belirmez', async ({ page }) => {
  await add(page, { title: 'Toplantı', start: `${month}-10T11:00`, duration: 60 })
  await reload(page)
  await showView(page, 'Ay')
  await page.waitForTimeout(500)
  const tabs = page.locator('.tabs')
  const left = (selector: string) => page.locator(selector).evaluate((el) => Math.round(el.getBoundingClientRect().left))
  expect([await left('.calendar-pane'), await left('.tasks')]).toEqual([0, 390])
  await page.evaluate(() => document.addEventListener('animationstart', (e) => (document.body.dataset.replayed = e.animationName)))
  await tabs.getByRole('button', { name: 'Görevler' }).tap()
  await expect.poll(() => left('.tasks')).toBe(0)
  await expect(page.locator('.month')).toBeHidden()
  await tabs.getByRole('button', { name: 'Takvim' }).tap()
  await expect.poll(() => left('.calendar-pane')).toBe(0)
  await expect(page.locator('.tasks')).toBeHidden()
  expect(await page.evaluate(() => document.body.dataset.replayed)).toBeUndefined()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
})

test('yazı kutuları iPhone’un sayfayı yakınlaştırdığı boydan küçük değildir', async ({ page }) => {
  const small = () =>
    page.evaluate(() =>
      [...document.querySelectorAll<HTMLElement>('input, select, textarea')]
        .filter((el) => !['checkbox', 'radio'].includes((el as HTMLInputElement).type) && parseFloat(getComputedStyle(el).fontSize) < 16)
        .map((el) => el.outerHTML.slice(0, 120)),
    )
  await page.locator('.tabs').getByRole('button', { name: 'Ekle' }).tap()
  await page.locator('.quick-add').getByText('Etkinlik').tap()
  expect(await small()).toEqual([])
  await add(page, { title: 'Ödev', subtasks: [{ id: '', title: 'Bölüm 1', done: false }] })
  await page.reload()
  await page.locator('.tabs').getByRole('button', { name: 'Görevler' }).tap()
  await page.locator('.section.unscheduled .task-title').tap()
  await expect(page.getByRole('dialog')).toBeVisible()
  expect(await small()).toEqual([])
  await page.keyboard.press('Escape')
  for (const name of ['Kategoriler', 'Hesap ayarları']) {
    await page.locator('.menu summary').tap()
    await page.getByRole('button', { name, exact: true }).tap()
    await expect(page.getByRole('dialog')).toBeVisible()
    expect(await small()).toEqual([])
    await page.keyboard.press('Escape')
  }
})

test('kategoriler telefonda da gizlenir ve düğmede belli olur', async ({ page }) => {
  const { id } = await api(page, 'POST', '/categories', { name: 'Deneme', color: 'blue' })
  await add(page, { title: 'Gizlenecek', categoryId: id, start: `${month}-10T11:00`, duration: 60 })
  await add(page, { title: 'Ders', kind: 'event', categoryId: id, start: `${month}-11T11:00`, duration: 60 })
  await add(page, { title: 'Kalacak', start: `${month}-10T12:00`, duration: 60 })
  await reload(page)
  await showView(page, 'Ay')
  const pills = page.locator('.cell > .pill')
  await expect(pills).toHaveCount(3)
  await page.getByRole('button', { name: 'Gösterilecek kategoriler' }).tap()
  const toggle = page.getByRole('dialog').locator('.category-toggle', { hasText: 'Deneme' })
  await expect(toggle.locator('small b')).toHaveText(['1', '1'])
  await expect(toggle.locator('small .icon').first()).toBeVisible()
  await toggle.tap()
  await page.getByRole('button', { name: 'Pencereyi kapat' }).tap()
  await expect(pills).toHaveText(['Kalacak'], { useInnerText: true })
  await page.reload()
  await expect(pills).toHaveCount(1)
  await page.getByRole('button', { name: 'Gösterilecek kategoriler (1 kategori gizli)' }).tap()
  await toggle.tap()
  await expect(pills).toHaveCount(3)
  await page.evaluate((id) => fetch(`/api/categories/${id}`, { method: 'DELETE' }), id)
})
