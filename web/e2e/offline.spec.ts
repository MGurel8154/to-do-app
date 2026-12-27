import { expect, type Page } from '@playwright/test'
import { nowLocal } from '../src/time.ts'
import { add, entries, test } from './helpers.ts'

const today = nowLocal().slice(0, 10)

const saved = (page: Page) =>
  page.evaluate(async () => {
    const snapshot = await caches.match('/offline/snapshot')
    const shell = await caches.match('/')
    return shell && snapshot ? ((await snapshot.json()).view.entries as { title: string }[]).map((e) => e.title) : null
  })

test('internet yokken son kopya açılır, değişiklik yapılamaz, bağlantı gelince düzelir', async ({ page, context }) => {
  await add(page, { title: 'Diş hekimi', start: `${today}T00:00`, duration: 1439 })
  await page.evaluate(() => navigator.serviceWorker.ready.then(() => undefined))
  await page.reload()
  await expect.poll(() => saved(page)).toEqual(['Diş hekimi'])
  // Değişiklik kopyaya hemen yansır.
  await page.getByPlaceholder('Yeni görev').fill('Süt al')
  await page.keyboard.press('Enter')
  await expect.poll(() => saved(page).then((t) => t?.sort())).toEqual(['Diş hekimi', 'Süt al'])

  await context.setOffline(true)
  await page.reload()
  const banner = page.locator('.offline')
  await expect(banner).toContainText('Çevrimdışı.')
  await expect(page.locator('.section.today')).toContainText('Diş hekimi')
  await expect(page.locator('.month')).toContainText('Diş hekimi')

  const input = page.getByPlaceholder('Yeni görev')
  await input.fill('Kaybolmasın')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('status')).toContainText('Değişiklik kaydedilmedi')
  await expect(input).toHaveValue('Kaybolmasın')
  await page.locator('.section.today .check').click()
  await expect(page.locator('.section.today .task.done')).toHaveCount(0)

  await context.setOffline(false)
  await expect(banner).toBeHidden()
  await page.keyboard.press('Escape')
  expect((await entries(page)).map((e) => [e.title, e.done]).sort()).toEqual([['Diş hekimi', false], ['Süt al', false]])
})

test('çıkış yapınca cihazdaki kopya silinir', async ({ page, browser, baseURL }) => {
  // Ortak oturum kapanmasın diye ayrı tarayıcı bağlamı kullanılır.
  const other = await (await browser.newContext({ baseURL, locale: 'tr-TR' })).newPage()
  await other.goto('/')
  await other.getByLabel('E-posta').fill('test@example.com')
  await other.getByLabel('Parola', { exact: true }).fill('yalnızca test parolası')
  await other.getByRole('button', { name: 'Giriş yap' }).click()
  await other.locator('.month').waitFor()
  await expect.poll(() => saved(other)).not.toBeNull()
  await other.locator('.menu summary').click()
  await other.getByRole('button', { name: 'Çıkış yap' }).click()
  await other.getByRole('button', { name: 'Giriş yap' }).waitFor()
  await expect.poll(() => other.evaluate(async () => Boolean(await caches.match('/offline/snapshot')))).toBe(false)
  await expect(page.locator('.month, .calendar').first()).toBeVisible()
})
