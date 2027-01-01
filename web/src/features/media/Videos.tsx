// 视频原件与预览访问。Video originals and preview access.

import { UploadPicker } from './UploadPicker'
import { TrashButton, type TrashAccess } from '../trash/Trash'
import { Favorite } from '../offline/Favorites'
import { hosted } from '../../shared/http'
import { useEffect, useRef, useState } from 'react'
import type { translate } from '../../shared/i18n'
import { durationText, validVideo, validVideoStream, type VideoRecord } from './videoRecord'

type Key = Parameters<typeof translate>[1]
type Text = (key: Key) => string

/** 视频接口，桌面绑定和本机服务共用。导入仅桌面可用。 */
export type VideoAccess = TrashAccess & {
  Videos(token: string): Promise<{ code: string, videos?: VideoRecord[] }>
  ImportVideo(token: string): Promise<{ code: string, video?: VideoRecord }>
  VideoPoster(token: string, id: string): Promise<{ code: string, image?: string }>
  PlayVideo(token: string, id: string): Promise<{ code: string, stream?: string }>
  RetryVideo(token: string, id: string): Promise<{ code: string, video?: VideoRecord }>
  CancelVideo(token: string, id: string): Promise<{ code: string, video?: VideoRecord }>
}

/** 任务失败码到界面文案的映射，未知错误回退到通用失败提示。 */
const errorKeys: Record<string, Key> = {
  toolMissing: 'toolMissing',
  videoUnreadable: 'videoUnreadable',
  videoTooLong: 'videoTooLong',
  decodeFailed: 'decodeFailed',
  previewTooLarge: 'previewTooLarge',
  damagedOriginal: 'damagedOriginal',
  unreadableOriginal: 'unreadableOriginal',
  outputFailed: 'outputFailed',
  renditionDamaged: 'renditionDamaged',
}

function sizeText(bytes: number) {
  return bytes >= 1 << 20 ? (bytes / (1 << 20)).toFixed(1) + ' MiB' : Math.ceil(bytes / 1024) + ' KiB'
}

function jobMessage(item: VideoRecord, t: Text) {
  if (item.state === 'queued') return t('videoQueued')
  if (item.state === 'running') return t('videoRunning').replace('{n}', String(item.progress))
  if (item.state === 'cancelled') return t('videoCancelled')
  if (item.state === 'failed') return t(errorKeys[item.error] ?? 'videoFailed')
  return t('videoDone')
}

/** 播放已发布的 MP4 预览；组件卸载时立即停止并释放。 */
export function VideoPlayer({ src, name, fail }: { src: string, name: string, fail: () => void }) {
  const ref = useRef<HTMLVideoElement>(null)
  useEffect(() => {
    const player = ref.current
    if (!player) return
    player.src = src
    // 自动播放可能被系统禁止，此时保留原生播放控件。
    void player.play().catch(() => {})
    return () => {
      player.pause()
      player.removeAttribute('src')
      player.load()
    }
  }, [src])
  return <video ref={ref} aria-label={name} controls controlsList="nodownload" playsInline onError={fail} />
}

/** 已发布海报的缩略图；海报未就绪或读取失败时显示占位。 */
export function VideoPoster({ access, token, lock, t, video }: {
  access: Pick<VideoAccess, 'VideoPoster'>, token: string, lock: () => void, t: Text,
  video: Pick<VideoRecord, 'id' | 'name' | 'poster'>
}) {
  const [src, setSrc] = useState<string>()
  useEffect(() => {
    if (!video.poster) return
    let closed = false
    void access.VideoPoster(token, video.id).then(result => {
      if (closed) return
      if (result.code === 'locked') return lock()
      const data = result.image
      if (result.code === 'ok' && typeof data === 'string' && data.length <= 5592408
        && data.startsWith('/9j/') && /^[A-Za-z0-9+/]+=*$/u.test(data)) setSrc('data:image/jpeg;base64,' + data)
    }).catch(() => { /* 海报缺失不阻断列表与播放。 */ })
    return () => { closed = true }
  }, [access, token, video.id, video.poster, lock])
  if (!src) return <span className="video-poster video-poster-empty" aria-hidden="true">{t('videos')}</span>
  return <img className="video-poster" src={src} alt={t('videoPoster') + ' ' + video.name} />
}

