// 回收站与逐项确认。Confirm each operation before changing an archive record.
import { useEffect, useRef, useState } from 'react'
import type { translate } from '../../shared/i18n'
import { current, remove } from '../offline/store'

type Item = { id: string, kind: 'story' | 'asset', name: string, expires: number }
type Action = 'move' | 'restore' | 'purge'
type Request = { action: 'list' } | (Pick<Item, 'id' | 'kind'> & { action: Action, confirm: true })
/** 回收站接口。Owner-scoped trash actions. */
export type TrashAccess = {
  Trash(token: string, request: Request): Promise<{ code: string, trash?: Item[] }>
}
type Props = {
  access: TrashAccess, token: string, lock(): void, t(key: Parameters<typeof translate>[1]): string
}
const labels = { move: 'trashMove', restore: 'trashRestore', purge: 'trashPurge' } as const

/** 逐条确认，清理当前离线预览。Confirm and evict any local preview. */
export function TrashButton({ access, token, lock, t, id, kind, name, action = 'move', done }: Props &
  Pick<Item, 'id' | 'kind' | 'name'> & { action?: Action, done(items: Item[]): void }) {
  const dialog = useRef<HTMLDialogElement>(null)
  const [open, show] = useState(false)
  const [busy, wait] = useState(false)
  const [error, fail] = useState<'trashFailed' | 'trashPending'>()
  async function submit() {
    wait(true)
    try {
      const result = await access.Trash(token, { action, kind, id, confirm: true })
      if (result.code === 'locked') return lock()
      if (result.code === 'trashPending') return fail('trashPending')
      if (result.code !== 'ok' || !result.trash) throw Error()
      const scope = current()?.scope
      if (scope && kind === 'asset' && action !== 'restore') {
        try { await remove(scope, id) } catch { return lock() }
        window.dispatchEvent(new Event('homememo-favorites'))
      }
      dialog.current?.close()
      done(result.trash)
    } catch { fail('trashFailed') }
    finally { wait(false) }
  }
  return <>
    <button type="button" className="outline" onClick={() => { fail(undefined); show(true); dialog.current?.showModal() }}>{t(labels[action])}</button>
    <dialog ref={dialog} onClose={() => show(false)} aria-label={t(labels[action])} onCancel={event => { if (busy) event.preventDefault() }}
      className="max-w-sm rounded-2xl border-0 p-6 text-left wrap-anywhere backdrop:bg-black/40">
      <h3>{t(labels[action])}</h3>
      {open && <bdi>{name}</bdi>}
      <p>{t(action === 'purge' ? 'trashWarning' : action === 'move' ? 'trashHint' : 'trashLinks')}</p>
      {error && <p role="alert">{t(error)}</p>}
      <div className="flex flex-wrap justify-end gap-3">
        <button type="button" disabled={busy} className="outline" onClick={() => dialog.current?.close()}>{t('cancel')}</button>
        <button type="button" disabled={busy} onClick={submit}>{t(busy ? 'working' : labels[action])}</button>
      </div>
    </dialog>
  </>
}

/** 管理员回收站。List restorable entries and their retention deadlines. */
export function Trash(props: Props & { reload(): void }) {
  const { access, token, lock, t, reload } = props
  const [items, setItems] = useState<Item[]>()
  const [error, fail] = useState<'trashPending' | 'trashFailed'>()
  const [attempt, retry] = useState(0)
  useEffect(() => {
    let stopped = false
    access.Trash(token, { action: 'list' }).then(result => {
      if (stopped) return
      if (result.code === 'locked') return lock()
      if (result.code !== 'ok' || !result.trash) return fail(result.code === 'trashPending' ? 'trashPending' : 'trashFailed')
      setItems(result.trash)
    }).catch(() => { if (!stopped) fail('trashFailed') })
    return () => { stopped = true }
  }, [access, token, lock, attempt])
  function done(next: Item[]) { setItems(next); reload() }
  return <section className="mx-auto grid max-w-4xl gap-4 p-5">
    <h2>{t('trash')}</h2><p>{t('trashHint')}</p>
    {error ? <><p role="alert">{t(error)}</p><button onClick={() => { fail(undefined); retry(n => n + 1) }}>{t('retry')}</button></>
      : !items ? <p role="status">{t('working')}</p> : !items.length && <p>{t('trashEmpty')}</p>}
    {items?.map(item => <article key={item.kind + item.id} className="flex flex-wrap items-center gap-3 rounded-xl bg-(--hill) p-4">
      <div className="grid min-w-0 flex-1 gap-1 wrap-anywhere">
        <strong><bdi>{item.name}</bdi></strong>
        <small>{t(item.kind === 'story' ? 'stories' : 'trashAsset')} · {t('trashExpires')} {new Date(item.expires * 1000).toLocaleString()}</small>
      </div>
      <TrashButton {...props} {...item} action="restore" done={done} />
      <TrashButton {...props} {...item} action="purge" done={done} />
    </article>)}
  </section>
}
