import { useEffect, useState } from 'react'
import type { translate } from './i18n'
import './photos.css'

type Photo = { id: string, name: string, width: number, height: number, size: number, reused: boolean }
type Issue = 'noSpace' | 'invalidPhoto' | 'largePhoto' | 'damagedPhoto' | 'importBusy' | 'importFailed'
type Notice = 'cancelled' | 'reused' | 'originalSaved'

/** 桌面照片接口，只传会话标识，文件由本机选择器读取。 */
export type PhotoAccess = {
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
export function Photos({ access, token, lock, t }: Props) {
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
      <div className="photo-picker">
        <div>
          <h2>{t('importPhoto')}</h2>
          <p>{t('photoHelp')}</p>
        </div>
        {photos && <button className="primary" onClick={choose} disabled={busy}>{t(busy ? 'working' : 'choosePhoto')}</button>}
      </div>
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
              <strong><bdi>{p.name}</bdi></strong>
              <small>{p.width} × {p.height} · {Math.ceil(p.size / 1024)} KiB · <code>{p.id.slice(0, 8)}</code></small>
            </li>
          ))}</ul>
        </>
      )}
    </section>
  )
}
