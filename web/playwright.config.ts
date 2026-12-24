import { defineConfig } from '@playwright/test'

// Dosyalar ayrı PORT'larla aynı anda koşturulabilir; her biri kendi sunucusunu açar.
const port = process.env.PORT ?? '5199'

export default defineConfig({
  testDir: 'e2e',
  outputDir: `test-results/${port}`,
  workers: 1, // testler aynı hesabı kullanır
  expect: { timeout: 3000 },
  use: {
    baseURL: `http://localhost:${port}`,
    channel: 'chrome',
    viewport: { width: 1360, height: 900 },
    locale: 'tr-TR',
    timezoneId: 'America/New_York', // uygulama cihazın saatine değil Türkiye saatine uyar
    contextOptions: { reducedMotion: 'reduce' },
    actionTimeout: 4000,
    screenshot: 'only-on-failure',
  },
  webServer: {
    command: `./e2e/server.sh ${port}`,
    url: `http://localhost:${port}`,
    timeout: 90_000,
    gracefulShutdown: { signal: 'SIGTERM', timeout: 3000 },
  },
})
