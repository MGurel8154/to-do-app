import { expect, type Page } from '@playwright/test'
import { add, day, entries, grab, reload, test } from './helpers.ts'

/** Takvimde boş bir ana tıklar. */
async function clickAt(page: Page, column: number, hour: number) {
  const box = (await page.locator('.day').nth(column).boundingBox())!
  await page.mouse.click(box.x + box.width / 2, box.y + hour * 64 + 4)
}

test('kopyala, yapıştır, sil ve art arda geri al', async ({ page }) => {
  const id = await add(page, { title: 'Spor', start: `${day(0)}T10:05`, duration: 75, subtasks: [{ title: 'Isınma', done: true }] })
  await reload(page)
  await page.locator(`[data-id="${id}"] .check`).click()
  await page.locator(`[data-id="${id}"]`).click()
  await page.keyboard.press('Control+c')
  await clickAt(page, 3, 14)
  await page.keyboard.press('Control+v')
  const copy = page.locator('.day').nth(3).locator('[data-id]')
  await expect(copy.locator('time')).toHaveText('14:00–15:15')
  await expect(copy).not.toHaveClass(/done/)

  await copy.click()
  await page.keyboard.press('Delete')
  await expect(copy).toHaveCount(0)
  await page.keyboard.press('Control+z')
  await expect(copy).toHaveCount(1)
  await page.keyboard.press('Control+z')
  await expect(copy).toHaveCount(0)
  await page.keyboard.press('Control+z')
  await expect(page.locator(`[data-id="${id}"]`)).not.toHaveClass(/done/)
  expect(await entries(page)).toHaveLength(1)
})

test('saatsiz görev eklenir, takvime sürüklenir', async ({ page }) => {
  await page.getByPlaceholder('Yeni görev').fill('Fatura öde')
  await page.keyboard.press('Enter')
  const row = page.locator('.task', { hasText: 'Fatura öde' })
  await expect(row).toHaveCount(1)
  await grab(page, '.task-title')
  await expect(page.locator('.ghost')).toHaveCount(0)
  const box = (await page.locator('.day').nth(6).boundingBox())!
  await page.mouse.move(500, 400, { steps: 4 })
  await page.mouse.move(box.x + 40, box.y + 15 * 64 + 6, { steps: 8 })
  await page.mouse.up()
  await expect(page.locator('.day').nth(6).locator('[data-id] time')).toHaveText('15:00–16:00')
  await expect(row).toHaveCount(0)
})

test('saatsiz görev takvime konmadan tamamlanır', async ({ page }) => {
  await add(page, { title: 'Ekmek al' })
  await reload(page)
  await page.locator('.task .check').click()
  await expect(page.locator('.section.completed')).toContainText('Ekmek al')
  expect((await entries(page))[0].done).toBe(true)
})

test('seride yalnızca bir gün ve sonrakiler ayrı ayrı taşınır', async ({ page }) => {
  await add(page, { title: 'İlaç', start: `${day(0)}T10:00`, duration: 60, recurrence: { freq: 'daily' } })
  await reload(page)
  const starts = async () => (await entries(page)).map((e) => e.start.slice(11)).sort()
  const cell = (n: number) => `[data-occurrence="${day(n)}"]`

  let p = await grab(page, cell(1))
  await page.mouse.move(p.x, p.y + 64, { steps: 4 })
  await page.mouse.up()
  await page.getByRole('button', { name: 'Yalnızca bu' }).click()
  await expect.poll(starts).toEqual(['10:00', '10:00', '10:00', '10:00', '10:00', '10:00', '11:00'])

  p = await grab(page, cell(4))
  await page.mouse.move(p.x, p.y + 128, { steps: 4 })
  await page.mouse.up()
  await page.getByRole('button', { name: 'Bu ve sonrakiler' }).click()
  await expect.poll(starts).toEqual(['10:00', '10:00', '10:00', '11:00', '12:00', '12:00', '12:00'])

  await page.keyboard.press('Control+z')
  await page.keyboard.press('Control+z')
  await expect.poll(starts).toEqual(Array(7).fill('10:00'))
})

