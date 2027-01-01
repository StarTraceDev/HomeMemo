// 家庭故事和有序附件测试。Family stories and ordered attachments tests.

import { preference } from './preferences'
import { expect, test } from '@playwright/test'

test('offline story keeps its wording, order and conflicted draft', async ({ page, context }) => {
  await page.addInitScript(() => {
    const person = { id: crypto.randomUUID(), name: '叶知夏', revision: 1, aliases: [], birth: '', death: '', birthPlace: '', deathPlace: '', bio: '', notes: '' }
    const media = [{ id: 'photo', name: '合照.png', format: 'png' }, { id: 'voice', name: '口述.wav', format: 'wav' }]
    const stories: { id: string, revision: number }[] = []
    let conflict = true
    Object.assign(window, { go: { main: { Access: {
      async Begin() { return { code: 'locked' } },
      async Unlock() { return { code: 'ok', token: 'demo' } },
      async Archive() { return { code: 'ok', archive: 'abcd1234'.repeat(4) } },
      async People() { return { code: 'ok', people: [person] } },
      async Relationships() { return { code: 'ok', relationships: [] } },
      async Lock() { return { code: 'locked' } },
      async Stories() { return { code: 'ok', library: { stories: structuredClone(stories), media } } },
      async SaveStory(token: string, input: { id: string, revision: number }) {
        if (token !== 'demo') return { code: 'locked' }
        if (conflict && input.id) { conflict = false; return { code: 'conflict' } }
        const story = { ...input, id: input.id || crypto.randomUUID(), revision: input.revision + 1 }
        if (!input.id) stories.unshift(story)
        else stories[0] = story
        return { code: 'ok', story }
      },
    } } } })
  })
  await page.goto('/')
  await context.setOffline(true)
  await page.getByLabel('管理员密码').fill('synthetic example')
  await page.keyboard.press('Enter')
  const click = (name: string) => page.getByRole('button', { name, exact: true }).click()
  await click('家庭故事')
  await click('写故事')
  await page.getByLabel('标题').fill('厨房里的晚饭')
  await page.getByLabel('正文').fill('<b>口述</b>')
  await page.getByRole('button', { name: '约略日期或农历' }).first().click()
  await page.getByLabel('故事日期').fill('约 1990 年')
  await page.getByLabel('地点', { exact: true }).fill('老宅厨房')
  await page.getByLabel('标签', { exact: true }).fill('老宅，厨房')
  await page.getByLabel('讲述人').selectOption({ index: 1 })
  await page.getByLabel('关联人物').selectOption({ index: 1 })
  await page.getByLabel('关联媒体').selectOption({ index: 1 })
  await page.getByLabel('关联媒体').selectOption({ index: 1 })
  await page.getByRole('button', { name: /上移 口述/ }).click()
  await click('保存故事')
  await expect(page.getByText('<b>口述</b>')).toBeVisible()
  await expect(page.getByRole('article')).toContainText('标签 · 老宅 · 厨房')
  await expect(page.locator('.story-attachments li').first()).toContainText('口述.wav')
  await click('人物档案')
  await click('家庭故事')
  await expect(page.getByRole('article')).toContainText('约 1990 年')
  await click('编辑故事')
  await expect(page.getByLabel('标签', { exact: true })).toHaveValue('老宅，厨房')
  await page.getByLabel('正文').fill('保留草稿')
  await click('保存故事')
  await expect(page.getByRole('alert')).toContainText('草稿')
  await expect(page.getByLabel('正文')).toHaveValue('保留草稿')
  await page.setViewportSize({ width: 320, height: 640 })
  await preference(page, 'English')
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(320)
  await click('Save as a new story')
  await expect(page.getByRole('article')).toContainText('保留草稿')
  await expect(page.getByRole('navigation').getByRole('button', { name: /厨房里的晚饭/ })).toHaveCount(2)
  await click('Edit story')
  await page.getByRole('button', { name: /Unlink 口述/ }).click()
  await click('Save story')
  await expect(page.locator('.story-attachments li')).toHaveCount(1)
  await click('Edit story')
  await click('Lock archive')
  await expect(page.locator('textarea')).toHaveCount(0)
})
