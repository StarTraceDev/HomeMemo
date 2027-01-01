// 录音导入与受控播放测试。Recording import and authorized playback tests.

import { preference } from './preferences'
import { expect, test } from '@playwright/test'

test('offline recordings retain failed items and allow playback, seeking and locking', async ({ page, context }) => {
  const wav = Buffer.alloc(32044, 128)
  wav.write('RIFF')
  wav.write('WAVEfmt ', 8)
  wav.write('data', 36)
  for (const [at, value] of [[4, 32036], [16, 16], [20, 65537], [24, 8000], [28, 8000], [32, 524289], [40, 32000]] as const) {
    wav.writeUInt32LE(value, at)
  }
  await page.route('**/recordings/*', async route => {
    const start = Number(route.request().headers().range?.match(/bytes=(\d+)-/)?.[1] ?? 0)
    await route.fulfill({ status: 206, contentType: 'audio/wav',
      headers: { 'Accept-Ranges': 'bytes', 'Content-Range': 'bytes ' + start + '-32043/32044' },
      body: route.request().url().includes('broken') ? Buffer.alloc(32044) : wav.subarray(start) })
  })
  await page.addInitScript(() => {
    let attempt = 0
    Object.assign(window, { go: { main: { Access: {
      async Begin() { return { code: 'locked' } },
      async Unlock() { return { code: 'ok', token: 'demo' } },
      async Archive() { return { code: 'ok', archive: 'abcd1234'.repeat(4) } },
      async People() { return { code: 'ok', people: [] } },
      async Lock() { return { code: 'locked' } },
      async Recordings() { return { code: 'ok', recordings: [] } },
      async ImportRecording() {
        return { code: 'ok', recording: { id: 'demo', name: '访谈.wav', size: 32044, reused: false } }
      },
      async PlayRecording() {
        return { code: 'ok', stream: '/recordings/' + (++attempt === 1 ? 'broken' : 'valid') + 'abcdefghijklmnopqrstuv.wav' }
      },
    } } } })
  })
  await page.goto('/')
  await context.setOffline(true)
  await page.getByLabel('管理员密码').fill('synthetic example')
  await page.keyboard.press('Enter')
  await page.getByRole('button', { name: '录音档案' }).click()
  await page.getByRole('button', { name: '选择录音' }).click()
  await page.getByRole('button', { name: /播放 访谈/ }).click()
  await expect(page.getByRole('alert')).toContainText('原件')
  await page.getByRole('button', { name: '重试' }).click()
  const audio = page.locator('audio')
  await expect.poll(() => audio.evaluate((a: HTMLAudioElement) => a.duration)).toBe(4)
  await audio.evaluate(async (a: HTMLAudioElement) => { await a.play() })
  await expect.poll(() => audio.evaluate((a: HTMLAudioElement) => a.currentTime)).toBeGreaterThan(0)
  await audio.evaluate((a: HTMLAudioElement) => { a.pause(); a.currentTime = 2 })
  await expect.poll(() => audio.evaluate((a: HTMLAudioElement) => a.paused && a.currentTime === 2)).toBe(true)
  await page.setViewportSize({ width: 320, height: 568 })
  await preference(page, 'English')
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(320)
  await page.getByRole('button', { name: 'Lock archive' }).click()
  await expect(audio).toHaveCount(0)
  await expect(page.getByText('访谈.wav')).toHaveCount(0)
})