test('formdan tekrarlı görev kurulur, vazgeçilen değişiklik uygulanmaz', async ({ page }) => {
  const box = (await page.locator('.day').nth(1).boundingBox())!
  await page.mouse.dblclick(box.x + 40, box.y + 10 * 64 + 4)
  const dialog = page.getByRole('dialog', { name: 'Yeni öğe' })
  await dialog.getByLabel('Başlık').fill('Ders')
  await dialog.getByLabel('Başlangıç', { exact: true }).fill('10:05')
  await dialog.getByLabel('Tekrar', { exact: true }).selectOption('weekly')
  await dialog.getByText('Per', { exact: true }).click()
  await dialog.getByRole('button', { name: 'Alt görev ekle' }).click()
  await page.keyboard.type('Defter')
  await dialog.getByRole('button', { name: 'Kaydet' }).click()
  await expect(page.locator('[data-id]')).toHaveCount(2)
  await expect(page.locator('.day').nth(3).locator('[data-id] time')).toHaveText('10:05–11:05')

  await page.locator('[data-id]').first().dblclick()
  await page.getByLabel('Başlık').fill('Başka')
  await page.getByRole('button', { name: 'Kaydet' }).click()
  await page.getByRole('dialog', { name: 'Bu öğe tekrarlanıyor' }).getByRole('button', { name: 'Vazgeç' }).click()
  await page.getByRole('dialog', { name: 'Öğeyi düzenle' }).getByRole('button', { name: 'Vazgeç' }).click()
  expect((await entries(page)).map((e) => e.title)).toEqual(['Ders', 'Ders'])
})

test('deadline takvimde görünür ve oradan tamamlanır', async ({ page }) => {
  await add(page, { title: 'Rapor', deadline: day(6) })
  await add(page, { title: 'Başvuru', deadline: `${day(6)}T12:30` })
  await add(page, { title: 'Eski iş', deadline: '2020-01-01' })
  await reload(page)
  await expect(page.locator('.chip.deadline')).toContainText('Rapor')
  await expect(page.locator('.deadline-line')).toContainText('12:30 Başvuru')
  await expect(page.locator('.section.overdue')).toContainText('Eski iş')
  await page.locator('.chip .check').click()
  await expect(page.locator('.chip')).toHaveClass(/done/)
})

test('.ics önizlenir, aktarılır ve ikinci kez kopya oluşturmaz', async ({ page }) => {
  const date = day(2).replaceAll('-', '')
  const text = `BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:e2e\r\nSUMMARY:Diş hekimi\r\nDTSTART;TZID=Europe/Istanbul:${date}T150000\r\nDTEND;TZID=Europe/Istanbul:${date}T160000\r\nEND:VEVENT\r\nBEGIN:VEVENT\r\nUID:bad\r\nSUMMARY:Garip tekrar\r\nDTSTART:${date}T100000Z\r\nRRULE:FREQ=MONTHLY;BYDAY=1TU\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n`
  const file = { name: 'takvim.ics', mimeType: 'text/calendar', buffer: Buffer.from(text) }
  const open = async () => {
    await page.locator('.menu summary').click()
    await page.getByRole('button', { name: '.ics aktar' }).click()
    await page.locator('input[type=file]').setInputFiles(file)
  }
  await open()
  await expect(page.locator('.report')).toContainText('Garip tekrar')
  await page.getByRole('button', { name: '1 etkinliği aktar' }).click()
  await expect(page.locator('.day').nth(2).locator('[data-id]')).toContainText('Diş hekimi')
  await open()
  await expect(page.locator('.report')).toContainText('1 etkinlik zaten aktarılmış')
  await expect(page.getByRole('button', { name: '0 etkinliği aktar' })).toBeDisabled()
})

test('kategori oluşturulur ve öğeye atanır', async ({ page }) => {
  const id = await add(page, { title: 'Sunum', start: `${day(0)}T09:00` })
  await reload(page)
  await page.locator(`[data-id="${id}"]`).dblclick()
  await page.getByRole('dialog').getByRole('button', { name: 'Kategorileri düzenle' }).click()
  const dialog = page.getByRole('dialog', { name: 'Kategoriler' })
  const count = await dialog.getByLabel('Kategori adı').count()
  await dialog.getByLabel('Kategori adı').last().fill('Kulüp')
  await dialog.locator('.swatches').last().getByTitle('Kırmızı').click()
  await dialog.getByRole('button', { name: 'Ekle', exact: true }).click()
  await expect(dialog.getByLabel('Kategori adı')).toHaveCount(count + 1)
  await dialog.getByRole('button', { name: 'Kapat', exact: true }).click()
  await page.getByLabel('Kategori', { exact: true }).selectOption({ label: 'Kulüp' })
  await page.getByRole('button', { name: 'Kaydet' }).click()
  await expect(page.locator(`[data-id="${id}"]`)).toHaveClass(/red/)
})

test('uzun tüm gün başlıkları gün adlarını sütunlardan kaydırmaz', async ({ page }) => {
  for (let i = 0; i < 7; i++) await add(page, { title: 'Çok uzun bir teslim başlığı '.repeat(3), deadline: day(3) })
  await reload(page)
  for (const n of [0, 3, 6]) {
    const column = (await page.locator('.day').nth(n).boundingBox())!
    const name = (await page.locator('.day-names > div').nth(n).boundingBox())!
    const strip = (await page.locator('.all-day-cells > div').nth(n).boundingBox())!
    expect(Math.abs(name.x - column.x)).toBeLessThan(1)
    expect(Math.abs(strip.x - column.x)).toBeLessThan(1)
  }
})
