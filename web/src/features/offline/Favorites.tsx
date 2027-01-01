// 收藏操作和本机预览列表。Manage verified previews without exposing local paths.
import { useEffect, useRef, useState } from 'react'
import type { translate } from '../../shared/i18n'
import { httpAccess, checkPreviews } from '../../shared/http'
import { current, list, remove, save, type Item } from './store'
import { preview, type Kind } from './preview'

type Key = Parameters<typeof translate>[1]
type Text = (key: Key) => string
const changed = 'homememo-favorites'
const refresh = () => window.dispatchEvent(new Event(changed))

export function Favorite({ token, id, name, kind, t }: {
  token: string, id: string, name: string, kind: Kind, t: Text
}) {
  const [message, notify] = useState<Key>()
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    const reset = () => notify(undefined)
    window.addEventListener(changed, reset)
    window.addEventListener('online', reset)
    return () => {
      window.removeEventListener(changed, reset)
      window.removeEventListener('online', reset)
    }
  }, [])
  async function cache() {
    setBusy(true)
    try {
      const scope = current()?.scope
      if (!scope || !('serviceWorker' in navigator)) throw Error()
      const registration = await navigator.serviceWorker.register('/offline.js')
      if (!registration.active) await Promise.race([navigator.serviceWorker.ready, new Promise((_, reject) => setTimeout(reject, 10000))])
      const data = await preview(httpAccess(), token, id, kind)
      if (!(await checkPreviews(token, [id])).includes(id)) throw Error()
      await save({ scope, id, name, data })
      refresh()
      notify('cachedPreview')
    } catch (error) {
      notify(error instanceof DOMException && error.name === 'QuotaExceededError' ? 'offlineQuota' : 'offlineError')
    } finally { setBusy(false) }
  }
  return <div className="flex flex-wrap items-center gap-1">
    <button type="button" className="outline" onClick={cache} disabled={busy}>
      {t(busy ? 'working' : 'saveOffline')}
    </button>
    {message && <small role="status">{t(message)}</small>}
  </div>
}

function LocalMedia({ item }: { item: Item }) {
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const node = ref.current!.querySelector('img,video,audio') as HTMLImageElement | HTMLMediaElement
    const url = URL.createObjectURL(item.data)
    node.src = url
    return () => { node.removeAttribute('src'); URL.revokeObjectURL(url) }
  }, [item])
  return <div ref={ref}>
    {item.data.type === 'image/jpeg' ? <img className="max-h-72 max-w-full" alt={item.name} />
      : item.data.type === 'video/mp4' ? <video className="max-h-72 max-w-full" controls aria-label={item.name} />
        : <audio className="max-w-full" controls aria-label={item.name} />}
  </div>
}

export function Favorites({ t, token, lock }: { t: Text, token?: string, lock(): void }) {
  const [open, show] = useState(!token)
  const [items, setItems] = useState<Item[]>([])
  const [failed, fail] = useState(false)
  const [version, reload] = useState(0)
  const dialog = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const node = dialog.current!
    if (open) node.showModal()
    return () => node.close()
  }, [open])
  useEffect(() => {
    const again = () => reload(n => n + 1)
    window.addEventListener(changed, again)
    window.addEventListener('online', again)
    return () => {
      window.removeEventListener(changed, again)
      window.removeEventListener('online', again)
    }
  }, [])
  useEffect(() => {
    let stale = false
    async function read() {
      const scope = current()?.scope
      if (!scope) throw Error()
      let rows = await list(scope)
      if (token && rows.length && navigator.onLine) {
        const allowed = new Set(await checkPreviews(token, rows.map(row => row.id)))
        if (stale) return
        for (const row of rows) if (!allowed.has(row.id)) await remove(scope, row.id)
        rows = rows.filter(row => allowed.has(row.id))
      }
      if (!stale) { setItems(open ? rows : []); fail(false) }
    }
    void read().catch(() => { if (!stale) { fail(true); setItems([]) } })
    return () => { stale = true }
  }, [open, version, token])
  async function clear(id?: string) {
    const scope = current()?.scope
    if (!scope) return
    try { await remove(scope, id); refresh() } catch { fail(true) }
  }
  return <>
    <button className="outline" onClick={() => show(true)}>{t('offlineList')}</button>
    <dialog ref={dialog} aria-label={t('offlineList')} onCancel={e => {
      if (!token) e.preventDefault()
      else show(false)
    }} className="w-[min(40rem,94vw)] rounded-xl border-0 bg-(--surface) p-5 text-(--ink) shadow-xl backdrop:bg-black/40">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2>{t('offlineList')}</h2>
        <button className="outline" onClick={() => token ? show(false) : lock()}>{t(token ? 'closePreview' : 'lock')}</button>
      </div>
      <p className="text-sm">{t('offlineHint')}</p>
      {failed ? <p role="alert">{t('offlineError')}</p> : !items.length && <p>{t('offlineEmpty')}</p>}
      {items.map(item => <div key={item.id} className="my-4 grid min-w-0 gap-2 rounded-lg bg-(--hill) p-3">
        <strong className="wrap-anywhere">{item.name} · {Math.ceil(item.data.size / 1024)} KiB</strong>
        <LocalMedia item={item} />
        <button className="outline justify-self-start" onClick={() => clear(item.id)}>{t('removeOffline')}</button>
      </div>)}
      {!!items.length && <button className="outline" onClick={() => clear()}>{t('clearOffline')}</button>}
    </dialog>
  </>
}
