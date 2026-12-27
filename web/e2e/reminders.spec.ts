import { expect, type Page } from '@playwright/test'
import { nowLocal } from '../src/time.ts'
import { add, entries, reload, test } from './helpers.ts'

const today = nowLocal().slice(0, 10)

const openDialog = async (page: Page) => {
  await page.locator('.menu summary').click()
  await page.getByRole('button', { name: 'Bildirimler' }).click()
}
const counts = async (page: Page) =>
  ((await entries(page)) as unknown as { title: string; reminders: unknown[] }[]).map((e) => `${e.title}:${e.reminders.length}`).sort()

test('yeni öğe son eklenenin hatırlatmalarıyla açılır; sıfırlanınca boş gelir', async ({ page }) => {
  await add(page, { title: 'A', start: `${today}T10:00`, reminders: [{ anchor: 'start', minutes: 10 }, { anchor: 'start', minutes: 1440 }] })
  await reload(page)
  await page.getByPlaceholder('Yeni görev').fill('B')
  await page.keyboard.press('Enter')
  await expect.poll(() => counts(page)).toEqual(['A:2', 'B:2'])
  await openDialog(page)
  await page.getByRole('button', { name: 'Gelecekteki görev/etkinlikler için hatırlatmaları sıfırla' }).click()
  await expect(page.getByRole('dialog')).toContainText('Sıfırlandı')
  await page.getByRole('dialog').getByRole('button', { name: 'Kapat', exact: true }).click()
  await page.getByPlaceholder('Yeni görev').fill('C')
  await page.keyboard.press('Enter')
  await expect.poll(() => counts(page)).toEqual(['A:2', 'B:2', 'C:0'])
})

test('bütün hatırlatmalar onayla kaldırılır ve geri alınır', async ({ page }) => {
  for (const title of ['A', 'B']) await add(page, { title, start: `${today}T10:00`, reminders: [{ anchor: 'start', minutes: 10 }] })
  await reload(page)
  await openDialog(page)
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: 'Bütün hatırlatmaları kaldır' }).click()
  await expect(dialog).toContainText('2 öğenin hatırlatmaları kaldırılacak')
  await dialog.getByRole('button', { name: 'Vazgeç' }).click()
  expect(await counts(page)).toEqual(['A:1', 'B:1'])
  await dialog.getByRole('button', { name: 'Bütün hatırlatmaları kaldır' }).click()
  await dialog.getByRole('button', { name: 'Hepsini kaldır' }).click()
  await expect(dialog).toBeHidden()
  await expect.poll(() => counts(page)).toEqual(['A:0', 'B:0'])
  await page.getByRole('status').getByRole('button', { name: 'Geri al' }).click()
  await expect.poll(() => counts(page)).toEqual(['A:1', 'B:1'])
})
