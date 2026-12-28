import { test as base, type Page } from '@playwright/test'
import { fromDay, monday, nowLocal, toDay } from '../src/time.ts'

const start = monday(toDay(nowLocal()))
/** Bu haftanın günü; 0 pazartesi. */
export const day = (index: number) => fromDay(start + index)

export async function api<T = { id: string }>(page: Page, method: string, path: string, body?: unknown): Promise<T> {
  return page.evaluate(
    async ([method, path, body]) => {
      const r = await fetch(`/api${path}`, {
        method: method as string,
        headers: { 'Content-Type': 'application/json' },
        body: body === undefined ? undefined : JSON.stringify(body),
      })
      if (!r.ok) throw new Error(`${path}: ${r.status} ${await r.text()}`)
      return r.json()
    },
    [method, path, body] as const,
  )
}

type Entry = { id: string; title: string; start: string; duration: number; done: boolean; occurrence: string }
export const entries = async (page: Page) =>
  (await api<{ entries: Entry[] }>(page, 'GET', `/view?from=${day(0)}&to=${day(7)}`)).entries

let cookies: Awaited<ReturnType<ReturnType<Page['context']>['cookies']>> = []

/** Her test giriş yapılmış ve boş bir hesapla başlar. */
export const test = base.extend({
  page: async ({ page }, use) => {
    if (cookies.length > 0) await page.context().addCookies(cookies)
    await page.goto('/')
    if (cookies.length === 0) {
      await page.getByLabel('E-posta').fill('test@example.com')
      await page.getByLabel('Parola', { exact: true }).fill('yalnızca test parolası')
      await page.getByRole('button', { name: 'Giriş yap' }).click()
      await page.locator('.month').waitFor()
      cookies = await page.context().cookies()
    }
    // Başka haftaya taşınmış öğeler de silinir; yoksa sonraki testin listelerinde görünürler.
    const left = await api<{ entries: Entry[]; all: Entry[] }>(page, 'GET', `/view?from=${day(-14)}&to=${day(48)}&all=1`)
    for (const id of new Set([...left.entries, ...left.all].map((e) => e.id))) {
      await api(page, 'DELETE', `/items/${id}`, { scope: 'all' })
    }
    await reload(page)
    await use(page)
  },
})

export async function add(page: Page, fields: Record<string, unknown>): Promise<string> {
  return (await api(page, 'POST', '/items', fields)).id
}

export async function showView(page: Page, name: 'Ay' | 'Hafta' | 'Gün') {
  await page.locator('.toolbar .segmented').getByText(name, { exact: true }).click()
}

/** Sayfayı yeniler ve hafta görünümünü açar. */
export async function reload(page: Page) {
  await page.reload()
  await showView(page, 'Hafta')
  await page.waitForLoadState('networkidle')
}

export async function grab(page: Page, selector: string) {
  const box = (await page.locator(selector).boundingBox())!
  const point = { x: box.x + box.width / 2, y: box.y + box.height / 2 }
  await page.mouse.move(point.x, point.y)
  await page.mouse.down()
  return point
}

/** Sabit hızda, gerçek zamanlı dikey hareket. */
export async function glide(page: Page, x: number, from: number, to: number, stepPx: number) {
  const direction = Math.sign(to - from)
  for (let y = from; (to - y) * direction > 0; y += stepPx * direction) {
    await page.mouse.move(x, y)
    await page.waitForTimeout(16)
  }
  await page.mouse.move(x, to)
}
