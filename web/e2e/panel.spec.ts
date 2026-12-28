import { expect, type Page } from '@playwright/test'
import { fromDay, nowLocal, toDay } from '../src/time.ts'
import { add, api, day, entries, reload, showView, test } from './helpers.ts'

const today = nowLocal().slice(0, 10)
const shift = (days: number) => fromDay(toDay(today) + days)
const titles = (page: Page) => page.locator('.section.unscheduled .task-title').allTextContents()

test('bugünün işleri başka aya bakarken de sağda durur; sıradaki vurgulanır', async ({ page }) => {
  await add(page, { title: 'Sabaha dek', start: `${today}T00:00`, duration: 1439 })
  await add(page, { title: 'Bütün gün', start: `${today}T00:00`, allDay: true, duration: 1440, kind: 'event' })
  await add(page, { title: 'Yarınki', start: `${shift(1)}T10:00` })
  await reload(page)
  await showView(page, 'Ay')
  await page.getByRole('button', { name: 'Sonraki' }).click()
  await page.getByRole('button', { name: 'Sonraki' }).click()
  const section = page.locator('.section.today')
  await expect(section.locator('.task')).toHaveCount(1) // etkinlik yalnızca takvimde görünür
  await expect(section.locator('.next')).toContainText('Sabaha dek')
  await expect(section.locator('.badge')).toHaveText('Şimdi')
  await section.locator('.check').click()
  await expect(section.locator('.task.done')).toContainText('Sabaha dek')
  await expect(section.locator('.next')).toHaveCount(0)
  await section.locator('h2 button').click()
  await expect(section.locator('.task').first()).toBeHidden()
})

test('saatsiz görevler sürükleyerek ve Alt+ok ile sıralanır; sıra kalıcıdır ve geri alınır', async ({ page }) => {
  for (const title of ['A', 'B', 'C', 'D']) await add(page, { title })
  await reload(page)
  expect(await titles(page)).toEqual(['A', 'B', 'C', 'D'])
  const row = (title: string) => page.locator('.section.unscheduled .task', { hasText: title })
  const from = (await row('D').boundingBox())!
  const to = (await row('A').boundingBox())!
  await page.mouse.move(from.x + 90, from.y + 20)
  await page.mouse.down()
  await page.mouse.move(to.x + 90, to.y + 30, { steps: 5 })
  await page.mouse.move(to.x + 90, to.y + 6, { steps: 3 })
  await expect(row('A')).toHaveClass(/drop-before/)
  await page.mouse.up()
  await expect.poll(() => titles(page)).toEqual(['D', 'A', 'B', 'C'])
  await expect(page.getByRole('dialog')).toHaveCount(0)
  await row('B').locator('.edit').focus()
  await page.keyboard.press('Alt+ArrowDown')
  await expect.poll(() => titles(page)).toEqual(['D', 'A', 'C', 'B'])
  // Ekran sunucudan önce güncellenir; yenilemeden önce kaydın bitmesi beklenir.
  const saved = async () => ((await entries(page)) as unknown as { title: string; position: number }[]).sort((a, b) => a.position - b.position).map((e) => e.title)
  await expect.poll(saved).toEqual(['D', 'A', 'C', 'B'])
  await reload(page)
  expect(await titles(page)).toEqual(['D', 'A', 'C', 'B'])
  // Tamamlanıp geri alınan yerini korur; önceki sıralama da geri alınabilir.
  await row('D').locator('.check').click()
  await expect.poll(() => titles(page)).toEqual(['A', 'C', 'B'])
  await page.keyboard.press('Control+z')
  await expect.poll(() => titles(page)).toEqual(['D', 'A', 'C', 'B'])
})

test('yüksek öncelik listede ve takvimde işaretlenir, tamamlanınca takvimden kalkar', async ({ page }) => {
  await add(page, { title: 'Önemli', start: `${day(2)}T10:00`, priority: 3 })
  await add(page, { title: 'Olağan', start: `${day(2)}T12:00`, priority: 2 })
  await add(page, { title: 'Listede', priority: 3 })
  await reload(page)
  await expect(page.locator('.item .urgent')).toHaveCount(1)
  await expect(page.locator('.task', { hasText: 'Listede' }).locator('.priority.p3')).toHaveText('Yüksek')
  await showView(page, 'Ay')
  const pill = page.locator('.pill', { hasText: 'Önemli' })
  await expect(pill).toHaveAccessibleName(/Yüksek öncelik/)
  await expect(page.locator('.pill .urgent')).toHaveCount(1)
  await pill.locator('.check').click()
  await expect(page.locator('.pill .urgent')).toHaveCount(0)
})

