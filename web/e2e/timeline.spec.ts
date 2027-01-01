// 分组时间线与检索结果测试。Timeline groups and search results tests.

import { test, expect } from '@playwright/test'

test('browse timeline by family and person, filter with tags and open results', async ({ page, context }) => {
  await page.addInitScript(() => {
    const people = [
      { id: '11111111-1111-4111-8111-111111111111', name: '晚辈', aliases: [] },
      { id: '22222222-2222-4222-8222-222222222222', name: '林秀兰', aliases: ['奶奶'] },
      { id: '33333333-3333-4333-8333-333333333333', name: '高建国', aliases: ['外公'] },
    ].map(person => ({
      ...person, revision: 1, birth: '', death: '', birthPlace: '', deathPlace: '', bio: '', notes: '',
    }))
    const grandma = people[1]!
    const stories = [
      { id: 's1', revision: 1, title: '老宅厨房', body: '奶奶在灶台边做饭', date: '约 1990 年', place: '老宅厨房', narrator: grandma.id, people: [grandma.id], assets: [], tags: ['老宅', '厨房'] },
      { id: 's2', revision: 1, title: '春天', body: '一家人在院子里合影', date: '1980-1990', place: '院子', narrator: '', people: [], assets: [], tags: ['老宅'] },
      { id: 's3', revision: 1, title: '未记日期', body: '只记得一首歌', date: '', place: '', narrator: '', people: [], assets: [], tags: ['歌'] },
      { id: 's4', revision: 1, title: '精确一天', body: '去照相馆', date: '1990-05-06', place: '照相馆', narrator: '', people: [], assets: [], tags: ['厨房'] },
    ]
    type Story = typeof stories[number]
    const calls = { timeline: [] as { scope: string, person: string }[], search: [] as unknown[] }
    Object.assign(window, { __calls: calls })
    const summary = (story: Story) => {
      let precision = 'unknown'
      let year: number | undefined
      if (story.date.startsWith('约')) { precision = 'circa-year'; year = 1990 }
      else if (story.date === '1980-1990') { precision = 'range'; year = 1980 }
      else if (story.date === '1990-05-06') { precision = 'day'; year = 1990 }
      return { id: story.id, title: story.title, date: story.date, precision, ...(year ? { year } : {}), place: story.place, tags: story.tags }
    }
    const tagCounts = (list: Story[]) => {
      const counts = new Map<string, number>()
      for (const story of list) for (const tag of story.tags) counts.set(tag, (counts.get(tag) ?? 0) + 1)
      return [...counts].map(([name, count]) => ({ name, count })).sort((a, b) => a.name.localeCompare(b.name))
    }
    const view = (list: Story[]) => {
      const items = list.map(summary)
      const years = [...new Set(items.flatMap(item => item.year === undefined ? [] : [item.year]))].sort((a, b) => a - b)
      return {
        groups: years.map(year => ({ year, entries: items.filter(item => item.year === year) })),
        unknown: items.filter(item => item.year === undefined),
        tags: tagCounts(list), total: list.length,
      }
    }
    Object.assign(window, { go: { main: { Access: {
      async Begin() { return { code: 'locked' } },
      async Unlock() { return { code: 'ok', token: 'demo' } },
      async Archive() { return { code: 'ok', archive: 'abcd1234'.repeat(4) } },
      async People() { return { code: 'ok', people } },
      async Audiences() { return { code: 'ok', directory: { owner: people[0]!.id, managers: [], events: [], members: [], rules: [] } } },
      async Relationships() { return { code: 'ok', relationships: [] } },
      async Stories() { return { code: 'ok', library: { stories, media: [] } } },
      async Timeline(token: string, scope: string, person: string) {
        if (token !== 'demo') return { code: 'locked' }
        calls.timeline.push({ scope, person })
        const list = scope === 'person'
          ? stories.filter(story => story.narrator === person || story.people.includes(person))
          : stories
        return { code: 'ok', timeline: view(list) }
      },
      async Search(token: string, query: { text: string, tag?: string, person?: string }) {
        if (token !== 'demo') return { code: 'locked' }
        calls.search.push(query)
        let list = stories
        let matches: { id: string, name: string, aliases: string[] }[] = []
        const person = query.person
        if (person) list = list.filter(story => story.narrator === person || story.people.includes(person))
        if (query.text) {
          if (query.text === '奶奶') {
            matches = [{ id: grandma.id, name: grandma.name, aliases: grandma.aliases }]
            list = list.filter(story => story.body.includes('奶奶') || story.people.includes(grandma.id) || story.narrator === grandma.id)
          } else list = []
        }
        const tags = tagCounts(list)
        const tag = query.tag
        if (tag) list = list.filter(story => story.tags.includes(tag))
        return { code: 'ok', search: { people: query.person ? [] : matches, stories: list.map(summary), tags, total: list.length } }
      },
      async Lock() { return { code: 'locked' } },
    } } } })
  })
  await page.goto('/')
  await context.setOffline(true)
  await page.getByLabel('管理员密码').fill('synthetic example')
  await page.keyboard.press('Enter')
  const nav = page.getByRole('navigation', { name: '档案导航' })
  await nav.getByRole('button', { name: '时间线' }).click()
  await expect(page.getByRole('heading', { name: '时间线', exact: true })).toBeVisible()
  const timeline = page.locator('.timeline-view')
  await expect(timeline).toContainText('共 4 条故事')
  await expect(timeline).toContainText('1980 年')
  await expect(timeline).toContainText('1990 年')
  await expect(timeline).toContainText('时间不详')
  await expect(timeline).toContainText('约 1990 年')
  await expect(timeline).toContainText('未记日期')
  const calls = () => page.evaluate(() => (window as unknown as {
    __calls: { timeline: { scope: string, person: string }[], search: { text: string, tag?: string, person?: string }[] }
  }).__calls)
  expect((await calls()).timeline[0]).toEqual({ scope: 'family', person: '' })
  await page.getByRole('button', { name: '按人物', exact: true }).click()
  await page.getByLabel('选择人物').selectOption({ label: '林秀兰' })
  await expect(timeline).toContainText('共 1 条故事')
  await expect(timeline).toContainText('老宅厨房')
  await expect(timeline).not.toContainText('未记日期')
  expect((await calls()).timeline.at(-1)).toEqual({ scope: 'person', person: '22222222-2222-4222-8222-222222222222' })
  await page.getByRole('button', { name: '全家', exact: true }).click()
  await page.getByLabel('搜索姓名、称谓或正文').fill('奶奶')
  await page.getByRole('button', { name: '搜索', exact: true }).click()
  await expect(timeline).toContainText('找到 1 条故事')
  await expect(timeline).toContainText('林秀兰')
  await expect(timeline).toContainText('奶奶')
  await expect(page.getByLabel('按标签筛选').locator('option', { hasText: '厨房 (1)' })).toHaveCount(1)
  expect((await calls()).search.at(-1)).toEqual({ text: '奶奶', tag: '', person: '' })
  await timeline.getByRole('button', { name: /林秀兰/ }).click()
  await expect(page.getByRole('heading', { name: '人物档案', exact: true })).toBeVisible()
  await expect(page.locator('.profile-view h2')).toHaveText('林秀兰')
  await nav.getByRole('button', { name: '时间线' }).click()
  await page.getByLabel('搜索姓名、称谓或正文').fill('奶奶')
  await page.getByRole('button', { name: '搜索', exact: true }).click()
  await timeline.locator('.timeline-story', { hasText: '老宅厨房' }).click()
  await expect(page.getByRole('heading', { name: '家庭故事', exact: true })).toBeVisible()
  await expect(page.locator('.story')).toContainText('奶奶在灶台边做饭')
  await expect(page.locator('.story')).toContainText('标签 · 老宅 · 厨房')
  await nav.getByRole('button', { name: '时间线' }).click()
  await page.getByLabel('按标签筛选').selectOption('厨房')
  await expect(timeline).toContainText('找到 2 条故事')
  await expect(timeline).toContainText('老宅厨房')
  await expect(timeline).toContainText('精确一天')
  expect((await calls()).search.at(-1)).toEqual({ text: '', tag: '厨房', person: '' })
  await page.getByRole('button', { name: '清除筛选', exact: true }).click()
  await expect(timeline).toContainText('共 4 条故事')
  await page.setViewportSize({ width: 320, height: 640 })
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(320)
  await page.getByRole('button', { name: '锁定档案', exact: true }).click()
  await expect(page.locator('.timeline-view')).toHaveCount(0)
  await expect(page.getByText('林秀兰')).toHaveCount(0)
})

