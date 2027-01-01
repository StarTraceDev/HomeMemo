// 照片导入、列表与预览。Photo import, listing and previews.

import { UploadPicker } from './UploadPicker'
import { TrashButton, type TrashAccess } from '../trash/Trash'
import { Favorite } from '../offline/Favorites'
import { hosted } from '../../shared/http'
import { useEffect, useRef, useState } from 'react'
import type { translate } from '../../shared/i18n'

type Photo = { id: string, name: string, width: number, height: number, size: number, reused: boolean }
type Issue = 'noSpace' | 'invalidPhoto' | 'largePhoto' | 'damagedPhoto' | 'importBusy' | 'importFailed'
type Notice = 'cancelled' | 'reused' | 'originalSaved'

/** 桌面照片接口，只传会话标识，文件由本机选择器读取。 */
export type PhotoAccess = TrashAccess & {
  PhotoPreview(token: string, id: string, large: boolean): Promise<{ code: string, image?: string }>
  ImportPhoto(token: string): Promise<{ code: string, photo?: Photo }>
  Photos(token: string): Promise<{ code: string, photos?: Photo[] }>
}

type Props = {
  access: PhotoAccess
  token: string
  t: (key: Parameters<typeof translate>[1]) => string
  lock: () => void
}

function valid(p: Photo | undefined): p is Photo {
  return !!p && typeof p.id === 'string' && !!p.id && typeof p.name === 'string'
    && typeof p.reused === 'boolean' && [p.width, p.height, p.size].every(n => Number.isSafeInteger(n) && n > 0)
}

/** 显示最近导入的照片记录。只有后台完成文件校验并提交后才报告成功。 */
export function Photos(props: Props) {
  const { access, token, lock, t } = props
  const [selected, setSelected] = useState<Photo>()
  const [photos, setPhotos] = useState<Photo[]>()
  const [error, setError] = useState<Issue>()
  const [notice, setNotice] = useState<Notice>()
  const [busy, setBusy] = useState(false)
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    let closed = false
    async function load() {
      try {
        const r = await access.Photos(token)
        if (closed) return
        if (r.code === 'locked') return lock()
        if (r.code === 'ok' && Array.isArray(r.photos) && r.photos.every(valid)) {
          setPhotos(r.photos)
          return
        }
      } catch {
        if (closed) return
      }
      setError('importFailed')
    }
    void load()
    return () => { closed = true }
  }, [access, token, lock, attempt])

  async function choose() {
    if (busy) return
    setBusy(true)
    setNotice(undefined)
    setError(undefined)
    try {
      const { code, photo } = await access.ImportPhoto(token)
      if (code === 'locked') return lock()
      if (code === 'cancelled') return setNotice('cancelled')
      if (code === 'ok' && valid(photo)) {
        setPhotos(list => [photo, ...(list ?? [])].slice(0, 20))
        setNotice(photo.reused ? 'reused' : 'originalSaved')
        return
      }
      switch (code) {
        case 'noSpace':
        case 'invalidPhoto':
        case 'largePhoto':
        case 'damagedPhoto':
        case 'importBusy':
          return setError(code)
      }
      setError('importFailed')
    } catch {
      setError('importFailed')
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className="photos">
      {hosted && <UploadPicker kind="photos" {...{ token, lock, t }} refresh={() => setAttempt(n => n + 1)} />}
      {!hosted && <div className="photo-picker">
        <div>
          <h2>{t('importPhoto')}</h2>
          <p>{t('photoHelp')}</p>
        </div>
        {photos && <button className="primary" onClick={choose} disabled={busy}>{t(busy ? 'working' : 'choosePhoto')}</button>}
      </div>}
      {error && <p role="alert">{t(photos ? error : 'unavailable')}</p>}
      {!photos && error && <button onClick={() => { setError(undefined); setAttempt(n => n + 1) }}>{t('retry')}</button>}
      {!photos && !error && <p role="status">{t('working')}</p>}
      {notice && <p role="status">{t(notice)}</p>}
      {photos && (
        <>
          <h3>{t('recentPhotos')}</h3>
          {!photos.length && <p>{t('emptyPhotos')}</p>}
          <ul>{photos.map(p => (
            <li key={p.id}>
              <Preview {...props} photo={p} open={() => setSelected(p)} />
              <div className="photo-info">
                <TrashButton {...{ access, token, t, lock }} kind="asset" id={p.id} name={p.name} done={() => { setSelected(undefined); setAttempt(n => n + 1) }} />
              {hosted && <Favorite token={token} id={p.id} name={p.name} kind="photo" t={t} />}
                <strong><bdi>{p.name}</bdi></strong>
                <small>{p.width} × {p.height} · {Math.ceil(p.size / 1024)} KiB · <code>{p.id.slice(0, 8)}</code></small>
              </div>
            </li>
          ))}</ul>
        </>
      )}
      {selected && <Viewer {...props} photo={selected} close={() => setSelected(undefined)} />}
    </section>
  )
}

