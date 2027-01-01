// 备份检查与恢复前验证。Backup inspection and restore validation.

import { useState, type FormEvent } from 'react'
import type { translate } from '../../shared/i18n'

type Key = Parameters<typeof translate>[1]
type Inspection = { archive: string, hash: string, counts: { person: number, story: number, asset: number } }

/** 目录和密钥由桌面选择器提供。空会话只允许尚未创建管理员的实例使用。 */
export type PreflightAccess = {
  RestoreBackup(hash: string, phrase: string, password: string, repeat: string): Promise<{ code: string }>
  CheckBackup(token: string, phrase: string): Promise<{ code: string, inspection?: Inspection }>
}

type Props = {
  access: PreflightAccess, t: (key: Key) => string, token: string, close(): void, lock(): void, restored?(): void
}

/** 在新档案和已解锁的备份页共用同一套检查与错误提示。 */
export function Preflight({ access, t, token, close, lock, restored }: Props) {
  const [installing, install] = useState(false)
  const [busy, working] = useState(false)
  const [report, show] = useState<Inspection>()
  const [error, fail] = useState<Key>()
  async function check(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (busy) return
    const phrase = new FormData(e.currentTarget).get('phrase')
    e.currentTarget.reset()
    if (typeof phrase !== 'string' || !phrase) return
    working(true)
    show(undefined)
    fail(undefined)
    try {
      const { code, inspection } = await access.CheckBackup(token, phrase)
      switch (code) {
        case 'locked': return lock()
        case 'restoreKey': case 'restoreInvalid': case 'restoreRecords': case 'restoreNewer':
        case 'noSpace': case 'cancelled': case 'backupBusy': return fail(code)
        case 'ok':
          if (inspection && /^[a-f0-9]{32}$/.test(inspection.archive) && /^[a-f0-9]{64}$/.test(inspection.hash)
            && [inspection.counts.person, inspection.counts.story, inspection.counts.asset].every(n => Number.isSafeInteger(n) && n >= 0)) {
            return show(inspection)
          }
      }
      fail('unavailable')
    } catch {
      fail('unavailable')
    } finally {
      working(false)
    }
  }
  async function restore(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (!report || busy || !restored || token) return
    const data = new FormData(e.currentTarget)
    e.currentTarget.reset()
    working(true)
    fail(undefined)
    try {
      const { code } = await access.RestoreBackup(report.hash, String(data.get('phrase')),
        String(data.get('password')), String(data.get('repeat')))
      switch (code) {
        case 'ok': return restored()
        case 'locked': return lock()
        case 'restoreChanged': case 'restoreOccupied': case 'restoreInvalid': case 'restoreNewer': case 'restoreRecords':
          install(false)
          show(undefined)
          return fail(code)
        case 'invalid': case 'mismatch': case 'restoreKey': case 'noSpace': case 'backupBusy': return fail(code)
      }
      fail('unavailable')
    } catch {
      fail('unavailable')
    } finally {
      working(false)
    }
  }
  return <section className="preflight">
    <h2>{t('inspectBackup')}</h2>
    <p>{t('inspectHelp')}</p>
    {installing ? <form onSubmit={restore} key="restore">
      <p>{t('restoreGuide')}</p>
      <label htmlFor="key-phrase">{t('phrase')}</label>
      <input id="key-phrase" name="phrase" type="password" autoComplete="off" required disabled={busy} />
      <label htmlFor="new-password">{t('newAdmin')}</label>
      <input id="new-password" name="password" type="password" autoComplete="new-password" required disabled={busy} />
      <label htmlFor="new-confirmation">{t('newAdminRepeat')}</label>
      <input id="new-confirmation" name="repeat" type="password" autoComplete="new-password" required disabled={busy} />
      <button className="primary" disabled={busy}>{t(busy ? 'working' : 'restoreSubmit')}</button>
    </form> : <form onSubmit={check} key="inspect">
      <label htmlFor="key-phrase">{t('phrase')}</label>
      <input id="key-phrase" name="phrase" type="password" autoComplete="off" required disabled={busy} />
      <button className="primary" disabled={busy}>{t(busy ? 'working' : 'inspectChoose')}</button>
    </form>}
    {error && <p role="alert">{t(error)}</p>}
    {report && <p role="status">{t('inspectDone')} · {report.archive.slice(0, 8)}<br />
      {t('people')} {report.counts.person} · {t('stories')} {report.counts.story} · {t('mediaCount')} {report.counts.asset}</p>}
    {report && !installing && restored && !token && <button className="primary" disabled={busy}
      onClick={() => install(true)}>{t('restoreStart')}</button>}
    <button className="outline" disabled={busy} onClick={close}>{t('inspectBack')}</button>
  </section>
}
