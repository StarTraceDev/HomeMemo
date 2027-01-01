// 只读阅读包导出测试。Offline reading copy export tests.

import { expect, test } from '@playwright/test'

test('offline reader requires fresh consent and only exports checked attachments', async ({ page }) => {
  await page.addInitScript(() => {
    const media = [{ id: 'photo', name: '合照.png', format: 'png' }, { id: 'voice', name: '口述.wav', format: 'wav' }]
    const story = { id: 'a', revision: 2, title: '厨房', date: '', place: '', narrator: '', body: '合家欢', assets: ['photo', 'voice'], people: [], tags: [] }
    let first = true
    Object.assign(window, { go: { main: { Access: {
      async Begin() { return { code: 'locked' } },
      async Unlock() { return { code: 'ok', token: 'demo' } },
      async Archive() { return { code: 'ok', archive: 'abcd1234'.repeat(4) } },
      async People() { return { code: 'ok', people: [] } },
      async Relationships() { return { code: 'ok', relationships: [] } },
      async Stories() { return { code: 'ok', library: { stories: [story, { ...story, id: 'b', title: '其他' }], media } } },
      async PlayRecording() { return { code: 'ok', stream: '/recordings/abcdefghijklmnopqrst.wav' } },
      async ExportReader(token: string, request: { confirmed: boolean, stories: unknown[], audio: Record<string, string> }) {
        if (token !== 'demo' || !request.confirmed || JSON.stringify(request.stories) !== JSON.stringify([{ id: 'a', revision: 2, assets: ['voice'] }])
          || Object.keys(request.audio).join() !== 'voice' || atob(request.audio.voice ?? '').length !== 32000) return { code: 'readerSelection' }
        if (first) { first = false; return { code: 'cancelled' } }
        return { code: 'ok', readerFolder: 'HomeMemo-abcdefghijkl' }
      },
    } } } })
  })
  await page.route('**/recordings/*.wav', route => {
    const wav = Buffer.alloc(32044)
    wav.write('RIFF'); wav.writeUInt32LE(32036, 4); wav.write('WAVEfmt ', 8)
    wav.writeUInt32LE(16, 16); wav.writeUInt16LE(1, 20); wav.writeUInt16LE(1, 22)
    wav.writeUInt32LE(16000, 24); wav.writeUInt32LE(32000, 28)
    wav.writeUInt16LE(2, 32); wav.writeUInt16LE(16, 34); wav.write('data', 36); wav.writeUInt32LE(32000, 40)
    return route.fulfill({ contentType: 'audio/wav', body: wav })
  })
  await page.goto('/')
  await page.getByLabel('管理员密码').fill('synthetic example')
  await page.keyboard.press('Enter')
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  await button('家庭故事').click()
  await button('导出阅读包').click()
  const submit = button('选择保存位置')
  await expect(submit).toBeDisabled()
  await page.getByLabel('厨房').check()
  const consent = page.getByLabel(/无法撤回/)
  await consent.check()
  await page.getByLabel(/口述.wav/).check()
  await expect(consent).not.toBeChecked()
  await expect(submit).toBeDisabled()
  await consent.check()
  await submit.click()
  await expect(page.getByText('已取消选择')).toBeVisible()
  await consent.check()
  await submit.click()
  await expect(page.getByText(/HomeMemo-abcdefghijkl\/index.html/)).toBeVisible()
})
