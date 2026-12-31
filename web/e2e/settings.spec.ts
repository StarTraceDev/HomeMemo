import { expect, test } from '@playwright/test'

test('native settings preserve the current page on cancel and require sign-in after switching', async ({ page }) => {
  await page.addInitScript(() => {
    let calls = 0
    Object.assign(window, { go: { main: { Access: {
      async Begin() { return { code: 'locked' } },
      async Unlock() { return { code: 'ok', token: 'test' } },
      async Archive() { return { code: 'ok', archive: 'abcd1234'.repeat(4) } },
      async People() { return { code: 'ok', people: [] } },
      async Settings(token: string, english: boolean) {
        if (token !== 'test' || english !== (calls === 2)) throw new Error()
        return { code: ['cancelled', 'occupied', 'ok'][calls++] }
      },
      async Lock() { return { code: 'locked' } },
    } } } })
  })
  await page.goto('/')
  const settings = page.getByRole('button', { name: '设置', exact: true })
  await expect(settings).toHaveCount(0)
  await page.getByLabel('管理员密码').fill('example')
  await page.keyboard.press('Enter')
  await settings.click()
  await expect(page.getByRole('button', { name: '添加人物' })).toBeVisible()
  await settings.click()
  await expect(page.getByRole('alert')).toContainText('HomeMemo Data')
  await page.getByRole('button', { name: 'English' }).click()
  await page.getByRole('button', { name: 'Settings', exact: true }).click()
  await expect(page.getByRole('status')).toContainText('original folder')
  await expect(page.locator('#password')).toBeVisible()
  await expect(page.locator('.archive-nav')).toHaveCount(0)
})
