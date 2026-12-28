import { expect } from '@playwright/test'
import { nowLocal } from '../src/time.ts'
import { add, api, day, entries, reload, showView, test } from './helpers.ts'

const today = nowLocal().slice(0, 10)
const shown = (date: string) => date.split('-').reverse().join('/')
const cell = (date: string) => `.cell[data-day="${Date.parse(date) / 86_400_000}"]`

test.beforeEach(async ({ page }) => showView(page, 'Ay'))

test('uygulama ay görünümüyle açılır; tek tık bir şey yapmaz, çift tık görev açar', async ({ page }) => {
  await page.reload()
  await expect(page.locator('.month')).toBeVisible()
  await expect(page.locator(cell(today))).toHaveClass(/today/)
  const box = (await page.locator(cell(day(2))).boundingBox())!
  const point = { x: box.x + box.width / 2, y: box.y + box.height - 8 }
  await page.mouse.click(point.x, point.y)
  await page.waitForTimeout(600)
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await expect(page.locator('.month')).toBeVisible()
  await expect(page.locator('.actions')).toHaveCount(0)
  await page.mouse.dblclick(point.x, point.y)
  const dialog = page.getByRole('dialog', { name: 'Yeni öğe' })
  await expect(dialog.getByLabel('Tarih', { exact: true })).toHaveValue(shown(day(2)))
  await expect(dialog.getByLabel('Başlık')).toBeFocused()
  await dialog.getByLabel('Başlık').fill('Aydan eklendi')
  await dialog.getByRole('button', { name: 'Kaydet' }).click()
  await expect(page.locator(cell(day(2)))).toContainText('Aydan eklendi')
})

test('öğe başka güne sürüklenir, saati değişmez; listeden bırakılan görev tüm gün olur', async ({ page }) => {
  await add(page, { title: 'Ders', start: `${day(0)}T10:05`, duration: 60 })
  await add(page, { title: 'Fatura' })
  await reload(page)
  await showView(page, 'Ay')
  await page.locator('.pill', { hasText: 'Ders' }).dragTo(page.locator(cell(day(3))))
  await expect(page.locator(cell(day(3)))).toContainText('10:05')
  await page.locator('.task', { hasText: 'Fatura' }).dragTo(page.locator(cell(day(4))))
  await expect(page.locator(cell(day(4)))).toContainText('Fatura')
  await expect(page.locator('.unscheduled .task')).toHaveCount(0)
  const all = await entries(page)
  expect(all.map((e) => [e.title, e.start]).sort()).toEqual([
    ['Ders', `${day(3)}T10:05`],
    ['Fatura', `${day(4)}T00:00`],
  ])
})

test('kopya farenin üzerindeki güne aynı saatle yapışır; geri ve ileri alınır', async ({ page }) => {
  await add(page, { title: 'Spor', start: `${day(0)}T18:30`, duration: 45 })
  await reload(page)
  await showView(page, 'Ay')
  await page.locator('.pill').click()
  await page.keyboard.press('Control+c')
  await page.locator(cell(day(5))).hover()
  await page.keyboard.press('Control+v')
  const copy = page.locator(cell(day(5))).locator('.pill')
  await expect(copy).toContainText('18:30')
  await page.keyboard.press('Control+z')
  await expect(copy).toHaveCount(0)
  await page.keyboard.press('Control+z')
  await page.keyboard.press('Control+Shift+Z')
  await expect(copy).toHaveCount(1)
  await page.keyboard.press('Control+z')
  await expect(copy).toHaveCount(0)
  await add(page, { title: 'x' })
  await page.getByRole('button', { name: 'İleri al' }).click()
  await expect(copy).toHaveCount(1)
  await expect(page.getByRole('button', { name: 'İleri al' })).toBeDisabled()
})

