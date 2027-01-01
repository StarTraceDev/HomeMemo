// 备份检查与恢复前验证测试。Backup inspection and restore validation tests.

import { expect, test } from '@playwright/test'

test('empty setup can inspect a backup and retry without writing a new account', async ({ page }) => {
  await page.addInitScript(() => {
    Object.assign(window, { go: { main: { Access: {
      async Begin() { return { code: 'setup' } },
      async RestoreBackup(hash: string, phrase: string, password: string, repeat: string) {
        if (hash !== 'a'.repeat(64) || phrase !== 'valid synthetic phrase' || password !== repeat) return { code: 'restoreChanged' }
        return { code: 'ok' }
      },
      async CheckBackup(token: string, phrase: string) {
        if (token || phrase !== 'valid synthetic phrase') return { code: 'restoreKey' }
        return { code: 'ok', inspection: { archive: 'abcd1234'.repeat(4), hash: 'a'.repeat(64),
          counts: { person: 2, story: 1, asset: 3 } } }
      },
    } } } })
  })
  await page.goto('/')
  await page.getByRole('button', { name: '检查备份' }).click()
  const field = page.getByLabel('密钥口令', { exact: true })
  await field.fill('wrong')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('alert')).toContainText('无法解密')
  await expect(field).toHaveValue('')
  await field.fill('valid synthetic phrase')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('status')).toContainText('abcd1234')
  await page.getByRole('button', { name: '返回', exact: true }).click()
  await expect(page.getByLabel('管理员密码')).toBeVisible()
  await page.getByRole('button', { name: '检查备份' }).click()
  await field.fill('valid synthetic phrase')
  await page.keyboard.press('Enter')
  await page.getByRole('button', { name: '恢复到新目录' }).click()
  await field.fill('valid synthetic phrase')
  await page.getByLabel('新管理员密码', { exact: true }).fill('another example password')
  await page.getByLabel('确认新管理员密码').fill('another example password')
  await page.getByRole('button', { name: '确认恢复' }).click()
  await expect(page.getByText(/恢复完成/)).toBeVisible()
  await expect(page.locator('#confirmation')).toHaveCount(0)
})
