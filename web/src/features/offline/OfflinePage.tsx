// 断网页面仅支持本次登录的只读收藏。Offline reloads expose only this session's cached previews.
import { useEffect, useState } from 'react'
import type { translate } from '../../shared/i18n'
import { clearSession, current } from './store'
import { Favorites } from './Favorites'
import { Settings } from '../settings/Settings'

export function OfflinePage({ t }: { t(key: Parameters<typeof translate>[1]): string }) {
  const [session, setSession] = useState(current)
  function lock() {
    setSession(undefined)
    void clearSession()
  }
  useEffect(() => {
    // 离线页不持有令牌，重连后必须重新认证。Require sign-in after reconnecting a reloaded tab.
    const reconnect = () => { void clearSession().finally(() => location.reload()) }
    const timer = window.setTimeout(lock, Math.max(0, (session?.expires ?? 0) - Date.now()))
    window.addEventListener('online', reconnect)
    return () => { window.clearTimeout(timer); window.removeEventListener('online', reconnect) }
  }, [session])
  return <section className="directory">
    <Settings />
    {session ? <Favorites t={t} lock={lock} /> : <p>{t('offlineLocked')}</p>}
    <button className="outline" onClick={() => location.reload()}>{t('retry')}</button>
  </section>
}