test('sığmayan öğeler "+N daha" listesinde açılır', async ({ page }) => {
  for (let i = 0; i < 9; i++) await add(page, { title: `İş ${i}`, start: `${day(1)}T${10 + i}:00` })
  await reload(page)
  await showView(page, 'Ay')
  await page.locator(cell(day(1))).locator('.more').click()
  const panel = page.locator('.more-panel')
  await expect(panel.locator('.pill')).toHaveCount(9)
  const box = (await panel.boundingBox())!
  const pane = (await page.locator('.calendar-pane').boundingBox())!
  expect(box.x >= pane.x && box.y >= pane.y && box.x + box.width <= pane.x + pane.width + 1 && box.y + box.height <= pane.y + pane.height + 1).toBe(true)
  await panel.locator('.pill').last().dblclick()
  await expect(page.getByRole('dialog', { name: 'Öğeyi düzenle' }).getByLabel('Başlık')).toHaveValue('İş 8')
})

test('listedeki görevin herhangi bir yerine tıklamak düzenlemeyi açar; bölümler kapanır ve öyle kalır', async ({ page }) => {
  await add(page, { title: 'Eski iş', deadline: '2020-01-01' })
  await add(page, { title: 'Saatsiz iş' })
  await reload(page)
  const task = page.locator('.task', { hasText: 'Saatsiz iş' })
  const box = (await task.boundingBox())!
  await page.mouse.click(box.x + box.width - 60, box.y + box.height - 4)
  await page.getByRole('dialog', { name: 'Öğeyi düzenle' }).getByRole('button', { name: 'Vazgeç' }).click()
  await page.locator('.section.overdue h2 button').click()
  await expect(page.locator('.task', { hasText: 'Eski iş' })).toBeHidden()
  await expect(task).toBeVisible()
  await reload(page)
  await expect(page.locator('.task', { hasText: 'Eski iş' })).toBeHidden()
  await page.locator('.section.overdue h2 button').click()
  await expect(page.locator('.task', { hasText: 'Eski iş' })).toBeVisible()
})

test('yeni görev son eklenenin kategorisiyle gelir; gizlenen kategori kaybolur', async ({ page }) => {
  await expect(page.locator('.menu summary')).toContainText('test@example.com')
  const { categories } = await api<{ categories: { id: string; name: string }[] }>(page, 'GET', `/view?from=${day(0)}&to=${day(7)}`)
  expect(categories.map((c) => c.name)).toEqual(expect.arrayContaining(['Okul', 'İş', 'Kişisel', 'Sağlık', 'Acil']))
  const pick = page.getByLabel('Yeni öğenin kategorisi')
  await pick.selectOption({ label: 'Acil' })
  await page.getByPlaceholder('Yeni görev').fill('Birinci')
  await page.keyboard.press('Enter')
  await expect(page.locator('.task .tag')).toHaveText('Acil')
  await expect(pick.locator('option:checked')).toHaveText('Acil')
  await page.locator(cell(day(3))).dblclick({ position: { x: 60, y: 60 } })
  const dialog = page.getByRole('dialog', { name: 'Yeni öğe' })
  await expect(dialog.getByLabel('Kategori', { exact: true }).locator('option:checked')).toHaveText('Acil')
  await dialog.getByRole('button', { name: 'Vazgeç' }).click()

  const toggle = page.locator('.sidebar .category-toggle', { hasText: 'Acil' })
  await toggle.click()
  await expect(page.locator('.task')).toHaveCount(0)
  await page.getByPlaceholder('Yeni görev').fill('İkinci')
  await page.keyboard.press('Enter')
  await expect(page.locator('.task')).toHaveCount(2) // gizli kategoriye eklenince yeniden görünür
})

