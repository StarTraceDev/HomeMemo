// 分支提名与接任确认。Review pending responsibilities without exposing private records.
import { useEffect, useState } from 'react'
import type { translate } from '../../shared/i18n'

type Offer = { id: string, root: string, nominee: string, count: number }
type Action = 'list' | 'accept' | 'cancel'
/** 提名接口。Session-bound handover requests. */
export type OfferAccess = {
  Offers(token: string, id: string, action: Action, confirmed: boolean): Promise<{ code: string, offers?: Offer[] }>
}
type Props = {
  access: OfferAccess, token: string, t(key: Parameters<typeof translate>[1]): string,
  lock(): void, name?(id: string): string, accepted?(): void
}

/** 接受前只显示职责摘要。Show only scope metadata until acceptance. */
export function Offers({ access, token, t, lock, name, accepted }: Props) {
  const [items, set] = useState<Offer[]>([])
  const [failed, fail] = useState(false)
  const [busy, wait] = useState(false)
  useEffect(() => {
    let stale = false
    if (!access.Offers) return
    void access.Offers(token, '', 'list', false).then(result => {
      if (stale) return
      if (result.code === 'locked') return lock()
      if (result.code === 'ok' && result.offers) set(result.offers)
      else fail(true)
    }).catch(() => { if (!stale) fail(true) })
    return () => { stale = true }
  }, [access, token, lock])
  async function resolve(id: string, action: Action) {
    wait(true)
    fail(false)
    try {
      const result = await access.Offers(token, id, action, true)
      if (result.code === 'locked') return lock()
      if (result.code !== 'ok' || !result.offers) return fail(true)
      set(result.offers)
      if (action === 'accept') accepted?.()
    } catch { fail(true) }
    finally { wait(false) }
  }
  return <>
    {failed && <p role="alert">{t('offerError')}</p>}
    {items.map(item => <form key={item.id} className="my-3 grid gap-3 rounded-xl bg-(--hill) p-4" onSubmit={event => {
      event.preventDefault()
      const button = (event.nativeEvent as SubmitEvent).submitter
      void resolve(item.id, !name && button?.getAttribute('value') === 'accept' ? 'accept' : 'cancel')
    }}>
      <strong>{t('pendingRole')} · {name ? name(item.root) + ' → ' + name(item.nominee) : item.root.slice(0, 8)}</strong>
      <small>{t('reviewRole')} · {item.count}</small>
      <label><input type="checkbox" required />{t('confirmScope')}</label>
      <div className="flex flex-wrap gap-2">
        {!name && <button value="accept" disabled={busy} className="primary">{t('acceptRole')}</button>}
        <button value="cancel" disabled={busy} className="outline">{t(name ? 'cancelRole' : 'declineRole')}</button>
      </div>
    </form>)}
  </>
}
