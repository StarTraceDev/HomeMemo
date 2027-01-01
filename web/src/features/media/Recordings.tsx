// 录音导入与受控播放。Recording import and authorized playback.

import { UploadPicker } from './UploadPicker'
import { TrashButton, type TrashAccess } from '../trash/Trash'
import { Favorite } from '../offline/Favorites'
import { hosted } from '../../shared/http'
import { useEffect, useRef, useState } from 'react'
import type { translate } from '../../shared/i18n'

type Recording = { id: string, name: string, size: number, reused: boolean }
type Text = Parameters<typeof translate>[1]

/** 桌面录音接口。播放地址仅在当前解锁会话内有效。 */
export type RecordingAccess = TrashAccess & {
  Recordings(token: string): Promise<{ code: string, recordings?: Recording[] }>
  ImportRecording(token: string): Promise<{ code: string, recording?: Recording }>
  PlayRecording(token: string, id: string): Promise<{ code: string, stream?: string }>
}

type Props = { access: RecordingAccess, token: string, lock: () => void, t: (key: Text) => string }

function valid(r?: Recording): r is Recording {
  return !!r && typeof r.id === 'string' && !!r.id && typeof r.name === 'string'
    && typeof r.reused === 'boolean' && Number.isSafeInteger(r.size) && r.size > 0
}

/** 只接受桌面授权接口签发的本地播放路径。 */
export function validStream(stream: unknown): stream is string {
  return typeof stream === 'string' && /^\/recordings\/[a-zA-Z0-9]{20,64}\.(wav|mp3|m4a)$/u.test(stream)
}

/** 播放一条本地录音，组件卸载时立即停止。 */
export function Player({ src, name, fail }: { src: string, name: string, fail: () => void }) {
  const ref = useRef<HTMLAudioElement>(null)
  useEffect(() => {
    const audio = ref.current
    if (!audio) return
    audio.src = src
    // 某些系统禁用自动播放，此时保留原生播放按钮。
    void audio.play().catch(() => {})
    return () => {
      audio.pause()
      audio.removeAttribute('src')
      audio.load()
    }
  }, [src])
  return <audio ref={ref} aria-label={name} controls controlsList="nodownload" onError={fail} />
}

/** 导入和回听个人录音。播放错误只影响当前条目，切换视图会卸载播放器。 */
export function Recordings({ access, token, lock, t }: Props) {
  const [items, setItems] = useState<Recording[]>()
  const [attempt, setAttempt] = useState(0)
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState<Text>()
  const [error, setError] = useState<Text>()
  const [track, setTrack] = useState<{ id: string, src?: string, failed?: boolean }>()

  useEffect(() => {
    let closed = false
    async function load() {
      try {
        const r = await access.Recordings(token)
        if (closed) return
        if (r.code === 'locked') return lock()
        if (r.code === 'ok' && Array.isArray(r.recordings) && r.recordings.every(valid)) {
          setItems(r.recordings)
          return
        }
      } catch {
        if (closed) return
      }
      setError('unavailable')
    }
    void load()
    return () => { closed = true }
  }, [access, token, lock, attempt])

  async function choose() {
    setBusy(true)
    setNotice(undefined)
    setError(undefined)
    try {
      const { code, recording } = await access.ImportRecording(token)
      if (code === 'locked') return lock()
      if (code === 'cancelled') return setNotice('cancelled')
      if (code === 'ok' && valid(recording)) {
        setItems(list => [recording, ...(list ?? [])].slice(0, 20))
        return setNotice(recording.reused ? 'recordingReused' : 'originalSaved')
      }
      switch (code) {
        case 'invalidRecording':
        case 'largePhoto':
        case 'damagedPhoto':
        case 'importBusy':
        case 'noSpace':
          return setError(code)
      }
      setError('importFailed')
    } catch {
      setError('importFailed')
    } finally {
      setBusy(false)
    }
  }

  async function play(id: string) {
    setTrack({ id })
    try {
      const { code, stream } = await access.PlayRecording(token, id)
      if (code === 'locked') return lock()
      if (code === 'ok' && validStream(stream)) {
        setTrack({ id, src: stream })
        return
      }
    } catch {
      // 与解码失败共用条目内的重试入口。
    }
    setTrack({ id, failed: true })
  }

  return (
    <section className="recordings">
      {hosted && <UploadPicker kind="recordings" {...{ token, lock, t }} refresh={() => setAttempt(n => n + 1)} />}
      {!hosted && <div className="photo-picker">
        <p>{t('recordingHelp')}</p>
        {items && <button className="primary" disabled={busy} onClick={choose}>{t(busy ? 'working' : 'chooseRecording')}</button>}
      </div>}
      {notice && <p role="status">{t(notice)}</p>}
      {error && <p role="alert">{t(error)}</p>}
      {!items && (error
        ? <button onClick={() => { setError(undefined); setAttempt(n => n + 1) }}>{t('retry')}</button>
        : <p role="status">{t('working')}</p>)}
      {items && <h3>{t('recentRecordings')}</h3>}
      {items?.length === 0 && <p>{t('emptyRecordings')}</p>}
      <ul>{items?.map(item => (
        <li key={item.id}>
          <div>
            <strong><bdi>{item.name}</bdi></strong>
            <small>{Math.ceil(item.size / 1024)} KiB · <code>{item.id.slice(0, 8)}</code></small>
          </div>
          <TrashButton {...{ access, token, t, lock }} kind="asset" id={item.id} name={item.name} done={() => { setTrack(undefined); setAttempt(n => n + 1) }} />
              {hosted && <Favorite token={token} id={item.id} name={item.name} kind="audio" t={t} />}
          {track?.id === item.id
            ? track.failed
              ? <><p role="alert">{t('playbackFailed')}</p><button className="outline" onClick={() => play(item.id)}>{t('retry')}</button></>
              : track.src
                ? <Player src={track.src} name={item.name} fail={() => setTrack({ id: item.id, failed: true })} />
                : <span role="status">{t('working')}</span>
            : <button className="outline" disabled={!!track && !track.failed && !track.src}
                aria-label={t('playRecording') + ' ' + item.name + ' ' + item.id.slice(0, 8)}
                onClick={() => play(item.id)}>{t('playRecording')}</button>}
        </li>
      ))}</ul>
    </section>
  )
}
