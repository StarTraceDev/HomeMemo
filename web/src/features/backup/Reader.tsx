// 只读阅读包导出。Offline reading copy export.

import { useEffect, useState } from 'react'
import type { Library } from '../stories/Stories'
import { validStream, type RecordingAccess } from '../media/Recordings'
import type { translate } from '../../shared/i18n'

type Key = Parameters<typeof translate>[1]
type Choice = { id: string, revision: number, assets: string[] }
type Request = { confirmed: boolean, english: boolean, stories: Choice[], audio: Record<string, string> }

/** 目标目录由桌面端原生对话框选择。 */
export type ReaderAccess = {
  ExportReader(token: string, request: Request): Promise<{ code: string, readerFolder?: string }>
}

type Props = {
  access: ReaderAccess & RecordingAccess, token: string, library: Library,
  people: { id: string, name: string }[], t: (key: Key) => string, close(): void, lock(): void
}

function samples(buffer: AudioBuffer) {
  const channels = Array.from({ length: buffer.numberOfChannels }, (_, i) => buffer.getChannelData(i))
  const bytes = new Uint8Array(buffer.length * 2)
  const view = new DataView(bytes.buffer)
  for (let i = 0; i < buffer.length; i++) {
    let value = 0
    for (const channel of channels) value += channel[i] ?? 0
    view.setInt16(i * 2, Math.round(Math.max(-1, Math.min(1, value / channels.length)) * 32767), true)
  }
  const parts = []
  // 每块按三个字节对齐，只有最后一块需要填充。
  for (let i = 0; i < bytes.length; i += 24576) parts.push(btoa(String.fromCharCode(...bytes.subarray(i, i + 24576))))
  return parts.join('')
}

/** 清单默认留空，任何选择变化都撤销之前的分享确认。 */
export function Reader({ access, token, library, people, t, close, lock }: Props) {
  const [stories, choose] = useState<Choice[]>([])
  const [confirmed, consent] = useState(false)
  const [busy, working] = useState(false)
  const [error, fail] = useState<Key>()
  const [folder, done] = useState('')
  const [controller, setController] = useState<AbortController>()
  useEffect(() => () => controller?.abort(), [controller])
  const media = new Map(library.media.map(item => [item.id, item]))
  const names = new Map(people.map(p => [p.id, p.name]))
  function update(next: Choice[]) {
    choose(next)
    consent(false)
    fail(undefined)
  }
  async function submit() {
    if (busy || !confirmed || !stories.length) return
    const task = new AbortController()
    setController(task)
    working(true)
    fail(undefined)
    consent(false)
    const audio: Record<string, string> = {}
    let remaining = 600 * 16000
    let decoding = true
    try {
      for (const id of new Set(stories.flatMap(s => s.assets))) {
        if (!['wav', 'mp3', 'm4a'].includes(media.get(id)?.format ?? '')) continue
        task.signal.throwIfAborted()
        const r = await access.PlayRecording(token, id)
        if (r.code === 'locked') return lock()
        if (r.code !== 'ok' || !validStream(r.stream)) return fail('readerAudio')
        const response = await fetch(r.stream, { signal: task.signal, cache: 'no-store', redirect: 'error' })
        if (!response.ok) return fail('readerAudio')
        const buffer = await new OfflineAudioContext(1, 1, 16000).decodeAudioData(await response.arrayBuffer())
        remaining -= buffer.length
        if (remaining < 0 || buffer.sampleRate !== 16000) return fail('readerAudio')
        audio[id] = samples(buffer)
      }
      task.signal.throwIfAborted()
      decoding = false
      const r = await access.ExportReader(token, { confirmed, english: document.documentElement.lang === 'en', stories, audio })
      if (task.signal.aborted) return
      switch (r.code) {
        case 'locked': return lock()
        case 'cancelled': case 'readerSelection': case 'readerDestination': case 'noSpace': case 'importBusy': return fail(r.code)
        case 'ok': if (r.readerFolder) return done(r.readerFolder)
      }
      fail('readerError')
    } catch {
      if (!task.signal.aborted) fail(decoding ? 'readerAudio' : 'readerError')
    } finally {
      working(false)
    }
  }
  return <section className="reader">
    <div className="profile-heading flex flex-wrap items-center justify-between gap-3"><h2>{t('reader')}</h2><button className="outline" disabled={busy} onClick={close}>{t('stories')}</button></div>
    {folder ? <p role="status">{t('readerDone')}<br /><strong>{folder}/index.html</strong></p> : <>
      <p>{t('readerScope')}</p>
      <fieldset disabled={busy}>
        {library.stories.map(s => {
          const selected = stories.find(c => c.id === s.id)
          return <div key={s.id}>
            <label><input type="checkbox" checked={!!selected} onChange={() => update(selected ? stories.filter(c => c !== selected)
              : [...stories, { id: s.id, revision: s.revision, assets: [] }])} /><strong>{s.title}</strong></label>
            <small>{[s.date, s.place, ...[s.narrator, ...s.people].filter(Boolean).map(id => names.get(id) || t('unknown'))].filter(Boolean).join(' · ')}</small>
            {selected && <><details><summary>{t('storyBody')}</summary>{s.body}</details>
              {s.assets.map(id => <label key={id}><input type="checkbox" checked={selected.assets.includes(id)}
                onChange={e => update(stories.map(c => c === selected ? { ...c,
                  assets: e.target.checked ? [...c.assets, id] : c.assets.filter(a => a !== id) } : c))} />{media.get(id)?.name}</label>)}</>}
          </div>
        })}
        <label><input type="checkbox" disabled={!stories.length} checked={confirmed} onChange={e => consent(e.target.checked)} />{t('readerConfirm')}</label>
        <button className="primary" disabled={!confirmed || !stories.length} onClick={submit}>{t('readerSubmit')}</button>
      </fieldset>
      {busy && <p role="status">{t('readerWorking')}</p>}
      {error && <p role="alert">{t(error)}</p>}
    </>}
  </section>
}
