// 登录、锁定与会话入口测试。Sign-in, locking and session access tests.

import { preference } from './preferences'
import { expect, test } from '@playwright/test'

test('offline setup, protected view, lock and retry by keyboard', async ({ page, context }) => {
  await page.addInitScript(() => {
    let starting = true
    let active = false
    const access = {
      async Begin() {
        if (starting) {
          starting = false
          return { code: 'starting' }
        }
        return { code: 'setup' }
      },
      async Create(password: string, confirmation: string) {
        if (password !== confirmation) return { code: 'mismatch' }
        active = true
        return { code: 'ok', token: 'synthetic-session' }
      },
      async Recovery(_: string, action: string, value: string) {
        if (action === 'issue' && value === 'example autumn orchard') return { code: 'ok', recoveryCode: 'SYNTHETIC-OFFLINE-CODE' }
        if (action === 'activate' && value === 'SYNTHETIC-OFFLINE-CODE') { active = false; return { code: 'ok' } }
        return { code: 'denied' }
      },
      async Unlock(password: string) {
        active = password === 'example autumn orchard'
        return active ? { code: 'ok', token: 'synthetic-session' } : { code: 'denied' }
      },
      async Archive(token: string) {
        return active && token === 'synthetic-session'
          ? { code: 'ok', archive: 'abcd1234'.repeat(4) }
          : { code: 'locked' }
      },
      async Lock() {
        active = false
        return { code: 'locked' }
      },
    }
    Object.assign(window, { go: { main: { Access: access } } })
  })
  await page.goto('/')
  await context.setOffline(true)
  await expect(page.getByRole('heading', { name: '创建管理员' })).toBeVisible()
  const password = page.getByLabel('管理员密码', { exact: true })
  const confirm = page.getByLabel('确认密码')
  await password.fill('example autumn orchard')
  await page.keyboard.press('Tab')
  await expect(confirm).toBeFocused()
  await confirm.fill('other')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('alert')).toContainText('不一致')
  await password.fill('example autumn orchard')
  await confirm.fill('example autumn orchard')
  await page.keyboard.press('Enter')
  const click = (name: string) => page.getByRole('button', { name, exact: true }).click()
  await password.fill('example autumn orchard')
  await click('生成恢复码')
  await expect(page.getByText('SYNTHETIC-OFFLINE-CODE')).toBeVisible()
  await click('已保存，开始核对')
  await expect(page.getByText('SYNTHETIC-OFFLINE-CODE')).toHaveCount(0)
  const code = page.getByLabel('恢复码', { exact: true })
  await code.fill('invalid')
  await click('确认启用并锁定')
  await expect(page.getByRole('alert')).toContainText('验证失败')
  await expect(code).toHaveValue('')
  await code.fill('SYNTHETIC-OFFLINE-CODE')
  await click('确认启用并锁定')
  await expect(page.locator('#password')).toBeVisible()
  expect(await page.evaluate(() => JSON.stringify([localStorage, sessionStorage]))).not.toContain('SYNTHETIC-OFFLINE-CODE')
  await password.fill('example autumn orchard')
  await page.keyboard.press('Enter')
  await expect(page.getByText(/abcd1234/)).toBeVisible()
  await preference(page, 'English')
  await preference(page, 'Switch to dark theme')
  await expect(page.getByText(/abcd1234/)).toBeVisible()
  await page.getByRole('button', { name: 'Lock archive' }).focus()
  await page.keyboard.press('Enter')
  await expect(page.getByText(/abcd1234/)).toHaveCount(0)
  const login = page.getByLabel('Administrator password')
  await expect(login).toHaveValue('')
  await page.setViewportSize({ width: 320, height: 568 })
  await login.fill('wrong')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('alert')).toContainText('Incorrect')
  await expect(login).toHaveValue('')
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(320)
  await login.fill('example autumn orchard')
  await page.keyboard.press('Enter')
  await expect(page.getByText(/abcd1234/)).toBeVisible()
  expect(await page.evaluate(() => JSON.stringify([localStorage, sessionStorage]))).not.toMatch(/orchard|synthetic-session|abcd1234/)
})

test('a failed lock hides the archive and requires a confirmed restart of the session', async ({ page }) => {
  await page.addInitScript(() => {
    Object.assign(window, { go: { main: { Access: {
      async Begin() { return { code: 'locked' } },
      async Unlock() { return { code: 'ok', token: 'synthetic-session' } },
      async Archive() { return { code: 'ok', archive: 'a1234567'.repeat(4) } },
      async Lock() { throw new Error('synthetic failure') },
    } } } })
  })
  await page.goto('/')
  const login = page.getByLabel('管理员密码')
  await login.fill('synthetic example')
  await page.keyboard.press('Enter')
  await expect(page.getByText(/a1234567/)).toBeVisible()
  await page.getByRole('button', { name: '锁定档案' }).click()
  await expect(page.getByRole('alert')).toContainText('无法确认')
  await expect(page.getByText(/a1234567/)).toHaveCount(0)
  await expect(login).toHaveCount(0)
  await page.getByRole('button', { name: '重试' }).click()
  await expect(login).toHaveValue('')
})
