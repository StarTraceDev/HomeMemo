// 分组时间线与检索结果。Timeline groups and search results.

import { useEffect, useState, type FormEvent } from 'react'
import type { translate } from '../../shared/i18n'

type Key = Parameters<typeof translate>[1]
type Text = (key: Key) => string

/** 时间线与检索结果中的故事摘要，日期保留原文与精度。 */
export type TimelineStory = {
  id: string, title: string, date: string, precision: string, year?: number, endYear?: number, place: string, tags: string[]
}
/** 同一始年的故事分组。 */
export type TimelineGroup = { year: number, entries: TimelineStory[] }
/** 当前查看者可见故事的标签计数。 */
export type TagCount = { name: string, count: number }
/** 时间线视图，未知与农历原文在 unknown 中单列。 */
export type TimelineView = { groups: TimelineGroup[], unknown: TimelineStory[], tags: TagCount[], total: number }
/** 检索命中的人物摘要，仅管理员可读取。 */
export type TimelinePerson = { id: string, name: string, aliases: string[] }
/** 组合过滤条件，成员请求不能指定人物。 */
export type TimelineQuery = { text: string, tag?: string, person?: string }
/** 按当前权限过滤后的检索结果与计数。 */
export type SearchResults = { people: TimelinePerson[], stories: TimelineStory[], tags: TagCount[], total: number }

/** 时间线与检索的会话接口，由桌面绑定和 HTTP 客户端共同实现。 */
export type TimelineAccess = {
  Timeline(token: string, scope: string, person: string): Promise<{ code: string, timeline?: TimelineView }>
  Search(token: string, query: TimelineQuery): Promise<{ code: string, search?: SearchResults }>
}

const text = (value: unknown): value is string => typeof value === 'string'

function validStory(value: unknown): value is TimelineStory {
  if (!value || typeof value !== 'object') return false
  const item = value as Record<string, unknown>
  return text(item.id) && text(item.title) && text(item.date) && text(item.precision) && text(item.place)
    && Array.isArray(item.tags) && item.tags.every(text)
    && (item.year === undefined || Number.isSafeInteger(item.year))
    && (item.endYear === undefined || Number.isSafeInteger(item.endYear))
}

function validTags(value: unknown): value is TagCount[] {
  return Array.isArray(value) && value.every(tag => {
    if (!tag || typeof tag !== 'object') return false
    const item = tag as Record<string, unknown>
    return text(item.name) && Number.isSafeInteger(item.count) && (item.count as number) >= 0
  })
}

/** 校验时间线响应结构，拒绝缺失字段和错误类型。 */
export function validTimelineView(value?: TimelineView): value is TimelineView {
  if (!value || typeof value !== 'object') return false
  return Array.isArray(value.groups) && value.groups.every(group =>
    !!group && Number.isSafeInteger(group.year) && Array.isArray(group.entries) && group.entries.every(validStory))
    && Array.isArray(value.unknown) && value.unknown.every(validStory)
    && validTags(value.tags) && Number.isSafeInteger(value.total) && value.total >= 0
}

/** 校验检索响应结构，人物与故事列表都只来自当前会话。 */
export function validSearchResults(value?: SearchResults): value is SearchResults {
  if (!value || typeof value !== 'object') return false
  return Array.isArray(value.people) && value.people.every(person =>
    !!person && text(person.id) && text(person.name) && Array.isArray(person.aliases) && person.aliases.every(text))
    && Array.isArray(value.stories) && value.stories.every(validStory)
    && validTags(value.tags) && Number.isSafeInteger(value.total) && value.total >= 0
}

type Props = {
  access: TimelineAccess
  token: string
  t: Text
  lock(): void
  people: { id: string, name: string }[]
  openStory(id: string): void
  openPerson(id: string): void
}