test('member timeline and search show only shared stories and counts', async ({ page, context }) => {
  await page.addInitScript(() => {
    const sharedStory = {
      id: 's1', revision: 1, title: '公开故事', body: '奶奶做的饭', date: '约 1990 年', place: '老宅',
      narrator: '', people: [], assets: [], tags: ['厨房'],
    }
    const shared = () => [sharedStory]
    const summary = (story: typeof sharedStory) => ({
      id: story.id, title: story.title, date: story.date, precision: 'circa-year', year: 1990, place: story.place, tags: story.tags,
    })
    Object.assign(window, { go: { main: { Access: {
      async Begin() { return { code: 'locked' } },
      async UnlockMember() { return { code: 'ok', token: 'member' } },
      async Lock() { return { code: 'locked' } },
      async BranchLinks() { return { code: 'ok', branch: [] } },
      async Shared() { return { code: 'ok', library: { stories: shared(), media: [] } } },
      async Timeline(token: string, scope: string, person: string) {
        if (token !== 'member' || scope !== 'family' || person) return { code: 'locked' }
        return { code: 'ok', timeline: { groups: [{ year: 1990, entries: shared().map(summary) }], unknown: [], tags: [{ name: '厨房', count: 1 }], total: 1 } }
      },
      async Search(token: string, query: { text: string, tag?: string }) {
        if (token !== 'member') return { code: 'locked' }
        if (query.text === '奶奶' && !query.tag) {
          return { code: 'ok', search: { people: [], stories: shared().map(summary), tags: [{ name: '厨房', count: 1 }], total: 1 } }
        }
        if (query.tag === '厨房') {
          return { code: 'ok', search: { people: [], stories: shared().map(summary), tags: [{ name: '厨房', count: 1 }], total: 1 } }
        }
        return { code: 'ok', search: { people: [], stories: [], tags: [], total: 0 } }
      },
    } } } })
  })
  await page.goto('/')
  await context.setOffline(true)
  await page.getByRole('button', { name: '成员登录', exact: true }).click()
  await page.getByLabel('成员账号').fill('demo')
  await page.getByLabel('成员密码').fill('synthetic example')
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: '分享给我的资料', exact: true })).toBeVisible()
  const timeline = page.locator('.timeline-view')
  await expect(timeline).toContainText('共 1 条故事')
  await expect(timeline).toContainText('公开故事')
  await expect(timeline).not.toContainText('私密故事')
  await expect(page.getByLabel('按标签筛选').locator('option', { hasText: '秘密' })).toHaveCount(0)
  await page.getByLabel('搜索姓名、称谓或正文').fill('奶奶')
  await page.getByRole('button', { name: '搜索', exact: true }).click()
  await expect(timeline).toContainText('找到 1 条故事')
  await expect(timeline).toContainText('公开故事')
  await expect(timeline).not.toContainText('私密故事')
  await expect(timeline).not.toContainText('人物')
  await expect(page.getByLabel('按标签筛选').locator('option', { hasText: '厨房 (1)' })).toHaveCount(1)
  await page.getByRole('button', { name: '清除筛选', exact: true }).click()
  await page.getByLabel('按标签筛选').selectOption('厨房')
  await expect(timeline).toContainText('找到 1 条故事')
  await expect(page.getByLabel('按标签筛选').locator('option', { hasText: '秘密' })).toHaveCount(0)
  await page.getByRole('button', { name: '清除筛选', exact: true }).click()
  await page.getByLabel('搜索姓名、称谓或正文').fill('不存在')
  await page.getByRole('button', { name: '搜索', exact: true }).click()
  await expect(timeline).toContainText('找到 0 条故事')
  await expect(timeline).toContainText('没有匹配的故事或人物。')
  await page.getByRole('button', { name: '锁定档案', exact: true }).click()
  await expect(page.locator('.timeline-view')).toHaveCount(0)
})
