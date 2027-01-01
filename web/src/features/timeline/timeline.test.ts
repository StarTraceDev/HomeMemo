// 分组时间线与检索结果测试。Timeline groups and search results tests.

import { describe, expect, it } from 'vitest'
import { validSearchResults, validTimelineView, type SearchResults, type TimelineView } from './Timeline'

const story = { id: 's1', title: '老宅厨房', date: '约 1990 年', precision: 'circa-year', year: 1990, place: '老宅', tags: ['厨房'] }

describe('timeline responses', () => {
  it('accepts dated, unknown and tagged stories', () => {
    const view: TimelineView = {
      groups: [{ year: 1990, entries: [story] }],
      unknown: [{ ...story, id: 's2', date: '', precision: 'unknown', year: undefined, tags: [] }],
      tags: [{ name: '厨房', count: 1 }],
      total: 2,
    }
    expect(validTimelineView(view)).toBe(true)
  })

  it('rejects malformed story, group and count fields', () => {
    const valid: TimelineView = { groups: [], unknown: [], tags: [], total: 0 }
    expect(validTimelineView(undefined)).toBe(false)
    expect(validTimelineView({ ...valid, groups: [{ year: 1990, entries: [{ ...story, tags: [1] }] }] } as unknown as TimelineView)).toBe(false)
    expect(validTimelineView({ ...valid, tags: [{ name: '厨房', count: -1 }] } as unknown as TimelineView)).toBe(false)
    expect(validTimelineView({ ...valid, total: '2' } as unknown as TimelineView)).toBe(false)
  })

  it('requires only permitted people and stories in search results', () => {
    const results: SearchResults = {
      people: [{ id: 'p1', name: '林秀兰', aliases: ['奶奶'] }],
      stories: [story], tags: [{ name: '厨房', count: 1 }], total: 1,
    }
    expect(validSearchResults(results)).toBe(true)
    expect(validSearchResults({ ...results, people: [{ id: 'p1', name: '林秀兰' }] } as unknown as SearchResults)).toBe(false)
    expect(validSearchResults({ ...results, stories: [{ ...story, year: 1990.5 }] } as unknown as SearchResults)).toBe(false)
  })
})
