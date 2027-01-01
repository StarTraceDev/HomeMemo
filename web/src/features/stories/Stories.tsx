// 家庭故事和有序附件。Family stories and ordered attachments.

import { Narration, stageNarration } from '../media/Narration'
import { ArchiveDate } from '../../shared/ArchiveDate'
import { Homes, validHomes, type Home } from '../people/Homes'
import { TrashButton, type TrashAccess } from '../trash/Trash'
import { Favorite, Favorites } from '../offline/Favorites'
import { hosted } from '../../shared/http'
import { BranchEditor, type AudienceAccess } from '../access/Audience'
import { Reader, type ReaderAccess } from '../backup/Reader'
import { useEffect, useState, type ReactNode } from 'react'
import { Viewer, type PhotoAccess } from '../media/Photos'
import { Player, validStream, type RecordingAccess } from '../media/Recordings'
import { VideoPlayer, type VideoAccess } from '../media/Videos'
import { validVideoStream, videoFormats } from '../media/videoRecord'
import type { translate } from '../../shared/i18n'
import {
  validSearchResults, validTimelineView,
  type SearchResults, type TimelineAccess, type TimelineStory, type TimelineView,
} from '../timeline/Timeline'

type Label = { id: string, name: string }
type Media = Label & { format: string }
type Entry = {
  narration?: string
  id: string, revision: number, title: string, body: string, date: string, place: string,
  narrator: string, people: string[], assets: string[], tags: string[]
}
/** 当前会话能读取的故事与媒体。 */
export type Library = { homes?: Home[], stories: Entry[], media: Media[] }
type Key = Parameters<typeof translate>[1]
type Text = (key: Key) => string

/** 故事只传递关联编号，媒体读取仍通过各自的鉴权接口。 */
export type StoryAccess = TrashAccess & ReaderAccess & {
  Stories(token: string): Promise<{ code: string, library?: Library }>
  SaveStory(token: string, entry: Entry): Promise<{ code: string, story?: Entry }>
}

type Props = {
  access: StoryAccess & PhotoAccess & RecordingAccess & VideoAccess
  token: string, people: Label[], t: Text, lock: () => void, writing: (active: boolean) => void, focus?: string
}

function valid(e?: Entry): e is Entry {
  return !!e && typeof e.id === 'string' && !!e.id && Number.isSafeInteger(e.revision) && e.revision > 0
    && [e.title, e.body, e.date, e.place, e.narrator].every(s => typeof s === 'string')
    && [e.people, e.assets, e.tags].every(ids => Array.isArray(ids) && ids.every(id => typeof id === 'string'))
}

function parseTags(value: string) {
  const seen = new Set<string>()
  const tags: string[] = []
  for (const part of value.split(/[,，、]/)) {
    const tag = part.trim()
    if (tag && !seen.has(tag)) {
      seen.add(tag)
      tags.push(tag)
    }
  }
  return tags
}

function validLibrary(lib?: Library): lib is Library {
  return !!lib && (lib.homes === undefined || validHomes(lib.homes)) && Array.isArray(lib.stories) && lib.stories.every(valid) && Array.isArray(lib.media)
    && lib.media.every(m => m && typeof m.id === 'string' && typeof m.name === 'string'
      && ['jpeg', 'png', 'mp3', 'wav', 'm4a', ...videoFormats].includes(m.format))
}

function label(item: Label) {
  return item.name + ' · ' + item.id.slice(0, 8)
}

function Links({ t, title, options, ids, change }: {
  t: Text, title: Key, options: Label[], ids: string[], change: (ids: string[]) => void
}) {
  function move(index: number, to: number) {
    const next = [...ids]
    next.splice(to, 0, ...next.splice(index, 1))
    change(next)
  }
  return (
    <div className="story-links">
      <label>{t(title)}
        <select value="" onChange={event => change([...ids, event.target.value])}>
          <option disabled value="">{t('storyAdd')}</option>
          {options.filter(o => !ids.includes(o.id)).map(o => <option key={o.id} value={o.id}>{label(o)}</option>)}
        </select>
      </label>
      <ol>{ids.map((id, index) => {
        const item = options.find(o => o.id === id)
        const name = item ? label(item) : t('unknown')
        return (
          <li key={id}>
            <span>{index + 1}. {name}</span>
            <button type="button" disabled={!index} aria-label={t('storyEarlier') + ' ' + name} onClick={() => move(index, index - 1)}>↑</button>
            <button type="button" disabled={index === ids.length - 1} aria-label={t('storyLater') + ' ' + name} onClick={() => move(index, index + 1)}>↓</button>
            <button type="button" aria-label={t('storyDetach') + ' ' + name} onClick={() => change(ids.filter(v => v !== id))}>{t('storyDetach')}</button>
          </li>
        )
      })}</ol>
    </div>
  )
}