/** 导入视频、查看转码进度，并播放已授权的预览。锁定时随会话卸载。 */
export function Videos({ access, token, lock, t, paused }: { paused: boolean, access: VideoAccess, token: string, lock: () => void, t: Text }) {
  const [items, setItems] = useState<VideoRecord[]>()
  const [attempt, setAttempt] = useState(0)
  const [busy, setBusy] = useState(false)
  const [pending, setPending] = useState('')
  const [notice, setNotice] = useState<Key>()
  const [error, setError] = useState<Key>()
  const [track, setTrack] = useState<{ id: string, src?: string, failed?: boolean }>()

  useEffect(() => {
    if (paused) return
    let closed = false
    async function load() {
      try {
        const r = await access.Videos(token)
        if (closed) return
        if (r.code === 'locked') return lock()
        if (r.code === 'ok' && Array.isArray(r.videos) && r.videos.every(validVideo)) {
          setItems(r.videos)
          return
        }
      } catch {
        if (closed) return
      }
      if (!closed) setError('unavailable')
    }
    void load()
    return () => { closed = true }
  }, [access, token, lock, attempt, paused])

  // 有排队或进行中的任务时轮询状态；全部结束后停止，避免空转。
  useEffect(() => {
    if (paused || !items?.some(item => item.state === 'queued' || item.state === 'running')) return
    const timer = window.setTimeout(() => setAttempt(n => n + 1), 1500)
    return () => window.clearTimeout(timer)
  }, [items, paused])

  function replace(updated: VideoRecord) {
    setItems(list => list?.map(item => item.id === updated.id ? updated : item))
  }

  async function choose() {
    if (busy) return
    setBusy(true)
    setNotice(undefined)
    setError(undefined)
    try {
      const { code, video } = await access.ImportVideo(token)
      if (code === 'locked') return lock()
      if (code === 'cancelled') return setNotice('cancelled')
      if (code === 'ok' && validVideo(video)) {
        setItems(list => [video, ...(list ?? []).filter(item => item.id !== video.id)].slice(0, 20))
        setNotice(video.reused ? 'videoReused' : 'originalSaved')
        return
      }
      switch (code) {
        case 'invalidVideo':
        case 'largeVideo':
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
      const { code, stream } = await access.PlayVideo(token, id)
      if (code === 'locked') return lock()
      if (code === 'ok' && validVideoStream(stream)) {
        setTrack({ id, src: stream })
        return
      }
      if (code === 'previewPending') return setTrack({ id, failed: true })
    } catch {
      // 与解码失败共用条目内的重试入口。
    }
    setTrack({ id, failed: true })
  }

  async function act(id: string, action: (token: string, id: string) => Promise<{ code: string, video?: VideoRecord }>) {
    setPending(id)
    try {
      const { code, video } = await action(token, id)
      if (code === 'locked') return lock()
      if (code === 'ok' && validVideo(video)) {
        replace(video)
        setTrack(current => current?.id === id ? undefined : current)
        return
      }
      setError('unavailable')
    } catch {
      setError('unavailable')
    } finally {
      setPending('')
    }
  }

  return (
    <section className="videos">
      {hosted && <UploadPicker kind="videos" {...{ token, lock, t }} refresh={() => setAttempt(n => n + 1)} />}
      {!hosted && <div className="photo-picker">
        <div>
          <h2>{t('importVideo')}</h2>
          <p>{t('videoHelp')}</p>
        </div>
        {items && <button className="primary" disabled={busy} onClick={choose}>{t(busy ? 'working' : 'chooseVideo')}</button>}
      </div>}
      {notice && <p role="status">{t(notice)}</p>}
      {error && <p role="alert">{t(error)}</p>}
      {!items && !error && <p role="status">{t('working')}</p>}
      {items && <h3>{t('recentVideos')}</h3>}
      {items?.length === 0 && <p>{t('emptyVideos')}</p>}
      <ul>{items?.map(item => {
        const active = item.state === 'queued' || item.state === 'running'
        const canPlay = item.state === 'done' && item.preview
        return (
          <li key={item.id}>
            <VideoPoster {...{ access, token, lock, t }} video={item} />
            <div className="video-info">
              <strong><bdi>{item.name}</bdi></strong>
              <small>
                {item.format.toUpperCase()}
                {item.durationMs > 0 && ' · ' + durationText(item.durationMs)}
                {item.width > 0 && item.height > 0 && ' · ' + item.width + ' × ' + item.height}
                {' · ' + sizeText(item.size) + ' · '}<code>{item.id.slice(0, 8)}</code>
              </small>
              <p role={item.state === 'failed' ? 'alert' : 'status'}>{jobMessage(item, t)}</p>
              {track?.id === item.id && track.failed && <p role="alert">{t('videoPlaybackFailed')}</p>}
            </div>
            <div className="video-actions">
              <TrashButton {...{ access, token, t, lock }} kind="asset" id={item.id} name={item.name} done={() => { setTrack(undefined); setAttempt(n => n + 1) }} />
              {hosted && canPlay && <Favorite token={token} id={item.id} name={item.name} kind="video" t={t} />}
              {active && <button className="outline" disabled={pending === item.id}
                aria-label={t('cancelVideo') + ' ' + item.name + ' ' + item.id.slice(0, 8)}
                onClick={() => void act(item.id, access.CancelVideo)}>{t(pending === item.id ? 'working' : 'cancelVideo')}</button>}
              {(item.state === 'failed' || item.state === 'cancelled') && <button className="outline" disabled={pending === item.id}
                aria-label={t('retry') + ' ' + item.name + ' ' + item.id.slice(0, 8)}
                onClick={() => void act(item.id, access.RetryVideo)}>{t(pending === item.id ? 'working' : 'retry')}</button>}
              {canPlay && (track?.id === item.id
                ? track.failed
                  ? <button className="outline" onClick={() => play(item.id)}>{t('retry')}</button>
                  : track.src
                    ? <VideoPlayer src={track.src} name={item.name} fail={() => setTrack({ id: item.id, failed: true })} />
                    : <span role="status">{t('working')}</span>
                : <button className="outline" disabled={!!track && !track.failed && !track.src}
                    aria-label={t('playVideo') + ' ' + item.name + ' ' + item.id.slice(0, 8)}
                    onClick={() => play(item.id)}>{t('playVideo')}</button>)}
            </div>
          </li>
        )
      })}</ul>
    </section>
  )
}
