// 照片导入、列表与预览测试。Photo import, listing and previews tests.

import { preference } from './preferences'
import { expect, test } from '@playwright/test'

test('offline photo selection, disk failure, retry, duplicate and lock', async ({ page, context }) => {
  await page.addInitScript(() => {
    let count = 0
    let failed = false
    let failedLarge = false
    const photos: { id: string, name: string, width: number, height: number, size: number, reused: boolean }[] = []
    Object.assign(window, { go: { main: { Access: {
      async Begin() { return { code: 'locked' } },
      async Unlock() { return { code: 'ok', token: 'photo-key' } },
      async Archive() { return { code: 'ok', archive: 'abcd1234'.repeat(4) } },
      async People() { return { code: 'ok', people: [] } },
      async Lock() { return { code: 'locked' } },
      async Photos() { return { code: 'ok', photos: [...photos] } },
      async PhotoPreview(token: string, id: string, large: boolean) {
        if (token !== 'photo-key' || !photos.some(p => p.id === id)) return { code: 'locked' }
        if (!failed && !large) { failed = true; return { code: 'damagedPhoto' } }
        if (!failedLarge && large) { failedLarge = true; return { code: 'unavailable' } }
        const canvas = document.createElement('canvas')
        return { code: 'ok', image: canvas.toDataURL('image/jpeg').split(',')[1] }
      },
      async ImportPhoto(token: string) {
        if (token !== 'photo-key') return { code: 'locked' }
        count++
        if (count === 1) return { code: 'cancelled' }
        if (count === 2) return { code: 'noSpace' }
        const photo = { id: crypto.randomUUID(), name: '合照.png', width: 32, height: 24, size: 234, reused: count > 3 }
        photos.unshift(photo)
        return { code: 'ok', photo }
      },
    } } } })
  })
  await page.goto('/')
  await context.setOffline(true)
  await page.getByLabel('管理员密码').fill('synthetic example')
  await page.keyboard.press('Enter')
  await page.getByRole('button', { name: '照片档案' }).click()
  const button = page.getByRole('button', { name: '选择照片' })
  await button.focus()
  await page.keyboard.press('Enter')
  await expect(page.getByText('已取消选择')).toBeVisible()
  await button.click()
  await expect(page.getByRole('alert')).toContainText('空间不足')
  await button.click()
  await expect(page.getByText('原件已保存到本机')).toBeVisible()
  await button.click()
  await expect(page.getByRole('status')).toContainText('复用')
  await expect(page.getByText('合照.png')).toHaveCount(2)
  await expect(page.locator('.photos li img')).toHaveCount(1)
  await page.getByRole('button', { name: '重试' }).click()
  const buttons = page.getByRole('button', { name: /预览 合照/ })
  await expect(buttons).toHaveCount(2)
  await buttons.first().focus()
  await page.keyboard.press('Enter')
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', { name: '重试' }).click()
  await expect(dialog.locator('img')).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)
  await expect(buttons.first()).toBeFocused()
  await page.setViewportSize({ width: 320, height: 568 })
  await preference(page, 'English')
  await page.getByRole('button', { name: /Preview 合照/ }).first().click()
  await expect(dialog.locator('img')).toBeVisible()
  await dialog.getByRole('button', { name: 'Close' }).click()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(320)
  await page.getByRole('button', { name: 'Lock archive' }).click()
  await expect(page.getByText('合照.png')).toHaveCount(0)
})
