// 管理员离线恢复。Keep recovery secrets in the active form only.
import { useState, type FormEvent } from 'react'
import type { translate } from '../../shared/i18n'

type Key = Parameters<typeof translate>[1]
type Reply = { code: string, recoveryCode?: string }
/** 桌面和回环服务的恢复接口。Recovery operations for both transports. */
export type RecoveryAccess = {
  Recovery(token: string, action: 'issue' | 'activate', value: string): Promise<Reply>
  Recover(code: string, password: string, repeat: string): Promise<Reply>
}
type Props = { access: RecoveryAccess, token?: string, t(key: Key): string, done(): void, close(): void }

/** 只在核对前展示一次。Show the generated code only until verification starts. */
export function Recovery({ access, token, t, done, close }: Props) {
  const [step, setStep] = useState<'issue' | 'copy' | 'activate' | 'reset' | 'success'>(token ? 'issue' : 'reset')
  const [code, show] = useState('')
  const [error, fail] = useState<Key>()
  const [busy, wait] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return
    const form = event.currentTarget
    const data = new FormData(form)
    const field = (name: string) => String(data.get(name) ?? '')
    form.reset()
    wait(true)
    fail(undefined)
    try {
      const result = token
        ? await access.Recovery(token, step === 'issue' ? 'issue' : 'activate', field('value'))
        : await access.Recover(field('value'), field('password'), field('repeat'))
      if (result.code === 'locked') return done()
      if (result.code !== 'ok') {
        switch (result.code) {
          case 'wait': case 'invalid': case 'mismatch': return fail(result.code)
          case 'denied': return fail('recoveryDenied')
          default: return fail('unavailable')
        }
      }
      if (step === 'issue') {
        if (!result.recoveryCode) return fail('unavailable')
        show(result.recoveryCode)
        setStep('copy')
      } else if (token) done()
      else setStep('success')
    } catch { fail('unavailable') }
    finally { wait(false) }
  }

  return <section className="mx-auto grid w-full max-w-lg gap-4 p-5">
    <h2>{t(token ? 'recovery' : 'resetAccess')}</h2>
    {step === 'success' ? <>
      <p role="status">{t('recoveryDone')}</p>
      <button className="primary" onClick={done}>{t('adminSignIn')}</button>
    </> : step === 'copy' ? <>
      <p>{t('copyRecovery')}</p>
      <code className="select-all rounded-lg bg-(--hill) p-4 text-lg wrap-anywhere">{code}</code>
      <button className="primary" onClick={() => { show(''); setStep('activate') }}>{t('savedRecovery')}</button>
    </> : <form key={step} className="grid gap-4" onSubmit={submit}>
      <p>{t(step === 'issue' ? 'issueHint' : step === 'activate' ? 'activateHint' : 'resetHint')}</p>
      <label>{t(step === 'issue' ? 'password' : 'recovery')}
        <input name="value" type="password" required readOnly={busy} autoComplete={step === 'issue' ? 'current-password' : 'off'} />
      </label>
      {step === 'reset' && <>
        <label>{t('newAdmin')}<input name="password" type="password" required readOnly={busy} autoComplete="new-password" /></label>
        <label>{t('newAdminRepeat')}<input name="repeat" type="password" required readOnly={busy} autoComplete="new-password" /></label>
      </>}
      {error && <p role="alert">{t(error)}</p>}
      <button className="primary" disabled={busy}>{t(busy ? 'working' : step === 'issue' ? 'issueRecovery' : step === 'activate' ? 'activateRecovery' : 'resetAccess')}</button>
    </form>}
    {step !== 'success' && <button type="button" className="outline" disabled={busy} onClick={close}>{t('cancel')}</button>}
  </section>
}