/** 管理员时间线：按全家或人物切换，按日期精度分组，并用文字与标签组合过滤。 */
export function TimelineView({ access, token, t, lock, people, openStory, openPerson }: Props) {
  const [scope, setScope] = useState<'family' | 'person'>('family')
  const [personId, setPersonId] = useState('')
  const [draft, setDraft] = useState('')
  const [filters, setFilters] = useState({ text: '', tag: '' })
  const [view, setView] = useState<TimelineView>()
  const [results, setResults] = useState<SearchResults>()
  const [error, setError] = useState<Key>()
  const [loading, setLoading] = useState(true)
  const [attempt, retry] = useState(0)

  useEffect(() => {
    let closed = false
    async function load() {
      setLoading(true)
      setError(undefined)
      try {
        if (filters.text.trim() || filters.tag) {
          if (scope === 'person' && !personId) {
            setResults({ people: [], stories: [], tags: [], total: 0 })
            setView(undefined)
            return
          }
          const r = await access.Search(token, {
            text: filters.text, tag: filters.tag, person: scope === 'person' ? personId : '',
          })
          if (closed) return
          if (r.code === 'locked') return lock()
          if (r.code === 'ok' && validSearchResults(r.search)) {
            setResults(r.search)
            setView(undefined)
            return
          }
          if (r.code === 'badQuery') {
            setError('badQuery')
            return
          }
        } else {
          if (scope === 'person' && !personId) {
            setView({ groups: [], unknown: [], tags: [], total: 0 })
            setResults(undefined)
            return
          }
          const r = await access.Timeline(token, scope, scope === 'person' ? personId : '')
          if (closed) return
          if (r.code === 'locked') return lock()
          if (r.code === 'ok' && validTimelineView(r.timeline)) {
            setView(r.timeline)
            setResults(undefined)
            return
          }
          if (r.code === 'badQuery') {
            setError('badQuery')
            return
          }
        }
      } catch {
        if (closed) return
      }
      if (!closed) setError('unavailable')
      if (!closed) setLoading(false)
    }
    void load().finally(() => { if (!closed) setLoading(false) })
    return () => { closed = true }
  }, [access, token, lock, scope, personId, filters, attempt])

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setFilters({ text: draft.trim(), tag: filters.tag })
  }
  function changeTag(value: string) {
    setFilters({ text: draft.trim(), tag: value })
  }
  function clear() {
    setDraft('')
    setFilters({ text: '', tag: '' })
  }
  const tags = results?.tags ?? view?.tags ?? []
  const options = tags.some(tag => tag.name === filters.tag) || !filters.tag
    ? tags
    : [...tags, { name: filters.tag, count: 0 }]
  const searching = !!(filters.text.trim() || filters.tag)
  const story = (s: TimelineStory) => (
    <li key={s.id}>
      <button className="timeline-story" onClick={() => openStory(s.id)}>
        <strong>{s.title}</strong>
        <small>{[s.date || t('unknownTime'), s.place].filter(Boolean).join(' · ')}</small>
        {!!s.tags.length && <span className="timeline-tags">{s.tags.map(tag => <em key={tag}>{tag}</em>)}</span>}
      </button>
    </li>
  )
  return <div className="timeline-view">
    <p className="timeline-help">{t('timelineHelp')}</p>
    <form className="timeline-controls flex flex-wrap gap-3" onSubmit={submit}>
      <fieldset className="timeline-scope">
        <legend>{t('timelineScope')}</legend>
        <button type="button" aria-pressed={scope === 'family'} onClick={() => setScope('family')}>{t('scopeFamily')}</button>
        <button type="button" aria-pressed={scope === 'person'} disabled={!people.length} onClick={() => setScope('person')}>{t('scopePerson')}</button>
      </fieldset>
      {scope === 'person' && <label>{t('choosePerson')}
        <select value={personId} onChange={event => setPersonId(event.target.value)}>
          <option value="">{t('choosePerson')}</option>
          {people.map(person => <option key={person.id} value={person.id}>{person.name}</option>)}
        </select>
      </label>}
      <label className="timeline-search">{t('searchLabel')}
        <input type="search" maxLength={200} value={draft} onChange={event => setDraft(event.target.value)} />
      </label>
      <label>{t('tagFilter')}
        <select value={filters.tag} onChange={event => changeTag(event.target.value)}>
          <option value="">{t('allTags')}</option>
          {options.map(tag => <option key={tag.name} value={tag.name}>{tag.name} ({tag.count})</option>)}
        </select>
      </label>
      <div className="timeline-actions">
        <button className="primary" type="submit">{t('searchAction')}</button>
        {(filters.text || filters.tag || draft) && <button type="button" onClick={clear}>{t('clearFilters')}</button>}
      </div>
    </form>
    {error && <p role="alert">{t(error)}<button className="outline" onClick={() => retry(n => n + 1)}>{t('retry')}</button></p>}
    {scope === 'person' && !personId && !searching
      ? <p role="status">{t('choosePerson')}</p>
      : loading ? <p role="status">{t('working')}</p>
        : results ? <>
          <p role="status">{t('searchCount').replace('{n}', String(results.total))}</p>
          {!!results.people.length && <section className="timeline-people">
            <h2>{t('peopleResults')}</h2>
            <ul>{results.people.map(person => (
              <li key={person.id}>
                <button className="timeline-person" onClick={() => openPerson(person.id)}>
                  <strong>{person.name}</strong>
                  {!!person.aliases.length && <small>{person.aliases.join(' · ')}</small>}
                </button>
              </li>
            ))}</ul>
          </section>}
          {!!results.stories.length && <section>
            <h2>{t('storyResults')}</h2>
            <ul className="timeline-list">{results.stories.map(story)}</ul>
          </section>}
          {!results.total && !results.people.length && <p>{t('noSearchResults')}</p>}
        </>
          : view ? <>
            <p role="status">{t('timelineCount').replace('{n}', String(view.total))}</p>
            {view.groups.map(group => <section key={group.year} className="timeline-group">
              <h2>{t('yearHeading').replace('{year}', String(group.year))}</h2>
              <ul className="timeline-list">{group.entries.map(story)}</ul>
            </section>)}
            {!!view.unknown.length && <section className="timeline-unknown">
              <h2>{t('unknownTime')}</h2>
              <ul className="timeline-list">{view.unknown.map(story)}</ul>
            </section>}
            {!view.total && <p>{t('noTimeline')}</p>}
          </> : null}
  </div>
}
