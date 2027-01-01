// 人物档案的查询和编辑测试。Person lookup and editing tests.

import { preference } from './preferences'
import { expect, test } from '@playwright/test'

test('same-name profiles keep separate identities across edits, language changes and lock', async ({ page, context }) => {
  await page.addInitScript(() => {
    type Entry = { id: string, revision: number, name: string, homes: { id: string }[] }
    const people: Entry[] = []
    const photo = { id: crypto.randomUUID(), format: 'png', name: '合成肖像.png' }
    let fail = true
    Object.assign(window, { go: { main: { Access: {
      async Begin() { return { code: 'locked' } },
      async Unlock() { return { code: 'ok', token: 'test-key' } },
      async Lock() { return { code: 'locked' } },
      async Archive() { return { code: 'ok', archive: 'abcd1234'.repeat(4) } },
      async Stories() {
        return { code: 'ok', library: { stories: [], media: [photo, { ...photo, format: 'wav', name: '录音.wav' }] } }
      },
      async PhotoPreview(_: string, id: string) {
        if (id !== photo.id) return { code: 'unavailable' }
        return { code: 'ok', image: document.createElement('canvas').toDataURL('image/jpeg').split(',')[1] }
      },
      async Relationships() { return { code: 'ok', relationships: [] } },
      async People(token: string) {
        if (token !== 'test-key') return { code: 'locked' }
        return { code: 'ok', people: structuredClone(people) }
      },
      async SavePerson(token: string, input: Entry) {
        if (token !== 'test-key') return { code: 'locked' }
        if (fail) {
          fail = false
          return { code: 'unavailable' }
        }
        const person = { ...input, homes: input.homes.map(h => ({ ...h, id: h.id || crypto.randomUUID() })), revision: input.revision + 1, id: input.id || crypto.randomUUID() }
        const index = people.findIndex(p => p.id === person.id)
        if (index === -1) people.unshift(person)
        else people[index] = person
        return { code: 'ok', person }
      },
    } } } })
  })
  await page.goto('/')
  await context.setOffline(true)
  async function unlock() {
    await page.getByLabel('管理员密码').fill('synthetic example')
    await page.keyboard.press('Enter')
  }
  await unlock()
  const add = page.getByRole('button', { name: '添加人物' })
  const save = page.getByRole('button', { name: '保存人物' })
  await add.click()
  const nav = page.getByRole('navigation', { name: '档案导航' })
  await expect(nav.getByRole('button', { name: '家庭故事' })).toBeDisabled()
  await expect(page.getByLabel('姓名', { exact: true })).toBeFocused()
  await page.keyboard.type('Mock')
  await page.keyboard.press('Tab')
  await page.getByLabel('别名与乳名').fill('夏夏\n阿夏')
  await page.getByRole('button', { name: '约略日期或农历' }).first().click()
  await page.getByLabel('出生日期').fill('约 1990 年')
  await page.getByLabel('出生地').fill('云山镇')
  await page.getByRole('button', { name: '选择肖像' }).click()
  const youth = page.getByRole('combobox', { name: '少年' })
  await expect(youth.locator('option')).toHaveCount(2)
  await youth.selectOption({ index: 1 })
  await page.getByRole('button', { name: '添加曾居地' }).click()
  await page.getByLabel('地点名称').fill('山前小院')
  await page.getByLabel('居住年代').fill('1980-1990')
  await page.getByLabel('精确地址', { exact: true }).fill('虚构门牌')
  await page.getByRole('button', { name: '选择房屋照片' }).click()
  await page.getByRole('combobox', { name: '房屋照片' }).selectOption({ index: 1 })
  await save.click()
  await expect(page.getByRole('alert')).toBeVisible()
  await expect(page.getByLabel('出生地')).toHaveValue('云山镇')
  await save.click()
  await expect(page.locator('.homes')).toContainText('山前小院')
  await expect(page.locator('.homes img')).toHaveCount(1)
  await expect(page.locator('.portraits img')).toHaveCount(1)
  await expect(page.locator('.portraits')).toContainText('成年')
  await expect(page.getByText('约 1990 年', { exact: true })).toBeVisible()
  await add.click()
  await page.getByLabel('姓名', { exact: true }).fill('Mock')
  await save.click()
  const rows = page.getByRole('button', { name: /Mock/ })
  await expect(rows).toHaveCount(2)
  await rows.filter({ hasText: '夏夏' }).click()
  await page.getByRole('button', { name: '编辑人物' }).click()
  await page.getByRole('button', { name: '选择肖像' }).click()
  await expect(youth).not.toHaveValue('')
  await youth.selectOption('')
  await page.getByRole('button', { name: '移除曾居地' }).click()
  await page.getByLabel('别名与乳名').fill('小夏')
  await preference(page, 'English')
  await expect(page.getByLabel('Aliases and nicknames')).toHaveValue('小夏')
  await page.setViewportSize({ width: 320, height: 600 })
  await page.getByRole('button', { name: 'Save person' }).click()
  await expect(page.locator('.homes')).toContainText('No residences')
  await expect(page.locator('.portraits img')).toHaveCount(0)
  await expect(rows.filter({ hasText: '小夏' })).toHaveCount(1)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(320)
  await preference(page, '简体中文')
  await page.getByRole('button', { name: '锁定档案' }).click()
  await expect(page.getByText(/Mock|小夏/)).toHaveCount(0)
  expect(await page.evaluate(() => JSON.stringify([localStorage, sessionStorage]))).not.toMatch(/Mock|小夏|test-key/)
  await unlock()
  await expect(rows).toHaveCount(2)
  await expect(page.locator('.portraits img')).toHaveCount(0)
  await expect(rows.filter({ hasText: '小夏' })).toHaveCount(1)
})

test('expired session clears the editor and returns to the lock screen', async ({ page }) => {
  await page.addInitScript(() => {
    Object.assign(window, { go: { main: { Access: {
      async Begin() { return { code: 'locked' } },
      async Unlock() { return { code: 'ok', token: 'test-key' } },
      async Archive() { return { code: 'ok', archive: 'abcd1234'.repeat(4) } },
      async Lock() { return { code: 'locked' } },
      async Relationships() { return { code: 'ok', relationships: [] } },
      async People() { return { code: 'ok', people: [] } },
      async SavePerson() { return { code: 'locked' } },
    } } } })
  })
  await page.goto('/')
  const login = page.getByLabel('管理员密码')
  await login.fill('synthetic example')
  await page.keyboard.press('Enter')
  await page.getByRole('button', { name: '添加人物' }).click()
  await page.getByLabel('姓名', { exact: true }).fill('无效会话示例')
  await page.getByRole('button', { name: '保存人物' }).click()
  await expect(login).toHaveValue('')
  await expect(page.locator('.directory')).toHaveCount(0)
  await expect(page.getByText('已保存到本机')).toHaveCount(0)
})
