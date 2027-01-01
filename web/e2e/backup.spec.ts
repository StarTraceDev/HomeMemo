// 加密归档导出测试。Encrypted archive export tests.

import { expect, test } from '@playwright/test'

test('backup clears passphrases and requires consent for the current recipient', async ({ page }) => {
  await page.addInitScript(() => {
    Object.assign(window, { go: { main: { Access: {
      async Begin() { return { code: 'locked' } },
      async Unlock() { return { code: 'ok', token: 'demo' } },
      async Archive() { return { code: 'ok', archive: 'abcd1234'.repeat(4) } },
      async People() { return { code: 'ok', people: [] } },
      async Relationships() { return { code: 'ok', relationships: [] } },
      async CreateBackupKey(token: string, phrase: string, repeated: string) {
        if (token !== 'demo' || phrase !== repeated || !phrase) return { code: 'mismatch' }
        return { code: 'ok', publicKey: 'age1synthetic', backupFolder: 'HomeMemo-Key-abc' }
      },
      async ExportBackup(token: string, key: string, confirmed: boolean) {
        if (token !== 'demo' || key !== 'age1synthetic' || !confirmed) return { code: 'backupKey' }
        return { code: 'ok', backupFolder: 'HomeMemo-Backup-abc' }
      },
    } } } })
  })
  await page.goto('/')
  await page.getByLabel('管理员密码').fill('synthetic example')
  await page.keyboard.press('Enter')
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  await button('加密备份').click()
  await button('创建新密钥').click()
  for (const label of ['密钥口令', '再次输入密钥口令']) {
    await page.getByLabel(label, { exact: true }).fill('test phrase synthetic')
  }
  await button('选择密钥存放位置').click()
  const key = page.getByLabel('收件人公钥', { exact: true })
  await expect(key).toHaveValue('age1synthetic')
  await expect(page.locator('input[type=password]')).toHaveCount(0)
  const check = page.getByRole('checkbox')
  const save = button('导出加密备份')
  await expect(save).toBeDisabled()
  await check.check()
  await key.fill('age1other')
  await expect(check).not.toBeChecked()
  await key.fill('age1synthetic')
  await check.check()
  await save.click()
  await expect(page.getByText(/HomeMemo-Backup-abc/)).toBeVisible()
})