test('sıralanabilen görev takvime de sürüklenir', async ({ page }) => {
  for (const title of ['A', 'B']) await add(page, { title })
  await reload(page)
  const column = (await page.locator('.day').nth(3).boundingBox())!
  const from = (await page.locator('.task', { hasText: 'A' }).boundingBox())!
  await page.mouse.move(from.x + 90, from.y + 20)
  await page.mouse.down()
  await page.mouse.move(from.x + 90, from.y + 60, { steps: 3 })
  await page.mouse.move(column.x + 40, column.y + 14 * 64 + 6, { steps: 8 })
  await page.mouse.up()
  await expect(page.locator('.day').nth(3).locator('[data-id] time')).toHaveText('14:00–15:00')
  expect(await titles(page)).toEqual(['B'])
})

test('boş yerde sürüklemek o aralıkla yeni öğe açar', async ({ page }) => {
  const box = (await page.locator('.day').nth(2).boundingBox())!
  const y = (hour: number) => box.y + hour * 64
  const draw = async (a: number, b: number) => {
    await page.mouse.move(box.x + 40, y(a))
    await page.mouse.down()
    await page.mouse.move(box.x + 40, y(b), { steps: 6 })
  }
  const dialog = page.getByRole('dialog', { name: 'Yeni öğe' })
  const range = () => Promise.all(['Başlangıç', 'Bitiş'].map((n) => dialog.getByLabel(n, { exact: true }).first().inputValue()))
  await draw(10.03, 12.5)
  await expect(page.locator('.item.preview time')).toHaveText('10:00–12:30')
  await page.mouse.up()
  expect(await range()).toEqual(['10:00', '12:30'])
  await dialog.getByLabel('Başlık').fill('Çizilen')
  await dialog.getByRole('button', { name: 'Kaydet' }).click()
  await expect(page.locator('.day').nth(2).locator('[data-id] time')).toHaveText('10:00–12:30')

  await draw(15.1, 14) // yukarı
  await page.mouse.up()
  expect(await range()).toEqual(['14:00', '15:15'])
  await dialog.getByRole('button', { name: 'Vazgeç' }).click()
  await draw(14, 16)
  await page.keyboard.press('Escape')
  await page.mouse.up()
  await expect(dialog).toHaveCount(0)
  expect(await entries(page)).toHaveLength(1)
})

test('Ctrl+K uzaktaki öğeyi bulur ve gününü açar', async ({ page }) => {
  const far = await add(page, { title: 'Diş hekimi', start: `${shift(200)}T21:30` })
  const note = await add(page, { title: 'Evrak', note: 'pasaport yenile' })
  for (let i = 0; i < 9; i++) await add(page, { title: `Kalabalık ${i}`, start: `${shift(200)}T0${i}:00` })
  await reload(page)
  await showView(page, 'Ay')
  await page.getByPlaceholder('Yeni görev').click() // yazı alanındayken de açılır
  await page.keyboard.press('Control+k')
  await page.keyboard.type('dis hek')
  const options = page.getByRole('dialog', { name: 'Ara' }).getByRole('option')
  await expect(options).toHaveCount(1)
  await page.keyboard.press('Enter')
  await expect(page.locator('.more-panel .pill.selected')).toContainText('Diş hekimi') // hücreye sığmayan da bulunur
  await page.keyboard.press('Escape')
  await showView(page, 'Hafta')
  await page.getByRole('button', { name: 'Bugün', exact: true }).first().click()
  await page.keyboard.press('Control+k')
  await page.keyboard.type('hekimi')
  await options.first().click()
  await expect(page.locator(`.item.selected[data-id="${far}"]`)).toBeInViewport()
  await page.keyboard.press('Control+k')
  await page.keyboard.type('PASAPORT')
  await expect(options).toHaveCount(1)
  await page.keyboard.press('Enter')
  await expect(page.getByRole('dialog', { name: 'Öğeyi düzenle' }).getByLabel('Başlık')).toHaveValue('Evrak')
  for (const id of [far, note]) await api(page, 'DELETE', `/items/${id}`, { scope: 'all' })
  for (const e of await api<{ id: string }[]>(page, 'GET', '/search?q=kalabalik')) await api(page, 'DELETE', `/items/${e.id}`, { scope: 'all' })
})