test('sağ panelden etkinlik başlangıç ve bitiş saatiyle eklenir', async ({ page }) => {
  const form = page.locator('.quick-add')
  const [date, from, to] = ['Tarih', 'Başlangıç', 'Bitiş'].map((name) => form.getByLabel(name, { exact: true }))
  await expect(date).toHaveCount(0)
  await form.getByText('Etkinlik', { exact: true }).click()
  await expect(date).toHaveValue(shown(today))
  await date.click()
  await page.keyboard.type(day(2).split('-').reverse().join('')) // eğik çizgiler kendiliğinden gelir
  await expect(date).toHaveValue(shown(day(2)))
  await from.fill('1430')
  await page.keyboard.press('Tab')
  await expect(from).toHaveValue('14:30')
  await expect(to).toHaveValue('15:30')
  await to.click()
  await page.keyboard.type('17:15')
  await page.keyboard.press('ArrowDown')
  await expect(to).toHaveValue('17:00')
  await form.getByPlaceholder('Yeni etkinlik').fill('Toplantı')
  await page.keyboard.press('Enter')
  await expect(page.locator(cell(day(2)))).toContainText('14:30')

  await date.fill('12/24/2026') // ay/gün sırası kabul edilmez
  await form.getByPlaceholder('Yeni etkinlik').fill('Hatalı')
  await page.keyboard.press('Enter')
  await expect(form.getByPlaceholder('Yeni etkinlik')).toHaveValue('Hatalı')
  await date.fill(shown(day(3)))
  await form.getByLabel('Tüm gün').check()
  await expect(from).toHaveCount(0)
  await form.getByPlaceholder('Yeni etkinlik').fill('Tatil')
  await form.getByRole('button', { name: 'Ekle' }).click()
  await expect(page.locator(cell(day(3))).locator('.pill.filled')).toContainText('Tatil')
  const all = (await entries(page)) as unknown as { title: string; kind: string; allDay: boolean; duration: number }[]
  expect(all.map((e) => [e.title, e.kind, e.allDay, e.duration]).sort()).toEqual([['Tatil', 'event', true, 1440], ['Toplantı', 'event', false, 150]])
  await form.getByText('Görev', { exact: true }).click()
  await form.getByPlaceholder('Yeni görev').fill('Saatsiz')
  await page.keyboard.press('Enter')
  await expect(page.locator('.unscheduled .task')).toContainText('Saatsiz')
})

test('düzenleme penceresinde bitiş saati süreyi değiştirir, başlangıç süreyi korur', async ({ page }) => {
  await add(page, { title: 'Ders', start: `${day(1)}T23:00`, duration: 30 })
  await reload(page)
  await showView(page, 'Ay')
  await page.locator('.pill').dblclick()
  const dialog = page.getByRole('dialog', { name: 'Öğeyi düzenle' })
  await dialog.getByLabel('Bitiş', { exact: true }).first().fill('01:00')
  await expect(dialog.getByText('ertesi gün')).toBeVisible()
  await dialog.getByLabel('Başlangıç', { exact: true }).fill('09:15')
  await expect(dialog.getByLabel('Bitiş', { exact: true }).first()).toHaveValue('11:15')
  await dialog.getByRole('button', { name: 'Kaydet' }).click()
  await expect(dialog).toHaveCount(0)
  expect((await entries(page))[0]).toMatchObject({ start: `${day(1)}T09:15`, duration: 120 })
})

test.describe('animasyonlar açıkken', () => {
  test.use({ contextOptions: { reducedMotion: 'no-preference' } })
  test('tamamlanan görev çizilip kayarak ayrılır, kalanlar yukarı kayar ve iz kalmaz', async ({ page }) => {
    await add(page, { title: 'Birinci', priority: 3 })
    await add(page, { title: 'İkinci' })
    await reload(page)
    await page.locator('.task', { hasText: 'Birinci' }).locator('.check').click()
    await expect(page.locator('.leaving.done')).toHaveCount(1)
    expect(await page.locator('.task', { hasText: 'İkinci' }).evaluate((el) => el.getAnimations().length)).toBeGreaterThan(0)
    // Çizilir, bekler, sonra gider; alttaki bu sırada yerinde durur.
    // Çizginin bittiği karede ölçülür; dışarıdan yoklamak yüklü bilgisayarda geç kalır.
    const opacity = await page.evaluate(
      () =>
        new Promise<number>((resolve) => {
          const tick = () => {
            const strike = document.querySelector('.leaving .task-title span')
            if (!strike) resolve(0)
            else if (getComputedStyle(strike).backgroundSize.startsWith('100%')) resolve(Number(getComputedStyle(document.querySelector('.leaving')!).opacity))
            else requestAnimationFrame(tick)
          }
          tick()
        }),
    )
    expect(opacity).toBeGreaterThan(0.5)
    await expect(page.locator('.leaving')).toHaveCount(0)
    const fold = page.locator('.section.unscheduled .fold')
    const full = (await fold.boundingBox())!.height
    await page.locator('.section.unscheduled h2 button').click()
    await page.waitForTimeout(60)
    const middle = (await fold.boundingBox())!.height
    expect(middle > 0 && middle < full).toBe(true)
    await expect.poll(async () => (await fold.boundingBox())!.height).toBe(0)
  })
})

