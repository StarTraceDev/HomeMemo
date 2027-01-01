// 合成音轨验证授权、试听、取消和保存。Use a generated stream without accessing a microphone.
import { expect, test } from '@playwright/test'

test.use({ launchOptions: {
  executablePath: process.env.CHROMIUM_PATH,
  args: ['--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream'],
} })

test('story narration stays local until save, supports a retake and file fallback', async ({ page }) => {
  await page.addInitScript(() => {
    const capture = navigator.mediaDevices.getUserMedia.bind(navigator.mediaDevices)
    let calls = 0
    Object.defineProperty(navigator.mediaDevices, 'getUserMedia', { value: async () => {
      if (++calls === 1) throw new DOMException('test', 'NotAllowedError')
      return capture({ audio: true })
    } })
    const library = { stories: [] as unknown[], media: [] as unknown[] }
    const id = crypto.randomUUID()
    let size = 0
    Object.assign(window, { go: { main: { Access: {
      async Begin() { return { code: 'locked' } },
      async Unlock() { return { code: 'ok', token: 'test' } },
      async Archive() { return { code: 'ok', archive: 'ab'.repeat(16) } },
      async People() { return { code: 'ok', people: [] } },
      async Stories() { return { code: 'ok', library: structuredClone(library) } },
      async Narration(_: string, ref: string, info: { size: number }, offset: number, bytes: string) {
        if (!ref) size = info.size
        document.body.dataset.upload = 'yes'
        return { code: 'ok', upload: { id, offset: offset + atob(bytes).length } }
      },
      async SaveStory(_: string, input: { narration: string }) {
        if (input.narration !== id || size <= 44) throw Error()
        const story = { ...input, assets: [id], id: crypto.randomUUID(), revision: 1 }
        library.stories.push(story)
        library.media.push({ id, name: 'voice.wav', format: 'wav' })
        return { code: 'ok', story }
      },
    } } } })
  })
  await page.goto('/')
  await page.getByLabel('管理员密码').fill('synthetic example')
  await page.keyboard.press('Enter')
  const click = (name: string) => page.getByRole('button', { name, exact: true }).click()
  await click('家庭故事')
  await click('写故事')
  await page.getByLabel('标题').fill('家书')
  await page.getByLabel('正文').fill('测试')
  await click('录一段讲述')
  await expect(page.getByRole('alert')).toContainText('麦克风权限')
  await expect(page.getByLabel('选择已有录音')).toBeVisible()
  await click('录一段讲述')
  await page.getByText('0:01').waitFor()
  await click('停止并试听')
  await expect(page.getByLabel('试听讲述')).toBeVisible()
  await click('重新录制')
  await click('取消录音')
  await expect(page.locator('body')).not.toHaveAttribute('data-upload', 'yes')
  await click('录一段讲述')
  await page.getByText('0:01').waitFor()
  await click('停止并试听')
  await expect(page.getByLabel('试听讲述')).toBeVisible()
  await click('保存故事')
  await expect(page.getByText(/voice.wav/)).toBeVisible()
})
