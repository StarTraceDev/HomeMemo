// 视频原件与预览访问测试。Video originals and preview access tests.

import { preference } from './preferences'
import { expect, test } from '@playwright/test'

test('offline video import queues previews, retries failures and plays authorized streams', async ({ page, context }) => {
  let streamURL = ''
  page.on('request', request => {
    if (request.url().includes('/videos/')) streamURL = request.url()
  })
  await page.route('**/videos/*', async route => {
    const start = Number(route.request().headers().range?.match(/bytes=(\d+)-/)?.[1] ?? 0)
    const body = Buffer.from('00000018ftypisom', 'ascii')
    await route.fulfill({
      status: 206, contentType: 'video/mp4',
      headers: { 'Accept-Ranges': 'bytes', 'Content-Range': 'bytes ' + start + '-' + (body.length - 1) + '/' + body.length },
      body: body.subarray(start),
    })
  })
  await page.addInitScript(() => {
    type Item = {
      id: string, name: string, format: string, size: number, width: number, height: number,
      durationMs: number, state: string, progress: number, error: string,
      poster: boolean, preview: boolean, reused: boolean, broken?: boolean, hold?: boolean,
    }
    const items: Item[] = []
    let imports = 0
    let polls = 0
    Object.assign(window, { go: { main: { Access: {
      async Begin() { return { code: 'locked' } },
      async Unlock() { return { code: 'ok', token: 'video-key' } },
      async Archive() { return { code: 'ok', archive: 'abcd1234'.repeat(4) } },
      async People() { return { code: 'ok', people: [] } },
      async Lock() { return { code: 'locked' } },
      async Videos(token: string) {
        if (token !== 'video-key') return { code: 'locked' }
        polls++
        for (const item of items) {
          if (item.state !== 'queued' && item.state !== 'running') continue
          if (item.broken) {
            item.state = 'failed'
            item.error = 'videoUnreadable'
            item.progress = 0
            continue
          }
          if (item.hold) continue
          if (item.state === 'queued') {
            item.state = 'running'
            item.progress = 40
          } else if (polls % 2 === 0) {
            item.state = 'done'
            item.progress = 100
            item.preview = true
            item.poster = true
            item.width = 640
            item.height = 360
            item.durationMs = 2000
          }
        }
        return { code: 'ok', videos: items.map(item => ({ ...item })) }
      },
      async ImportVideo(token: string) {
        if (token !== 'video-key') return { code: 'locked' }
        imports++
        const video: Item = {
          id: crypto.randomUUID(), name: imports === 1 ? '家庭录像.mp4' : imports === 2 ? '坏视频.mp4' : '待取消.mp4',
          format: 'mp4', size: 32484, width: 0, height: 0, durationMs: 0,
          state: 'queued', progress: 0, error: '', poster: false, preview: false, reused: false,
          broken: imports === 2, hold: imports === 3,
        }
        items.unshift(video)
        return { code: 'ok', video: { ...video } }
      },
      async VideoPoster(token: string, id: string) {
        if (token !== 'video-key') return { code: 'locked' }
        const item = items.find(v => v.id === id)
        if (!item?.poster) return { code: 'previewPending' }
        const canvas = document.createElement('canvas')
        return { code: 'ok', image: canvas.toDataURL('image/jpeg').split(',')[1] }
      },
      async PlayVideo(token: string, id: string) {
        if (token !== 'video-key' || !items.some(v => v.id === id)) return { code: 'locked' }
        return { code: 'ok', stream: '/videos/' + 'a'.repeat(26) + '.mp4' }
      },
      async CancelVideo(token: string, id: string) {
        if (token !== 'video-key') return { code: 'locked' }
        const item = items.find(v => v.id === id)
        if (item && (item.state === 'queued' || item.state === 'running')) {
          item.state = 'cancelled'
          item.progress = 0
        }
        return { code: 'ok', video: { ...item } }
      },
      async RetryVideo(token: string, id: string) {
        if (token !== 'video-key') return { code: 'locked' }
        const item = items.find(v => v.id === id)
        if (item && (item.state === 'failed' || item.state === 'cancelled')) {
          item.state = 'queued'
          item.error = ''
          item.progress = 0
          item.hold = false
          item.broken = false
        }
        return { code: 'ok', video: { ...item } }
      },
    } } } })
  })
  await page.goto('/')
  await context.setOffline(true)
  await page.getByLabel('管理员密码').fill('synthetic example')
  await page.keyboard.press('Enter')
  await page.getByRole('button', { name: '视频档案' }).click()
  // 导入后先排队，再显示进度，最终就绪并出现海报与播放按钮。
  await page.getByRole('button', { name: '选择视频' }).click()
  await expect(page.getByText('家庭录像.mp4')).toBeVisible()
  await expect(page.getByText('预览已就绪')).toBeVisible()
  await expect(page.locator('.videos img.video-poster')).toHaveCount(1)
  await page.getByRole('button', { name: /播放视频 家庭录像/ }).click()
  // 播放器只请求授权接口签发的预览路径；不可解码时在条目内提示并可重试。
  await expect(page.getByRole('alert')).toContainText('无法播放这段视频预览')
  expect(streamURL).toMatch(/^http:\/\/127\.0\.0\.1:8787\/videos\/[a-z]+\.mp4$/u)
  // 损坏的视频可定位到条目并重试，不影响已就绪的视频。
  await page.getByRole('button', { name: '选择视频' }).click()
  const brokenItem = page.locator('.videos li', { hasText: '坏视频.mp4' })
  await expect(brokenItem).toBeVisible()
  await expect(brokenItem.getByRole('alert')).toContainText('无法读取视频内容')
  await page.getByRole('button', { name: /重试 坏视频/ }).click()
  await expect(brokenItem.getByText('预览已就绪')).toBeVisible()
  await expect(page.getByText('预览已就绪')).toHaveCount(2)
  // 排队中的任务可以取消，取消后仍可重试。
  await page.getByRole('button', { name: '选择视频' }).click()
  await expect(page.getByText('待取消.mp4')).toBeVisible()
  await page.getByRole('button', { name: /取消生成 待取消/ }).click()
  await expect(page.getByText('已取消生成预览，原件已保存。')).toBeVisible()
  await page.getByRole('button', { name: /重试 待取消/ }).click()
  await expect(page.getByText('预览已就绪')).toHaveCount(3)
  // 窄屏英文不横向溢出，锁定后卸载列表和播放器。
  await page.setViewportSize({ width: 320, height: 568 })
  await preference(page, 'English')
  await expect(page.getByRole('button', { name: /Play video/ }).first()).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(320)
  await page.getByRole('button', { name: 'Lock archive' }).click()
  await expect(page.getByText('家庭录像.mp4')).toHaveCount(0)
  await expect(page.locator('video')).toHaveCount(0)
})
