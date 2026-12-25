import { expect } from '@playwright/test'
import { add, day, reload, showView, test } from './helpers.ts'

const cell = (date: string) => `.cell[data-day="${Date.parse(date) / 86_400_000}"]`

test('kesilen ad, üzerine gelince takvimin dışına taşarak bütün görünür ve tıklamayı engellemez', async ({ page }) => {
  const long = 'Diferansiyel denklemler ödevinin son hali'
  await add(page, { title: long, start: `${day(6)}T10:00`, duration: 60 })
  await add(page, { title: 'Kısa', start: `${day(6)}T00:00`, allDay: true })
  await reload(page)
  await showView(page, 'Ay')
  const pill = page.locator('.cell .pill', { hasText: long })
  const peek = page.locator('.peek')

  await page.locator('.cell .pill', { hasText: 'Kısa' }).hover()
  await page.waitForTimeout(300)
  await expect(peek).toHaveCount(0)

  await pill.hover()
  await expect(peek).toContainText(long)
  expect(await pill.getAttribute('title')).toBeNull()
  const [from, box, pane] = [(await pill.boundingBox())!, (await peek.boundingBox())!, (await page.locator('.calendar-pane').boundingBox())!]
  expect(box.x).toBeCloseTo(from.x, 0)
  expect(box.y).toBeCloseTo(from.y, 0)
  expect(box.x + box.width).toBeGreaterThan(pane.x + pane.width)
  expect(await peek.locator('strong').evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)

  // Uzayan kısımda da açık kalır; oradan tıklanır, sürüklenir ve dışına çıkınca kapanır.
  const tail = { x: box.x + box.width - 5, y: box.y + box.height / 2 }
  await page.mouse.move(tail.x, tail.y, { steps: 5 })
  await page.waitForTimeout(400)
  await expect(peek).toHaveCount(1)
  await page.keyboard.press('Escape')
  await page.waitForTimeout(400)
  await expect(peek).toHaveCount(0)

  await pill.hover()
  await expect(peek).toHaveCount(1)
  await page.keyboard.press('Escape')
  await page.waitForTimeout(400)
  await expect(peek).toHaveCount(0) // fare altında dururken yeniden açılmaz
  await page.mouse.move(5, 5)
  await pill.hover()
  await expect(peek).toHaveCount(1)
  await page.mouse.move(tail.x, tail.y)
  await page.mouse.dblclick(tail.x, tail.y)
  const dialog = page.getByRole('dialog', { name: 'Öğeyi düzenle' })
  await expect(dialog.getByLabel('Başlık')).toHaveValue(long)
  await dialog.getByRole('button', { name: 'Vazgeç' }).click()
  await page.mouse.move(5, 5)
  await expect(peek).toHaveCount(0)

  await pill.hover()
  await expect(peek).toHaveCount(1)
  await peek.locator('.check').click()
  await expect(peek).toHaveClass(/done/)
  await expect(pill.locator('.check').first()).toHaveAttribute('aria-checked', 'true')
  await page.mouse.move(tail.x, tail.y)
  await page.mouse.down()
  const target = (await page.locator(cell(day(3))).boundingBox())!
  await page.mouse.move(target.x + 40, target.y + 60, { steps: 6 })
  await expect(peek).toHaveCount(0)
  await page.mouse.up()
  await expect(page.locator(cell(day(3)))).toContainText(long)
})

test.describe('öne çıkan ad, animasyonlar açıkken', () => {
  test.use({ contextOptions: { reducedMotion: 'no-preference' } })
  test('açılırken ve kapanırken aynı yoldan geçer, iz bırakmaz', async ({ page }) => {
    await add(page, { title: 'Diferansiyel denklemler ödevinin son hali', start: `${day(6)}T10:00`, duration: 60 })
    await reload(page)
    await showView(page, 'Ay')
    await page.waitForTimeout(500)
    // Her karede kutunun görünen bölümü; kutu yokken null.
    await page.evaluate(() => {
      const seen: (string | null)[] = ((window as unknown as { seen: unknown }).seen = [])
      const tick = () => {
        const el = document.querySelector('.peek')
        seen.push(el && `${el.classList.contains('closing') ? 'kapanır' : 'açılır'} ${getComputedStyle(el).clipPath}`)
        requestAnimationFrame(tick)
      }
      tick()
    })
    await page.locator('.cell .pill').hover()
    await page.waitForTimeout(600)
    await page.mouse.move(5, 5)
    await expect(page.locator('.peek')).toHaveCount(0)
    const seen = await page.evaluate(() => (window as unknown as { seen: (string | null)[] }).seen)
    for (const phase of ['açılır', 'kapanır']) expect(new Set(seen.filter((s) => s?.startsWith(phase))).size).toBeGreaterThan(3)
  })
})