function Attachments({ access, token, lock, t, media }: Pick<Props, 'access' | 'token' | 'lock' | 't'> & { media: Media[] }) {
  const [photo, setPhoto] = useState<Media>()
  const [audio, setAudio] = useState<{ id: string, src?: string, failed?: boolean }>()
  const [video, setVideo] = useState<{ id: string, src?: string, failed?: boolean }>()
  async function play(id: string) {
    setAudio({ id })
    try {
      const r = await access.PlayRecording(token, id)
      if (r.code === 'locked') return lock()
      if (r.code === 'ok' && validStream(r.stream)) return setAudio({ id, src: r.stream })
    } catch {
      setAudio({ id, failed: true })
      return
    }
    setAudio({ id, failed: true })
  }
  async function playVideo(id: string) {
    setVideo({ id })
    try {
      const r = await access.PlayVideo(token, id)
      if (r.code === 'locked') return lock()
      if (r.code === 'ok' && validVideoStream(r.stream)) return setVideo({ id, src: r.stream })
    } catch {
      setVideo({ id, failed: true })
      return
    }
    setVideo({ id, failed: true })
  }
  return (
    <ol className="story-attachments">
      {media.map(m => {
        const image = m.format === 'jpeg' || m.format === 'png'
        const clip = videoFormats.includes(m.format)
        const active = audio?.id === m.id
        const activeVideo = video?.id === m.id
        const waiting = clip ? !!video && !video.failed && !video.src : !!audio && !audio.failed && !audio.src
        return (
          <li key={m.id}>
            <span>{label(m)}</span>
            {hosted && <Favorite token={token} id={m.id} name={m.name} kind={image ? 'photo' : clip ? 'video' : 'audio'} t={t} />}
            {active && audio.failed && <p role="alert">{t('playbackFailed')}</p>}
            {activeVideo && video.failed && <p role="alert">{t('videoPlaybackFailed')}</p>}
            {activeVideo && video.src
              ? <VideoPlayer src={video.src} name={m.name} fail={() => setVideo({ id: m.id, failed: true })} />
              : active && audio.src
                ? <Player src={audio.src} name={m.name} fail={() => setAudio({ id: m.id, failed: true })} />
                : <button className="outline" disabled={!image && waiting}
                    onClick={() => image ? setPhoto(m) : clip ? playVideo(m.id) : play(m.id)}>
                    {t(image ? 'previewPhoto' : clip
                      ? activeVideo ? video.failed ? 'retry' : 'working' : 'playVideo'
                      : active ? audio.failed ? 'retry' : 'working' : 'playRecording')}
                  </button>}
          </li>
        )
      })}
      {photo && <li><Viewer access={access} token={token} lock={lock} t={t} photo={photo} close={() => setPhoto(undefined)} /></li>}
    </ol>
  )
}

