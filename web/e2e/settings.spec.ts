// 存储位置选择与迁移授权测试。Storage selection and relocation authorization tests.

import { preference } from './preferences'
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
  const settings = page.locator('.archive-nav').getByRole('button', { name: '设置', exact: true })
  await expect(settings).toHaveCount(0)
  await page.getByLabel('管理员密码').fill('example')
  await page.keyboard.press('Enter')
  await settings.click()
  await page.getByRole('button', { name: '存储位置', exact: true }).click()
  await page.getByRole('button', { name: '查看或更改位置' }).click()
  await expect(page.getByRole('button', { name: '添加人物' })).toBeVisible()
  await settings.click()
  await page.getByRole('button', { name: '存储位置', exact: true }).click()
  await page.getByRole('button', { name: '查看或更改位置' }).click()
  await expect(page.getByRole('alert')).toContainText('HomeMemo Data')
  await preference(page, 'English')
  await page.locator('header button').click()
  await page.getByRole('button', { name: 'Storage', exact: true }).click()
  await page.getByRole('button', { name: 'View or change location' }).click()
  await expect(page.getByRole('status')).toContainText('original folder')
  await expect(page.locator('#password')).toBeVisible()
  await expect(page.locator('.archive-nav')).toHaveCount(0)
})

test('profile settings edit the bound person with a calendar and keep uncertain dates', async ({ page }) => {
  await page.addInitScript(() => {
    const owner = crypto.randomUUID()
    const me = { id: owner, name: '小满', revision: 1, aliases: [], birth: '', death: '约 1990 年',
      birthPlace: '', deathPlace: '', bio: '', notes: '' }
    Object.assign(window, { go: { main: { Access: {
      async Begin() { return { code: 'locked' } },
      async Unlock() { return { code: 'ok', token: 'test' } },
      async Archive() { return { code: 'ok', archive: 'abcd1234'.repeat(4) } },
      async People() { return { code: 'ok', people: [{ ...me, id: crypto.randomUUID(), name: '其他人' }, me] } },
      async Relationships() { return { code: 'ok', relationships: [] } },
      async Audiences() { return { code: 'ok', directory: { owner } } },
      async SavePerson(_: string, input: typeof me) {
        if (input.id !== owner || input.death !== me.death || input.birth !== '1950-05-06') throw Error()
        return { code: 'ok', person: { ...input, revision: 2 } }
      },
    } } } })
  })
  await page.goto('/')
  await page.getByLabel('管理员密码').fill('example')
  await page.keyboard.press('Enter')
  await page.locator('.archive-nav').getByRole('button', { name: '设置' }).click()
  await page.getByRole('button', { name: '个人信息' }).click()
  await page.getByRole('button', { name: '编辑个人信息' }).click()
  const name = page.getByLabel('姓名', { exact: true })
  await expect(name).toHaveValue('小满')
  await name.fill('小满新名')
  await expect(page.getByLabel('出生日期')).toHaveAttribute('type', 'date')
  await page.getByLabel('出生日期').fill('1950-05-06')
  await page.getByRole('button', { name: '保存人物' }).click()
  await expect(page.getByRole('button', { name: /小满新名/ })).toBeVisible()
})