test('düzenleme penceresinde Del siler; yazı kutusunda harf siler', async ({ page }) => {
  await add(page, { title: 'Silinecek' })
  await add(page, { title: 'Seri', start: `${today}T23:58`, recurrence: { freq: 'daily' } })
  await reload(page)
  const row = page.locator('.unscheduled .task', { hasText: 'Silinecek' })
  const dialog = page.getByRole('dialog', { name: 'Öğeyi düzenle' })
  await row.click()
  await dialog.getByLabel('Başlık').click()
  await page.keyboard.press('Home')
  await page.keyboard.press('Delete')
  await expect(dialog.getByLabel('Başlık')).toHaveValue('ilinecek')
  await dialog.getByRole('button', { name: 'Vazgeç' }).click()
  await row.click()
  await page.keyboard.press('Delete')
  await expect(dialog).toHaveCount(0)
  await expect(row).toHaveCount(0)
  await page.keyboard.press('Control+z')
  await expect(row).toHaveCount(1)

  await page.locator('.section.today .task', { hasText: 'Seri' }).click()
  await page.keyboard.press('Delete') // seride kapsam sorulur; vazgeçince pencere durur
  await page.getByRole('dialog', { name: 'Bu öğe tekrarlanıyor' }).getByRole('button', { name: 'Vazgeç' }).click()
  await expect(dialog).toBeVisible()
})

test('silinen öğe yenilemeden sonra Silinenler penceresinden geri gelir', async ({ page }) => {
  const id = await add(page, { title: 'Yanlış silinen', start: `${day(1)}T10:00` })
  await reload(page)
  await page.locator(`[data-id="${id}"]`).click()
  await page.keyboard.press('Delete')
  await expect(page.locator(`[data-id="${id}"]`)).toHaveCount(0)
  await reload(page)
  await expect(page.getByText('Silinenler')).toBeHidden()
  await page.locator('.menu summary').click()
  await page.getByRole('button', { name: 'Silinenler' }).click()
  await page.getByRole('button', { name: 'Yanlış silinen: Geri getir' }).click()
  await expect(page.locator('.trash li', { hasText: 'Yanlış silinen' })).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(page.locator(`[data-id="${id}"]`)).toHaveCount(1)
})

test.describe('telefonda', () => {
  test.use({ viewport: { width: 390, height: 780 }, hasTouch: true, isMobile: true })
  test('tutamaktan çekince sıralanır, satırdan kaydırmak sıralamaz', async ({ page }) => {
    for (const title of ['A', 'B', 'C']) await add(page, { title })
    await reload(page)
    await page.locator('.tabs').getByRole('button', { name: 'Görevler' }).tap()
    await page.waitForTimeout(450)
    const cdp = await page.context().newCDPSession(page)
    const drag = async (from: { x: number; y: number }) => {
      const to = (await page.locator('.unscheduled .task').first().boundingBox())!
      const touch = (type: 'touchStart' | 'touchMove' | 'touchEnd', y = 0) =>
        cdp.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [{ x: from.x, y }] })
      await touch('touchStart', from.y)
      for (let i = 1; i <= 8; i++) {
        await touch('touchMove', from.y + ((to.y + 5 - from.y) * i) / 8)
        await page.waitForTimeout(16)
      }
      await touch('touchEnd')
    }
    const last = page.locator('.unscheduled .task').last()
    const box = (await last.boundingBox())!
    await drag({ x: 150, y: box.y + 20 })
    await page.waitForTimeout(300)
    expect(await titles(page)).toEqual(['A', 'B', 'C'])
    const grip = (await last.locator('.grip').boundingBox())!
    await drag({ x: grip.x + grip.width / 2, y: grip.y + grip.height / 2 })
    await expect.poll(() => titles(page)).toEqual(['C', 'A', 'B'])
    await expect(page.getByRole('dialog')).toHaveCount(0)
  })
})

