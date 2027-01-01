// 五代家谱与亲属导航测试。Family tree and relative navigation tests.

import { test, expect } from '@playwright/test'

test('trace both lines, keep selection and navigate recorded relatives offline', async ({ page, context }) => {
  await page.addInitScript(() => {
    const people = ['晚辈', '青禾', '云舒', '明远', '静宜', '春生', '秋水', '长青', '望月', '知夏'].map(name => ({
      id: crypto.randomUUID(), name, revision: 1, aliases: [], birth: '', death: '', birthPlace: '', deathPlace: '', notes: '', bio: '',
    }))
    const edges = people.slice(1, 9).map((p, i) => ({
      fromId: p.id, toId: people[Math.max(0, i - 1)]!.id, kind: 'parent', status: 'confirmed',
    }))
    edges.push({ fromId: people[5]!.id, toId: people[9]!.id, kind: 'sibling', status: 'confirmed' })
    Object.assign(window, { go: { main: { Access: {
      async Begin() { return { code: 'locked' } },
      async Unlock() { return { code: 'ok', token: 'family' } },
      async Archive() { return { code: 'ok', archive: 'abcd1234'.repeat(4) } },
      async Stories() {
        const stories = [5, 7].map(index => ({
          id: 'story' + index, title: index === 5 ? '春日野餐' : '山中小屋', revision: 1, body: '合成故事',
          date: '约 1990 年', place: '河畔', narrator: people[index]!.id, people: [], assets: [], tags: [],
        }))
        return { code: 'ok', library: { stories, media: [] } }
      },
      async People() { return { code: 'ok', people } },
      async Audiences() { return { code: 'ok', directory: { owner: people[0]!.id } } },
      async Relationships(_: string, id: string) {
        return { code: 'ok', relationships: edges.filter(e => e.fromId === id || e.toId === id).map(e => ({
          ...e, id: crypto.randomUUID(), revision: 1, start: '', end: '',
        })) }
      },
      async Lock() { return { code: 'locked' } },
    } } } })
  })
  await page.goto('/')
  await expect(page.locator('header img')).toHaveJSProperty('naturalWidth', 128)
  await context.setOffline(true)
  await page.getByLabel('管理员密码').fill('synthetic example')
  await page.keyboard.press('Enter')
  const click = (name: string) => page.getByRole('button', { name, exact: true }).click()
  const tree = page.locator('.lineage')
  await expect(tree).toContainText('青禾')
  for (const name of ['青禾', '云舒', '明远', '静宜', '春生', '秋水']) await click('展开上代 · ' + name)
  await expect(tree).toContainText('长青')
  await expect(tree).toContainText('望月')
  await tree.getByText('春生', { exact: true }).click()
  await expect(page.locator('.kin-summary')).toContainText('上溯 3 代')
  const nav = page.getByRole('navigation', { name: '档案导航' })
  const left = await nav.boundingBox()
  const canvas = await page.locator('.kin-main').boundingBox()
  const right = await page.locator('.kin-summary').boundingBox()
  expect(left!.x + left!.width).toBeLessThanOrEqual(canvas!.x)
  expect(canvas!.x + canvas!.width).toBeLessThanOrEqual(right!.x)
  await click('收起侧栏')
  expect((await nav.boundingBox())!.width).toBeLessThan(left!.width)
  await expect(nav.getByRole('button', { name: '家谱' })).toHaveAttribute('aria-current', 'page')
  await expect(page.locator('.kin-summary h2')).toHaveText('春生')
  await click('展开侧栏')
  await click('查看人物档案')
  await expect(page.getByText('春日野餐')).toBeVisible()
  await expect(page.getByText('山中小屋')).toHaveCount(0)
  await click('返回家谱')
  await expect(tree).toContainText('长青')
  await click('放大')
  await click('收起上代 · 青禾')
  await expect(page.locator('.kin-summary h2')).toHaveText('春生')
  await click('三代亲属')
  const near = page.locator('.kin-near')
  for (const name of ['长青', '知夏', '明远']) await expect(near).toContainText(name)
  await near.getByRole('button', { name: /知夏/ }).press('Enter')
  await expect(page.locator('.kin-summary h2')).toHaveText('知夏')
  await expect(near).not.toContainText('长青')
  await page.locator('.kin-summary').getByRole('button', { name: /春生/ }).click()
  await expect(page.locator('.kin-summary h2')).toHaveText('春生')
  await expect(near).toContainText('知夏')
  await click('定位我')
  await expect(page.locator('.kin-summary h2')).toHaveText('晚辈')
  for (let i = 0; i < 3; i++) {
    await click('追溯先人')
    await expect(tree.locator('.kin-node')).toHaveCount(5 + 2 * i)
  }
  await page.getByLabel('姓名、别名或编号').fill('望月')
  await page.locator('.kin-results button').click()
  await expect(page.locator('.kin-summary h2')).toHaveText('望月')
  await click('定位我')
  await page.setViewportSize({ width: 320, height: 650 })
  await click('适应画布')
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(320)
  await click('展开侧栏')
  await nav.getByRole('button', { name: '人物档案' }).click()
  await expect(page.getByRole('heading', { name: '人物档案', exact: true })).toBeVisible()
  await expect(nav.getByRole('button', { name: '展开侧栏' })).toHaveAttribute('aria-expanded', 'false')
  await click('锁定档案')
  await expect(nav).toHaveCount(0)
  await expect(page.getByText('晚辈')).toHaveCount(0)
})
