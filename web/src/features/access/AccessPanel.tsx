// 登录、锁定与会话入口。Sign-in, locking and session access.

import { beginCache, clearSession } from '../offline/store'
import { Settings } from '../settings/Settings'
import { hosted, httpAccess } from '../../shared/http'
import { Recovery } from './Recovery'
import { Shared } from '../stories/Stories'
import { Preflight } from '../backup/Preflight'
import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { People, type ProfileAccess } from '../people/People'
import type { translate } from '../../shared/i18n'

type Reply = { code: string, token?: string, archive?: string }
/** 桌面和本机服务共用的交互接口。 */
export type Access = ProfileAccess & {
  Narration?(token: string, id: string, info: { name: string, size: number, sha256: string }, offset: number,
    encoded: string): Promise<{ code: string, upload?: { id: string, offset: number } }>
  Preferences?(english: boolean, dark: boolean, admin: boolean, linked: boolean, blocked: boolean):
    Promise<{ english: boolean, dark: boolean, profile: boolean, storage: boolean } | null>
  Begin(): Promise<Reply>
  Create(password: string, confirmation: string): Promise<Reply>
  Unlock(password: string): Promise<Reply>
  Archive(token: string): Promise<Reply>
  Lock(): Promise<Reply>
}

declare global {
  interface Window {
    go?: { main?: { Access?: Access } }
    wails?: unknown
  }
}

const browser = hosted ? httpAccess() : undefined

type Phase = 'starting' | 'setup' | 'locked' | 'open' | 'failed'
type Message = 'invalid' | 'mismatch' | 'denied' | 'wait' | 'exists' | 'unavailable' | 'lockFailed'
type Text = (key: Parameters<typeof translate>[1]) => string