/** 读取与修订故事，版本冲突时保留本次表单，锁定时随会话卸载。 */
export function Stories(props: Props) {
  const { access, token, t, lock, people, writing, focus } = props
  const [exporting, setExporting] = useState(false)
  const [library, setLibrary] = useState<Library>()
  const [selected, select] = useState('')
  const [voice, setVoice] = useState<File>()
  const [recording, recordingChanged] = useState(false)
  const [draft, setDraft] = useState<Entry>()
  const [tagDraft, setTagDraft] = useState('')
  const [attempt, retry] = useState(0)
  const [error, setError] = useState<Key>()
  const [busy, setBusy] = useState(false)
  const [saved, setSaved] = useState(false)
  useEffect(() => {
    let closed = false
    async function load() {
      try {
        const r = await access.Stories(token)
        if (closed) return
        if (r.code === 'locked') return lock()
        if (r.code === 'ok' && validLibrary(r.library)) {
          const loaded = r.library
          setLibrary(loaded)
          select(previous => previous || (focus && loaded.stories.some(e => e.id === focus) ? focus : previous))
          return
        }
      } catch {
        if (closed) return
      }
      setError('unavailable')
    }
    void load()
    return () => { closed = true }
  }, [access, token, attempt, lock, focus])

  function edit(entry?: Entry) {
    setVoice(undefined)
    recordingChanged(false)
    setDraft(entry)
    setTagDraft(entry?.tags.join('，') ?? '')
    writing(!!entry)
    setSaved(false)
    setError(undefined)
  }

  function reload() {
    edit()
    setLibrary(undefined)
    retry(n => n + 1)
  }

  async function save(entry: Entry) {
    if (busy || recording || !library) return
    setBusy(true)
    try {
      // 保存时才发送录音。Cancellation before submission never writes media.
      const narration = voice ? await stageNarration(token, voice) : undefined
      const { code, story } = await access.SaveStory(token, narration ? { ...entry, narration } : entry)
      if (code === 'locked') return lock()
      if (code === 'ok' && valid(story)) {
        if (voice || error === 'storyConflict') {
          setLibrary(undefined)
          retry(n => n + 1)
        } else setLibrary({ ...library, stories: [story, ...library.stories.filter(e => e.id !== story.id)] })
        select(story.id)
        edit()
        setSaved(true)
        return
      }
      switch (code) {
        case 'conflict': return setError('storyConflict')
        case 'badStory': case 'badStoryDate': case 'storyReference': case 'noSpace': return setError(code)
      }
      setError('saveError')
    } catch {
      setError('saveError')
    } finally {
      setBusy(false)
    }
  }

  if (!library) return error
    ? <><p role="alert">{t(error)}</p><button className="outline" onClick={reload}>{t('retry')}</button></>
    : <p role="status">{t('working')}</p>
  const current = library.stories.find(e => e.id === selected) ?? library.stories[0]
  const add = <button className="primary" onClick={() => edit({
    id: '', revision: 0, title: '', body: '', place: '', date: '', narrator: '', people: [], assets: [], tags: [],
  })}>{t('writeStory')}</button>

  if (draft) return (
    <form className="profile-editor story-editor" onSubmit={event => { event.preventDefault(); void save({ ...draft, tags: parseTags(tagDraft) }) }}>
      <h2>{t(draft.id ? 'editStory' : 'writeStory')}</h2>
      <fieldset disabled={busy}>
        <label className="wide">{t('storyTitle')}<input required maxLength={160} value={draft.title} onChange={e => setDraft({ ...draft, title: e.target.value })} /></label>
        <label className="wide">{t('storyBody')}<textarea required rows={7} maxLength={50000} value={draft.body} onChange={e => setDraft({ ...draft, body: e.target.value })} /></label>
        <ArchiveDate t={t} field="story" label={t('storyDate')} initial={draft.date} hint="date-tip" onChange={date => setDraft({ ...draft, date })} />
        <label>{t('storyPlace')}<input maxLength={240} value={draft.place} onChange={e => setDraft({ ...draft, place: e.target.value })} /></label>
        <small className="wide" id="date-tip">{t('storyDates')}</small>
        <label className="wide">{t('tagsLabel')}<input maxLength={700} aria-describedby="tag-tip" value={tagDraft} onChange={e => setTagDraft(e.target.value)} /></label>
        <small className="wide" id="tag-tip">{t('tagsHelp')}</small>
        <label>{t('storyNarrator')}
          <select value={draft.narrator} onChange={e => setDraft({ ...draft, narrator: e.target.value })}>
            <option value="">{t('unknown')}</option>
            {people.map(p => <option key={p.id} value={p.id}>{label(p)}</option>)}
          </select>
        </label>
        <small className="wide">{t('storyHint')}</small>
        <Links title="storyPeople" options={people} ids={draft.people} t={t} change={ids => setDraft({ ...draft, people: ids })} />
        <Narration file={voice} change={setVoice} pending={recordingChanged} t={t} />
        <Links title="storyMedia" options={library.media} ids={draft.assets} t={t} change={ids => setDraft({ ...draft, assets: ids })} />
      </fieldset>
      {error && <p role="alert">{t(error)}</p>}
      <div className="actions flex flex-wrap items-center justify-end gap-3">
        <button type="button" disabled={busy} onClick={reload}>{t('cancel')}</button>
        {error === 'storyConflict'
          ? <button className="primary" disabled={busy || recording} type="button" onClick={() => save({ ...draft, id: '', revision: 0, tags: parseTags(tagDraft) })}>{t('storyCopy')}</button>
          : <button className="primary" disabled={busy || recording} type="submit">{t(busy ? 'working' : 'saveStory')}</button>}
      </div>
    </form>
  )

  if (!current) return <div className="directory-empty"><h2>{t('emptyStories')}</h2><p>{t('storyTip')}</p>{add}</div>
  if (exporting) return <Reader {...props} library={library} close={() => { setExporting(false); writing(false) }} />
  const personName = (id: string) => {
    const p = people.find(item => item.id === id)
    return p ? label(p) : t('unknown')
  }
  const media = new Map(library.media.map(m => [m.id, m]))
  return (
    <div className="profile-grid grid">
      <nav aria-label={t('stories')}>
        {add}
        {!hosted && <button className="outline" onClick={() => { setExporting(true); writing(true) }}>{t('reader')}</button>}
        <div className="profile-list">{library.stories.map(e => (
          <button key={e.id} aria-pressed={e.id === current.id} onClick={() => { select(e.id); setSaved(false) }}>
            <strong>{e.title}</strong><small>{[e.date, e.place].filter(Boolean).join(' · ') || t('unknown')}</small>
          </button>
        ))}</div>
      </nav>
      <article className="story">
        {saved && <p role="status">{t('saved')}</p>}
        <div className="profile-heading flex flex-wrap items-center justify-between gap-3"><h2>{current.title}</h2><button className="outline" onClick={() => edit(current)}>{t('editStory')}</button>
          <TrashButton {...{ access, token, t, lock }} kind="story" id={current.id} name={current.title} done={reload} /></div>
        <small>{[current.date, current.place, t('storyVersion') + ' ' + current.revision].filter(Boolean).join(' · ')}</small>
        {!!current.tags.length && <p className="story-tags">{t('tagsLabel')} · {current.tags.join(' · ')}</p>}
        {current.narrator && <p>{t('storyNarrator')} · {personName(current.narrator)}</p>}
        <div className="story-text">{current.body}</div>
        {!!current.people.length && <p>{t('people')} · {current.people.map(personName).join(' · ')}</p>}
        <Attachments key={current.id} {...props} media={current.assets.flatMap(id => media.get(id) ?? [])} />
      </article>
    </div>
  )
}