// 缩略图逐张请求，避免排队时间耗尽桌面调用的超时。弹窗直接请求大图。
let thumbnails = Promise.resolve()

/** 共享照片缩略图和适屏预览，嵌入表单时不触发提交。 */
export function Preview({ photo, token, access, lock, t, open }: Props & { photo: Pick<Photo, 'id' | 'name'>, open?: () => void }) {
  const [src, setSrc] = useState<string>()
  const [failed, setFailed] = useState(false)
  const [attempt, setAttempt] = useState(0)
  const large = !open
  useEffect(() => {
    let closed = false
    async function load() {
      if (closed) return
      try {
        const result = await access.PhotoPreview(token, photo.id, large)
        if (closed) return
        if (result.code === 'locked') return lock()
        const data = result.image
        if (result.code === 'ok' && typeof data === 'string' && data.length <= 5592408
          && data.startsWith('/9j/') && /^[A-Za-z0-9+/]+=*$/u.test(data)) {
          setSrc('data:image/jpeg;base64,' + data)
          return
        }
      } catch {
        if (closed) return
      }
      setFailed(true)
    }
    if (large) void load()
    else thumbnails = thumbnails.then(load, load)
    return () => { closed = true }
  }, [access, token, photo.id, large, attempt, lock])

  if (failed) return (
    <div className="photo-error">
      <span>{t('previewFailed')}</span>
      <button type="button" className="outline" onClick={() => { setSrc(undefined); setFailed(false); setAttempt(n => n + 1) }}>
        {t('retry')}
      </button>
    </div>
  )
  if (!src) return <span className="photo-wait" aria-live="polite">{t('previewLoading')}</span>
  const img = <img src={src} alt={large ? photo.name : ''} onError={() => setFailed(true)} />
  if (!open) return img
  return (
    <button type="button" className="photo-thumb" aria-label={t('previewPhoto') + ' ' + photo.name + ' ' + photo.id.slice(0, 8)}
      aria-haspopup="dialog" onClick={open}>{img}</button>
  )
}

/** 展示已授权的适屏照片，关闭后恢复触发按钮的焦点。 */
export function Viewer({ close, ...props }: Props & { photo: Pick<Photo, 'id' | 'name'>, close: () => void }) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const dialog = ref.current
    const opener = document.activeElement
    dialog?.showModal()
    return () => {
      dialog?.close()
      if (opener instanceof HTMLElement && opener.isConnected) opener.focus()
    }
  }, [])
  return (
    <dialog className="photo-viewer" ref={ref} aria-labelledby="preview-name" onCancel={event => { event.preventDefault(); close() }}>
      <header>
        <strong id="preview-name"><bdi>{props.photo.name}</bdi></strong>
        <button type="button" className="outline" onClick={() => { ref.current?.close(); close() }}>{props.t('closePreview')}</button>
      </header>
      <Preview {...props} />
    </dialog>
  )
}
