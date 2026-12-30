import { expect, test } from '@playwright/test'

test('same-name profiles keep separate identities across edits, language changes and lock', async ({ page, context }) => {
  await page.addInitScript(() => {
    type Entry = { id: string, revision: number, name: string }
    const people: Entry[] = []
    let fail = true
    Object.assign(window, { go: { main: { Access: {
      async Begin() { return { code: 'locked' } },
      async Unlock() { return { code: 'ok', token: 'test-key' } },
      async Lock() { return { code: 'locked' } },
      async Archive() { return { code: 'ok', archive: 'abcd1234'.repeat(4) } },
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
        const person = { ...input, revision: input.revision + 1, id: input.id || crypto.randomUUID() }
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
  await expect(page.getByLabel('姓名', { exact: true })).toBeFocused()
  await page.keyboard.type('Mock')
  await page.keyboard.press('Tab')
  await page.getByLabel('别名与乳名').fill('夏夏\n阿夏')
  await page.getByLabel('出生日期').fill('约 1990 年')
  await page.getByLabel('出生地').fill('云山镇')
  await save.click()
  await expect(page.getByRole('alert')).toBeVisible()
  await expect(page.getByLabel('出生地')).toHaveValue('云山镇')
  await save.click()
  await expect(page.getByText('约 1990 年', { exact: true })).toBeVisible()
  await add.click()
  await page.getByLabel('姓名', { exact: true }).fill('Mock')
  await save.click()
  const rows = page.getByRole('button', { name: /Mock/ })
  await expect(rows).toHaveCount(2)
  await rows.filter({ hasText: '夏夏' }).click()
  await page.getByRole('button', { name: '编辑人物' }).click()
  await page.getByLabel('别名与乳名').fill('小夏')
  await page.getByRole('button', { name: 'English' }).click()
  await expect(page.getByLabel('Aliases and nicknames')).toHaveValue('小夏')
  await page.setViewportSize({ width: 320, height: 600 })
  await page.getByRole('button', { name: 'Save person' }).click()
  await expect(rows.filter({ hasText: '小夏' })).toHaveCount(1)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(320)
  await page.getByRole('button', { name: '简体中文' }).click()
  await page.getByRole('button', { name: '锁定档案' }).click()
  await expect(page.getByText(/Mock|小夏/)).toHaveCount(0)
  expect(await page.evaluate(() => JSON.stringify([localStorage, sessionStorage]))).not.toMatch(/Mock|小夏|test-key/)
  await unlock()
  await expect(rows).toHaveCount(2)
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
