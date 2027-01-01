// 亲属关系与生效日期测试。Family links and effective dates tests.

import { preference } from './preferences'
import { expect, test } from '@playwright/test'

test('record an uncertain link, view its inverse, edit and lock offline', async ({ page, context }) => {
  await page.addInitScript(() => {
    const people = ['大夏', '小夏', '阿云'].map(alias => ({
      id: crypto.randomUUID(), revision: 1, name: '方知夏', aliases: [alias],
      birth: '', death: '', birthPlace: '', deathPlace: '', bio: '', notes: '',
    }))
    type Link = { id: string, revision: number, fromId: string, toId: string, kind: string }
    let links: Link[] = []
    let failOnce = true
    Object.assign(window, { go: { main: { Access: {
      async Begin() { return { code: 'locked' } },
      async Unlock() { return { code: 'ok', token: 'test-key' } },
      async Archive() { return { code: 'ok', archive: 'abcdef01'.repeat(4) } },
      async Lock() { return { code: 'locked' } },
      async People() { return { code: 'ok', people } },
      async Relationships(token: string, id: string) {
        if (token !== 'test-key') return { code: 'locked' }
        return { code: 'ok', relationships: links.filter(r => [r.fromId, r.toId].includes(id)) }
      },
      async ConfirmRelationship(token: string, data: Link, losses: {id: string}[]) {
        if (token !== 'test-key' || losses[0]?.id !== 'abc12345') return { code: 'locked' }
        return { code: 'ok', relationship: { ...data, revision: data.revision + 1 } }
      },
      async SaveRelationship(token: string, data: Link) {
        if (token !== 'test-key') return { code: 'locked' }
        if (data.id) return { code: 'reviewLoss', losses: [{ person: data.toId, kind: 'asset', id: 'abc12345', revision: 1 }] }
        if (failOnce) {
          failOnce = false
          return { code: 'ancestorCycle' }
        }
        const relationship = { ...data, id: data.id || crypto.randomUUID(), revision: data.revision + 1 }
        links = [relationship, ...links.filter(r => r.id !== relationship.id)]
        return { code: 'ok', relationship }
      },
    } } } })
  })
  await page.goto('/')
  await context.setOffline(true)
  await page.getByLabel('管理员密码').fill('synthetic example')
  await page.keyboard.press('Enter')
  await page.getByRole('button', { name: '添加关系' }).click()
  const relative = page.getByLabel('关联人物')
  await expect(relative).toBeFocused()
  await expect(relative.locator('option')).toHaveCount(3)
  await expect(relative.locator('option').nth(1)).toContainText('小夏')
  await relative.selectOption({ index: 1 })
  await page.getByLabel('关系类型').selectOption('adoptive')
  await page.getByLabel('亲子方向').selectOption('child')
  await page.getByRole('button', { name: '约略日期或农历' }).first().click()
  await page.getByLabel('开始日期').fill('约 1990 年')
  const save = page.getByRole('button', { name: '保存关系' })
  await save.click()
  await expect(page.getByRole('alert')).toContainText('祖先')
  await expect(page.getByLabel('开始日期')).toHaveValue('约 1990 年')
  await save.click()
  const row = page.locator('.relative-row')
  await expect(row).toContainText('养子女')
  await expect(row).toContainText('存疑')
  await page.getByRole('navigation').getByRole('button', { name: /小夏/ }).click()
  await expect(row).toContainText('养父母')
  await page.getByRole('button', { name: '修订关系' }).click()
  await page.getByLabel('确认状态').selectOption('confirmed')
  await preference(page, 'English')
  await page.setViewportSize({ width: 320, height: 640 })
  await expect(page.getByLabel('Start date')).toHaveValue('约 1990 年')
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(320)
  await page.getByRole('button', { name: 'Save relationship' }).click()
  await expect(page.getByRole('alert')).toContainText('abc12345')
  await page.getByLabel('Start date').fill('1991')
  await expect(page.getByText('Confirm removal and save')).toHaveCount(0)
  await page.getByRole('button', { name: 'Save relationship' }).click()
  await page.getByRole('button', { name: 'Confirm removal and save' }).click()
  await expect(row).toHaveCount(1)
  await expect(row).toContainText('Confirmed')
  await page.getByRole('button', { name: 'Lock archive' }).click()
  await expect(row).toHaveCount(0)
  await expect(page.getByText(/方知夏/)).toHaveCount(0)
})
