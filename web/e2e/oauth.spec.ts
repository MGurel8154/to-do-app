import { expect } from '@playwright/test'
import { test } from './helpers.ts'

const back = 'https://claude.ai/api/mcp/auth_callback'
const challenge = 'E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM'

test('uygulama izinle bağlanır, listede görünür ve bağlantısı kesilir', async ({ page, request, browser, baseURL }) => {
  const made = await request.post('/oauth/register', { data: { client_name: 'Claude', redirect_uris: [back], token_endpoint_auth_method: 'none' } })
  const { client_id } = await made.json()
  const link = `/oauth/authorize?${new URLSearchParams({ response_type: 'code', client_id, redirect_uri: back, code_challenge: challenge, code_challenge_method: 'S256', state: 'abc' })}`

  // Girişi olmayan önce giriş yapar, sonra aynı izin ekranına varır.
  const guest = await (await browser.newContext({ baseURL, locale: 'tr-TR' })).newPage()
  await guest.route(`${back}*`, (route) => route.fulfill({ body: 'dönüldü' }))
  await guest.goto(link)
  await guest.getByLabel('E-posta').fill('test@example.com')
  await guest.getByLabel('Parola', { exact: true }).fill('yalnızca test parolası')
  await guest.getByRole('button', { name: 'Giriş yap' }).click()
  await expect(guest.getByText('claude.ai', { exact: true })).toBeVisible()
  await expect(guest.getByText('test@example.com')).toBeVisible()
  await guest.getByRole('button', { name: 'Reddet' }).click()
  await guest.waitForURL(/error=access_denied/)

  await page.route(`${back}*`, (route) => route.fulfill({ body: 'dönüldü' }))
  await page.goto(link)
  await page.getByRole('button', { name: 'İzin ver', exact: true }).click()
  await page.waitForURL(/code=/)
  const answer = new URL(page.url()).searchParams
  expect(answer.get('state')).toBe('abc')
  expect(answer.get('iss')).toBe(baseURL)
  const token = await request.post('/oauth/token', {
    form: { grant_type: 'authorization_code', client_id, code: answer.get('code')!, code_verifier: 'dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk' },
  })
  const { access_token } = await token.json()
  const list = () =>
    request
      .post('/mcp', { headers: { Authorization: `Bearer ${access_token}`, Accept: 'application/json, text/event-stream' }, data: { jsonrpc: '2.0', id: 1, method: 'tools/list' } })
      .then((r) => r.status())
  expect(await list()).toBe(200)

  await page.goto('/')
  await page.locator('.menu summary').click()
  await page.getByRole('button', { name: 'Hesap ayarları' }).click()
  await page.locator('summary', { hasText: 'Bağlı uygulamalar' }).click()
  await expect(page.getByLabel('Bağlantı adresi')).toHaveValue(`${baseURL}/mcp`)
  await page.getByRole('button', { name: 'Claude: Bağlantıyı kes' }).click()
  await expect(page.getByRole('button', { name: 'Claude: Bağlantıyı kes' })).toHaveCount(0)
  expect(await list()).toBe(401)
})

test('tanınmayan istek hiçbir yere yönlendirmez', async ({ page }) => {
  await page.goto('/oauth/authorize?client_id=yok&redirect_uri=https://kotu.example/')
  await expect(page.getByRole('alert')).toContainText('geçerli değil')
  await expect(page.getByRole('button', { name: 'İzin ver', exact: true })).toHaveCount(0)
})