test('kategori paneli kapanınca takvim genişler, tercih kalır, gizli kategori düğmede belirtilir', async ({ page }) => {
  const toggle = page.locator('.sidebar-toggle')
  const sidebar = page.locator('.sidebar')
  const pane = async () => (await page.locator('.calendar-pane').boundingBox())!
  await expect(toggle).toHaveAttribute('aria-expanded', 'true')
  const open = await pane()
  await sidebar.locator('.category-toggle', { hasText: 'Okul' }).click()
  await expect(toggle.locator('i')).toHaveCount(0)

  await toggle.click()
  await expect(sidebar).toBeHidden()
  await expect(toggle).toHaveAccessibleName('Kategori paneli (1 kategori gizli)')
  const closed = await pane()
  expect(closed.width - open.width).toBeCloseTo(220, 0)
  expect(closed.x + closed.width).toBeCloseTo(open.x + open.width, 0)

  await page.reload()
  await expect(page.locator('.month')).toBeVisible()
  await expect(sidebar).toBeHidden()

  // Dar ekranda panel zaten yoktur; kapalı tercih düzeni bozmaz.
  await page.setViewportSize({ width: 1000, height: 800 })
  await expect(toggle).toBeHidden()
  expect((await pane()).x).toBeCloseTo(12, 0)
  await page.setViewportSize({ width: 1360, height: 900 })

  await toggle.click()
  await expect(sidebar).toBeVisible()
  expect((await pane()).width).toBeCloseTo(open.width, 0)
})

test('kategori panelinde görev ve etkinlik ayrı sayılır', async ({ page }) => {
  const { categories } = await api<{ categories: { id: string; name: string }[] }>(page, 'GET', `/view?from=${day(0)}&to=${day(7)}`)
  const categoryId = categories.find((c) => c.name === 'Okul')!.id
  await add(page, { title: 'Ödev', categoryId })
  await add(page, { title: 'Rapor', categoryId, start: `${day(2)}T10:00`, duration: 60 })
  await add(page, { title: 'Ders', kind: 'event', categoryId, start: `${day(0)}T09:00`, duration: 60, recurrence: { freq: 'daily', interval: 1, weekdays: null, until: '', count: 0 } })
  await add(page, { title: 'Pazartesi', kind: 'event', categoryId, start: `${day(7)}T09:00`, duration: 60 })
  await reload(page)
  const counts = page.locator('.sidebar .category-toggle', { hasText: 'Okul' }).locator('small b')
  await expect(counts).toHaveText(['2', '1']) // hafta: seri bir kez, haftaya başlayan sayılmaz
})

test('görev eklerken tarih ve saat verilir, istenmezse kaldırılır', async ({ page }) => {
  const form = page.locator('.quick-add')
  const title = form.getByPlaceholder('Yeni görev')
  await title.fill('Tarihli')
  await form.getByRole('button', { name: 'Tarih ekle' }).click()
  await expect(form.getByLabel('Tüm gün')).toBeChecked()
  await page.keyboard.press('Tab')
  await title.press('Enter')
  await expect(title).toHaveValue('')
  await title.fill('Saatli')
  await form.getByLabel('Tüm gün').uncheck()
  await form.getByLabel('Başlangıç').fill('16:30')
  await title.press('Enter')
  await expect(title).toHaveValue('')
  await title.fill('Tarihsiz')
  await form.getByRole('button', { name: 'Tarihi kaldır' }).click()
  await title.press('Enter')
  await expect.poll(async () => (await entries(page)).map((e) => `${e.title} ${e.start}`).sort()).toEqual(['Saatli ' + today + 'T16:30', 'Tarihli ' + today + 'T00:00', 'Tarihsiz '])
})
