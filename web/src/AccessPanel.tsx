import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { People, type ProfileAccess } from './People'
import type { translate } from './i18n'

type Reply = { code: string, token?: string, archive?: string }
type Access = ProfileAccess & {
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

type Phase = 'starting' | 'setup' | 'locked' | 'open' | 'failed'
type Message = 'invalid' | 'mismatch' | 'denied' | 'wait' | 'exists' | 'unavailable' | 'lockFailed'
type Text = (key: Parameters<typeof translate>[1]) => string

/** 桌面管理员入口。只有 Go 确认会话后才能显示档案，页面重载时重新验证。 */
export function AccessPanel({ t }: { t: Text }) {
  const [phase, setPhase] = useState<Phase>('starting')
  const [message, setMessage] = useState<Message>()
  const [busy, setBusy] = useState(false)
  const [session, setSession] = useState<{ archive: string, token: string }>()
  const password = useRef<HTMLInputElement>(null)
  const confirmation = useRef<HTMLInputElement>(null)
  const access = window.go?.main?.Access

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
    const value = password.current.value
    const repeat = confirmation.current?.value ?? ''
    event.currentTarget.reset()
    setBusy(true)
    setMessage(undefined)
    try {
      const reply = phase === 'setup' ? await access.Create(value, repeat) : await access.Unlock(value)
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
          const view = await access.Archive(reply.token)
          if (view.code !== 'ok' || !view.archive || !/^[a-f0-9]{32}$/.test(view.archive)) break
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
    setPhase('failed')
    setBusy(true)
    try {
      if ((await access?.Lock())?.code !== 'locked') throw new Error()
      setPhase('locked')
    } catch {
      setMessage('lockFailed')
    } finally {
      setBusy(false)
    }
  }, [access])

  if (phase === 'open' && access && session) {
    return <People access={access} {...session} lock={lock} t={t} />
  }

  const setup = phase === 'setup'
  return (
    <section className="access" aria-busy={busy}>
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
        <form key={phase} onSubmit={submit}>
          <h2>{t(setup ? 'create' : 'unlock')}</h2>
          {setup && <p id="guidance">{t('guidance')}</p>}
          <label htmlFor="password">{t('password')}</label>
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
        </form>
      )}
    </section>
  )
}