/** 桌面管理员入口。只有 Go 确认会话后才能显示档案，页面重载时重新验证。 */
export function AccessPanel({ t }: { t: Text }) {
  const [firstRun, guide] = useState(false)
  const [resetting, reset] = useState(false)
  const [moved, setMoved] = useState(false)
  const [restored, setRestored] = useState(false)
  const [checking, check] = useState(false)
  const [member, asMember] = useState(false)
  const [phase, setPhase] = useState<Phase>('starting')
  const [message, setMessage] = useState<Message>()
  const [busy, setBusy] = useState(false)
  const [session, setSession] = useState<{ archive: string, token: string }>()
  const password = useRef<HTMLInputElement>(null)
  const confirmation = useRef<HTMLInputElement>(null)
  const access = browser ?? window.go?.main?.Access

  useEffect(() => {
    if (phase !== 'starting') return
    let cancelled = false
    let timer: number
    async function begin() {
      try {
        const reply = await access?.Begin()
        if (cancelled) return
        if (reply?.code === 'starting') {
          // Windows 和 Linux 在窗口初始化后才可打开原生目录选择器。
          timer = window.setTimeout(begin, 300)
          return
        }
        if (reply?.code === 'setup' || reply?.code === 'locked') {
          setPhase(reply.code)
          return
        }
      } catch {
        if (cancelled) return
      }
      setMessage('unavailable')
      setPhase('failed')
    }
    timer = window.setTimeout(begin, 0)
    return () => {
      cancelled = true
      window.clearTimeout(timer)
    }
  }, [access, phase])

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy || !access || !password.current) return
    setMoved(false)
    setRestored(false)
    const login = String(new FormData(event.currentTarget).get('login') ?? '')
    const value = password.current.value
    const repeat = confirmation.current?.value ?? ''
    event.currentTarget.reset()
    setBusy(true)
    setMessage(undefined)
    try {
      const reply = phase === 'setup' ? await access.Create(value, repeat) : member ? await access.UnlockMember(login, value) : await access.Unlock(value)
      switch (reply.code) {
        case 'exists':
          setPhase('locked')
          setMessage('exists')
          return
        case 'invalid':
        case 'mismatch':
        case 'denied':
        case 'wait':
          setMessage(reply.code)
          return
        case 'ok': {
          if (!reply.token) break
          if (hosted) await beginCache()
          if (member) {
            setSession({ archive: '', token: reply.token })
            setPhase('open')
            return
          }
          const view = await access.Archive(reply.token)
          if (view.code !== 'ok' || !view.archive || !/^[a-f0-9]{32}$/.test(view.archive)) break
          guide(phase === 'setup')
          setSession({ archive: view.archive, token: reply.token })
          setPhase('open')
          return
        }
      }
      setPhase('failed')
      setMessage('unavailable')
    } catch {
      setPhase('failed')
      setMessage('unavailable')
    } finally {
      setBusy(false)
      password.current?.focus()
    }
  }

  const lock = useCallback(async () => {
    // 立即移除受保护视图。只有后台确认撤销后才显示解锁表单。
    setSession(undefined)
    asMember(false)
    setPhase('failed')
    setBusy(true)
    try {
      if (hosted) await clearSession()
      if ((await access?.Lock())?.code !== 'locked') throw new Error()
      setPhase('locked')
    } catch {
      setMessage('lockFailed')
    } finally {
      setBusy(false)
    }
  }, [access])

  useEffect(() => {
    if (!hosted || !session) return
    const timer = window.setTimeout(() => void lock(), 30 * 60 * 1000)
    return () => window.clearTimeout(timer)
  }, [session, lock])

  if (phase === 'open' && access && session) {
    if (firstRun && !member) return <section className="access">
      <Settings />
      <Recovery {...{ access, t }} token={session.token} close={() => guide(false)} done={lock} />
    </section>
    if (member) return <><Settings /><Shared token={session.token} access={access} t={t} lock={lock} /></>
    return <People relocated={() => { setMoved(true); void lock() }} access={access} {...session} lock={lock} t={t} />
  }

  if (phase === 'locked' && resetting && access) return <section className="access">
    <Settings />
    <Recovery {...{ access, t }} close={() => reset(false)} done={() => { reset(false); setMessage(undefined) }} />
  </section>

  const setup = phase === 'setup'
  if (setup && checking && access) return <section className="access">
    <Settings />
    <Preflight access={access} token="" t={t}
      restored={() => { check(false); setMessage(undefined); setRestored(true); setPhase('locked') }} close={() => check(false)} lock={() => { check(false); setPhase('starting') }} />
  </section>
  return (
    <section className="access" aria-busy={busy}>
      <Settings />
      {phase === 'starting' || (phase === 'failed' && busy) ? (
        <p role="status">{t('working')}</p>
      ) : phase === 'failed' ? (
        <>
          <p role="alert">{t(message ?? 'unavailable')}</p>
          <button className="primary" onClick={() => { setMessage(undefined); setPhase('starting') }}>
            {t('retry')}
          </button>
        </>
      ) : (
        <form key={member ? 'member' : phase} onSubmit={submit}>
          <h2>{t(setup ? 'create' : 'unlock')}</h2>
          {moved && <p role="status">{t('storageChanged')}</p>}
          {restored && <p role="status">{t('restoreDone')}</p>}
          {setup && <p id="guidance">{t('guidance')}</p>}
          {member && <label>{t('memberLogin')}<input name="login" required autoComplete="username" /></label>}
          <label htmlFor="password">{t(member ? 'memberPassword' : 'password')}</label>
          <input id="password" ref={password} type="password" required autoFocus readOnly={busy}
            aria-describedby={setup ? 'guidance' : undefined}
            autoComplete={setup ? 'new-password' : 'current-password'} />
          {setup && (
            <>
              <label htmlFor="confirmation">{t('confirmation')}</label>
              <input id="confirmation" ref={confirmation} type="password" required readOnly={busy}
                autoComplete="new-password" />
            </>
          )}
          {message && <p role="alert">{t(message)}</p>}
          <button className="primary" disabled={busy}>
            {t(busy ? 'working' : setup ? 'createAndOpen' : 'unlock')}
          </button>
          {!setup && !member && <button type="button" className="outline" disabled={busy} onClick={() => reset(true)}>{t('resetAccess')}</button>}
          {!setup && <button type="button" className="outline" disabled={busy} onClick={() => {
            asMember(!member); setMessage(undefined); setRestored(false)
          }}>{t(member ? 'adminSignIn' : 'memberSignIn')}</button>}
          {setup && <button type="button" className="outline" disabled={busy} onClick={() => check(true)}>{t('inspectBackup')}</button>}
        </form>
      )}
    </section>
  )
}