test('Yarın ve Tümü listeleri', async ({ page }) => {
  const tomorrow = fromDay(toDay(nowLocal()) + 1)
  await add(page, { title: 'Yarınki sunum', start: `${tomorrow}T10:00`, duration: 60 })
  await add(page, { title: 'Yarınki sınav', kind: 'event', start: `${tomorrow}T12:00`, duration: 60 })
  await add(page, { title: 'Yıllar sonra', start: '2031-05-01T10:00', duration: 60 })
  await add(page, { title: 'Tarihsiz' })
  await add(page, { title: 'Her gün', start: `${tomorrow}T08:00`, duration: 30, recurrence: { freq: 'daily', interval: 1, weekdays: null, until: '', count: 0 } })
  await reload(page)
  const list = (name: string) => page.locator(`.section.${name} .task-title`)
  await expect(list('tomorrow')).toHaveText(['Her gün', 'Yarınki sunum'])
  await expect(page.locator('.section.tomorrow .task', { hasText: 'sunum' })).toContainText('10:00–11:00')

  const all = page.locator('.section.all')
  await expect(all.locator('.task')).toHaveCount(0)
  await all.locator('h2 button').click()
  await expect(list('all')).toHaveText(['Her gün', 'Yarınki sunum', 'Yıllar sonra', 'Tarihsiz'])
  await expect(all.locator('.count')).toHaveText('4')
  await all.locator('.task', { hasText: 'Tarihsiz' }).locator('.check').click()
  await expect(list('all')).toHaveText(['Her gün', 'Yarınki sunum', 'Yıllar sonra'])
  await page.reload() // açık kaldığı hatırlanır
  await expect(list('all')).toHaveCount(3)
  await all.locator('h2 button').click()
  await expect(list('all').first()).toBeHidden()
})

test('teslimi bugün veya yarın olan saatsiz görev o günün listesindedir', async ({ page }) => {
  await add(page, { title: 'Saatli', start: `${today}T00:00`, duration: 1439 })
  await add(page, { title: 'Bugün teslim', deadline: today })
  await add(page, { title: 'Yarın teslim', deadline: `${shift(1)}T17:00` })
  await add(page, { title: 'Sonra teslim', deadline: shift(2) })
  await add(page, { title: 'Tarihsiz' })
  await reload(page)
  const list = (name: string) => page.locator(`.section.${name} .task-title`)
  const section = page.locator('.section.today')
  await expect(list('today')).toHaveText(['Bugün teslim', 'Saatli'])
  await expect(section.locator('.count')).toHaveText('2')
  await expect(section.locator('.next')).toContainText('Saatli')
  await expect(list('tomorrow')).toHaveText(['Yarın teslim'])
  await expect(list('unscheduled')).toHaveText(['Sonra teslim', 'Tarihsiz'])
  await expect(page.locator('.tasks')).not.toContainText('Invalid')

  await section.locator('.task', { hasText: 'Bugün teslim' }).locator('.check').click()
  await expect(list('today')).toHaveText(['Saatli'])
  await page.locator('.section.completed h2 button').click()
  await expect(list('completed')).toHaveText(['Bugün teslim'])
  await page.locator('.section.completed .check').click()
  await expect(list('today')).toHaveText(['Bugün teslim', 'Saatli'])

  // Listeden takvime sürüklenince saat kazanır.
  await showView(page, 'Gün')
  const from = (await section.locator('.task', { hasText: 'Bugün teslim' }).boundingBox())!
  const to = (await page.locator('.calendar').boundingBox())!
  await page.mouse.move(from.x + 60, from.y + 12)
  await page.mouse.down()
  await page.mouse.move(to.x + to.width / 2, to.y + to.height / 2, { steps: 10 })
  await page.mouse.up()
  await expect.poll(async () => (await entries(page)).find((e) => e.title === 'Bugün teslim')?.start).toContain(`${today}T`)
})
