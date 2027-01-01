import { defineConfig } from '@playwright/test'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const baseURL = 'http://127.0.0.1:8787'

export default defineConfig({
  testDir: './e2e',
  outputDir: join(tmpdir(), 'homememo-e2e', String(process.pid)),
  use: {
    baseURL,
    launchOptions: { executablePath: process.env.CHROMIUM_PATH },
  },
  webServer: {
    command: 'go run -tags sqlite_fts5 ./cmd/homememo',
    cwd: '..',
    url: baseURL,
    reuseExistingServer: false,
    timeout: 90_000,
  },
})
