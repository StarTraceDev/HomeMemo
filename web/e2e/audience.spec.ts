// 资料受众与授权名单测试。Access lists and sharing rules tests.

import { test, expect } from '@playwright/test'

test('preview resets on policy edits and the viewer cannot use the owner interface', async ({ page }) => {
  await page.addInitScript(() => {
    const owner = crypto.randomUUID(), viewer = crypto.randomUUID()
    const home = { id: crypto.randomUUID(), name: '山前小院', period: '约 1980 年' }
    const people = [owner, viewer].map((id, i) => ({ id, homes: i ? [] : [{ ...home, address: '合成门牌' }], name: i ? '小禾' : '知夏', aliases: [], revision: 1, birth: '', death: '', birthPlace: '', deathPlace: '', notes: '', bio: '' }))
    const library = { stories: [], media: [{ id: 'sample', name: '照片.png', format: 'png' }] }
    let assigned = false
    Object.assign(window, { go: { main: { Access: {
      async Begin() { return { code: 'locked' } },
      async Unlock() { return { code: 'ok', token: 'owner' } },
      async Archive() { return { code: 'ok', archive: 'abcd1234'.repeat(4) } },
      async People() { return { code: 'ok', people } },
      async Relationships() { return { code: 'ok', relationships: [] } },
      async Stories() { return { code: 'ok', library } },
      async Audiences() { return { code: 'ok', directory: { owner, managers: assigned ? [{root:viewer,manager:viewer}] : [], events: [], members: [{ person: viewer, login: 'demo', active: true }], rules: [] } } },
      async PreviewAudience(token: string, req: { rule: { mode: string } }) {
        if (token !== 'owner') return { code: 'locked' }
        return { code: 'ok', selection: { ...req, approved: req.rule.mode === 'close' ? [viewer] : [] } }
      },
      async SaveAudience(token: string, req: { approved: string[] }, confirmed: boolean) {
        return { code: token === 'owner' && confirmed && req.approved[0] === viewer ? 'ok' : 'audienceInvalid' }
      },
      async Lock() { return { code: 'locked' } },
      async UnlockMember() { return { code: 'ok', token: 'member' } },
      async AssignBranch(token: string, root: string, old: string, next: string, approved: boolean) {
        assigned = token === 'owner' && root === viewer && old === '' && next === viewer && approved
        return { code: assigned ? 'ok' : 'audienceInvalid' }
      },
      async BranchLinks() { return { code: 'ok', branch: [{ root: viewer, id: 'test', revision: 1, parent: '小禾', child: '小雨', start: '', end: '' }] } },
      async BranchDates(token: string, root: string, id: string, revision: number, start: string) {
        return { code: token === 'member' && root === viewer && id === 'test' && revision === 1 && start === '1990' ? 'ok' : 'locked' }
      },
      async Shared() { return { code: 'ok', library: { ...library, homes: [home] } } },
      async Timeline() { return { code: 'ok', timeline: { groups: [], unknown: [], tags: [], total: 0 } } },
      async Search() { return { code: 'ok', search: { people: [], stories: [], tags: [], total: 0 } } },
    } } } })
  })
  await page.goto('/')
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  await page.getByLabel('管理员密码').fill('synthetic example')
  await page.keyboard.press('Enter')
  await button('资料权限').click()
  await expect(page.getByRole('option', { name: /曾居地.*山前小院/ })).toHaveCount(1)
  await expect(page.getByRole('option', { name: /精确地址.*山前小院/ })).toHaveCount(1)
  await page.getByLabel('选择资料').selectOption({ index: 1 })
  const mode = page.getByLabel('查看范围')
  await mode.selectOption('close')
  await button('预览名单').click()
  await expect(page.locator('.audience-preview')).toContainText('小禾')
  await mode.selectOption('private')
  await expect(button('确认保存名单')).toHaveCount(0)
  await mode.selectOption('close')
  await button('预览名单').click()
  await button('确认保存名单').click()
  await expect(page.getByRole('status')).toContainText('已保存')
  await page.getByText('支系管理', { exact: true }).click()
  await page.getByLabel('管理起点').selectOption({ index: 1 })
  await page.getByLabel('新管理人').selectOption({ index: 1 })
  await page.getByLabel('确认变更管理职责').check()
  await button('保存职责').click()
  await expect(page.getByText(/现任管理人/)).toHaveCount(1)
  await button('锁定档案').click()
  await button('成员登录').click()
  await page.getByLabel('成员账号').fill('demo')
  await page.getByLabel('成员密码').fill('synthetic example')
  await page.keyboard.press('Enter')
  await expect(page.getByText(/照片.png/)).toBeVisible()
  await expect(page.locator('.homes')).toContainText('山前小院')
  await expect(page.getByText(/合成门牌/)).toHaveCount(0)
  await expect(page.locator('.homes img')).toHaveCount(0)
  await page.getByRole('button', { name: '约略日期或农历' }).first().click()
  await page.getByLabel('开始日期').fill('1990')
  await button('保存关系日期').click()
  await expect(page.getByRole('status')).toContainText('已保存')
  await expect(button('加密备份')).toHaveCount(0)
  await expect(button('资料权限')).toHaveCount(0)
})