/** 只读成员视图仅接收已授权故事与媒体，时间线、检索与计数都由业务层按当前权限过滤。 */
export function Shared(props: Pick<Props, 'token' | 't' | 'lock'> & { access: Props['access'] & AudienceAccess & TimelineAccess }) {
  const { t, token, access, lock } = props
  const [library, load] = useState<Library>()
  const [timeline, setTimeline] = useState<TimelineView>()
  const [results, setResults] = useState<SearchResults>()
  const [draft, setDraft] = useState('')
  const [filters, setFilters] = useState({ text: '', tag: '' })
  const [failed, fail] = useState(false)
  const [error, setError] = useState<Key>()
  const [attempt, retry] = useState(0)
  const [searchAttempt, retrySearch] = useState(0)
  const searching = !!(filters.text.trim() || filters.tag)
  useEffect(() => {
    let closed = false
    async function fetchShared() {
      try {
        const [s, line] = await Promise.all([access.Shared(token), access.Timeline(token, 'family', '')])
        if (closed) return
        if (s.code === 'locked' || line.code === 'locked') return lock()
        if (s.code === 'ok' && validLibrary(s.library) && line.code === 'ok' && validTimelineView(line.timeline)) {
          load(s.library)
          setTimeline(line.timeline)
          return
        }
      } catch {
        if (closed) return
      }
      if (!closed) fail(true)
    }
    void fetchShared()
    return () => { closed = true }
  }, [token, access, lock, attempt])
  useEffect(() => {
    if (!library || !searching) return
    let closed = false
    async function find() {
      try {
        const r = await access.Search(token, { text: filters.text, tag: filters.tag })
        if (closed) return
        if (r.code === 'locked') return lock()
        if (r.code === 'ok' && validSearchResults(r.search)) {
          setResults(r.search)
          setError(undefined)
          return
        }
        if (r.code === 'badQuery') {
          setError('badQuery')
          return
        }
      } catch {
        if (closed) return
      }
      if (!closed) setError('unavailable')
    }
    void find()
    return () => { closed = true }
  }, [library, searching, filters, token, access, lock, searchAttempt])
  let content: ReactNode
  if (failed) content = <button onClick={() => { fail(false); retry(attempt + 1) }}>{t('retry')}</button>
  else if (!library || !timeline) content = <p role="status">{t('working')}</p>
  else {
    const lib = library
    const line = timeline
    const tags = results?.tags ?? line.tags
    const options = tags.some(tag => tag.name === filters.tag) || !filters.tag
      ? tags : [...tags, { name: filters.tag, count: 0 }]
    const byID = new Map(lib.stories.map(s => [s.id, s]))
    const card = (summary: TimelineStory) => {
      const s = byID.get(summary.id)
      if (!s) return null
      return <article key={s.id} className="story">
        <h2>{s.title}</h2>
        <small>{[s.date, s.place].filter(Boolean).join(' · ')}</small>
        {!!s.tags.length && <p className="story-tags">{t('tagsLabel')} · {s.tags.join(' · ')}</p>}
        <div className="story-text">{s.body}</div>
        <Attachments {...props} media={s.assets.flatMap(id => lib.media.find(m => m.id === id) ?? [])} />
      </article>
    }
    content = <>
      <BranchEditor {...props} />
      {!!lib.homes?.length && <Homes {...props} homes={lib.homes} />}
      {!!lib.stories.length && <div className="timeline-view">
        <p className="timeline-help">{t('timelineHelp')}</p>
        <form className="timeline-controls flex flex-wrap gap-3" onSubmit={event => { event.preventDefault(); setResults(undefined); setFilters({ text: draft.trim(), tag: filters.tag }) }}>
          <label className="timeline-search">{t('searchLabel')}
            <input type="search" maxLength={200} value={draft} onChange={event => setDraft(event.target.value)} />
          </label>
          <label>{t('tagFilter')}
            <select value={filters.tag} onChange={event => { setResults(undefined); setFilters({ text: draft.trim(), tag: event.target.value }) }}>
              <option value="">{t('allTags')}</option>
              {options.map(tag => <option key={tag.name} value={tag.name}>{tag.name} ({tag.count})</option>)}
            </select>
          </label>
          <div className="timeline-actions">
            <button className="primary" type="submit">{t('searchAction')}</button>
            {(filters.text || filters.tag || draft) && <button type="button" onClick={() => { setDraft(''); setResults(undefined); setFilters({ text: '', tag: '' }) }}>{t('clearFilters')}</button>}
          </div>
        </form>
        {error && <p role="alert">{t(error)}<button className="outline" onClick={() => retrySearch(n => n + 1)}>{t('retry')}</button></p>}
        {searching ? results ? <>
          <p role="status">{t('searchCount').replace('{n}', String(results.total))}</p>
          {results.stories.map(card)}
          {!results.total && <p>{t('noSearchResults')}</p>}
        </> : <p role="status">{t('working')}</p> : <>
          <p role="status">{t('timelineCount').replace('{n}', String(line.total))}</p>
          {line.groups.map(group => <section key={group.year} className="timeline-group">
            <h2>{t('yearHeading').replace('{year}', String(group.year))}</h2>
            {group.entries.map(card)}
          </section>)}
          {!!line.unknown.length && <section className="timeline-unknown">
            <h2>{t('unknownTime')}</h2>
            {line.unknown.map(card)}
          </section>}
        </>}
      </div>}
      {!lib.homes?.length && !lib.stories.length && !lib.media.length && <p>{t('nothingShared')}</p>}
      <Attachments {...props} media={lib.media.filter(m => !lib.stories.some(s => s.assets.includes(m.id)))} />
    </>
  }
  return <section className="directory">
    <div className="directory-top flex flex-wrap items-center justify-between gap-3">
      <h1>{t('sharedItems')}</h1>
      {hosted && <Favorites t={t} token={props.token} lock={lock} />}
      <button className="outline" onClick={lock}>{t('lock')}</button>
    </div>
    {content}
  </section>
}

