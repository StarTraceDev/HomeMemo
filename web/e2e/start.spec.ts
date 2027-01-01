// 离线启动与显示偏好测试。Offline startup and display preferences tests.

import { preference } from './preferences'
import { expect, test } from '@playwright/test'

test('keyboard controls work offline, persist, and never request remote assets', async ({ page, context }) => {
  const external: string[] = []
  await page.route('**/*', route => {
    const url = new URL(route.request().url())
    if (url.origin !== 'http://127.0.0.1:8787') {
      external.push(url.href)
      return route.abort()
    }
    return route.continue()
  })
  await page.goto('/')
  const root = page.locator('html')
  await expect(root).toHaveAttribute('lang', 'zh-Hans')
  await expect(page.getByRole('heading')).toHaveText('家忆空间')
  await expect(page.locator('header img')).toHaveJSProperty('naturalWidth', 128)
  await context.setOffline(true)
  await page.keyboard.press('Tab')
  await expect(page.locator('header button')).toBeFocused()
  await page.keyboard.press('Enter')
  await page.getByRole('button', { name: 'English' }).focus()
  await page.keyboard.press('Enter')
  await expect(root).toHaveAttribute('lang', 'en')
  await expect(page.locator('h1')).toHaveText('Family archive')
  await expect(page.getByText('Development preview')).toBeVisible()
  await page.keyboard.press('Tab')
  await expect(page.getByRole('button', { name: 'Switch to dark theme' })).toBeFocused()
  await page.keyboard.press('Space')
  await expect(root).toHaveAttribute('data-theme', 'dark')
  await context.setOffline(false)
  await page.reload()
  await expect(root).toHaveAttribute('lang', 'en')
  await expect(root).toHaveAttribute('data-theme', 'dark')
  await preference(page, '简体中文')
  await preference(page, '切换到浅色模式')
  await expect(root).toHaveAttribute('data-theme', 'light')
  await expect(page.getByText('开发预览')).toBeVisible()
  expect(external).toEqual([])
})

test('small screen and blocked storage still allow switching', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 568 })
  await page.addInitScript(() => {
    Object.defineProperty(window, 'localStorage', {
      get() { throw new DOMException('Storage disabled', 'SecurityError') },
    })
  })
  await page.goto('/')
  await preference(page, 'English')
  await expect(page.getByRole('heading')).toHaveText('Family archive')
  await preference(page, 'Switch to dark theme')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark')
  await expect(page.locator('footer')).toBeInViewport()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320)
})