/** 只展示明确关联这个人物或由其讲述的故事。附件仍须逐项取得查看权限。 */
export function PersonStories(props: Pick<Props, 'access' | 'token' | 'lock' | 't'> & { id: string }) {
  const { access, token, lock, t, id } = props
  const [data, setData] = useState<Library>()
  const [failed, fail] = useState(false)
  const [attempt, retry] = useState(0)
  useEffect(() => {
    let closed = false
    void access.Stories(token).then(r => {
      if (closed) return
      if (r.code === 'locked') return lock()
      if (r.code !== 'ok' || !validLibrary(r.library)) return fail(true)
      const stories = r.library.stories.filter(e => e.narrator === id || e.people.includes(id))
      const attached = new Set(stories.flatMap(e => e.assets))
      setData({ stories, media: r.library.media.filter(m => attached.has(m.id)) })
    }).catch(() => { if (!closed) fail(true) })
    return () => { closed = true }
  }, [access, token, lock, id, attempt])
  if (failed) return <button onClick={() => { fail(false); retry(n => n + 1) }}>{t('retry')}</button>
  if (!data) return <p role="status">{t('working')}</p>
  const byID = new Map(data.media.map(m => [m.id, m]))
  return <section>
    <h3>{t('stories')}</h3>
    {!data.stories.length && <p>{t('noPersonStories')}</p>}
    {data.stories.map(e => <article className="story" key={e.id}>
      <h4>{e.title}</h4>
      <small>{[e.date, e.place].filter(Boolean).join(' · ')}</small>
      <div className="story-text">{e.body}</div>
      <Attachments {...props} media={e.assets.flatMap(key => byID.get(key) ?? [])} />
    </article>)}
  </section>
}
