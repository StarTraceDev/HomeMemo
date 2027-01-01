// 加密归档导出。Encrypted archive export.

import { Preflight, type PreflightAccess } from './Preflight'
import { useState, type FormEvent } from 'react'
import type { translate } from '../../shared/i18n'

type Reply = { code: string, backupFolder?: string, publicKey?: string }
type Key = Parameters<typeof translate>[1]

/** 原生对话框分别选择密钥和归档目录，界面只能拿到公钥。 */
export type BackupAccess = PreflightAccess & {
  CreateBackupKey(token: string, phrase: string, repeat: string): Promise<Reply>
  ExportBackup(token: string, key: string, confirmed: boolean): Promise<Reply>
}

type Props = {
  access: BackupAccess, token: string, t: (key: Key) => string,
  lock(): void, writing(busy: boolean): void
}

/** 仅在本页保存公钥。口令只在创建密钥时从表单读取。 */
export function Backup({ access, token, t, lock, writing }: Props) {
  const [checking, check] = useState(false)
  const [creating, create] = useState(false)
  const [recipient, setRecipient] = useState('')
  const [keyFolder, setKeyFolder] = useState('')
  const [folder, setFolder] = useState('')
  const [confirmed, confirm] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, fail] = useState<Key>()
  function change(value: string) {
    setRecipient(value)
    confirm(false)
    setFolder('')
    setKeyFolder('')
    fail(undefined)
  }
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (busy || (!creating && (!confirmed || !recipient.trim()))) return
    const form = e.currentTarget
    const data = new FormData(form)
    if (creating) form.reset()
    setBusy(true)
    writing(true)
    fail(undefined)
    setFolder('')
    confirm(false)
    try {
      const r = creating
        ? await access.CreateBackupKey(token, String(data.get('phrase')), String(data.get('repeat')))
        : await access.ExportBackup(token, recipient.trim(), confirmed)
      switch (r.code) {
        case 'locked': return lock()
        case 'noSpace': case 'cancelled': case 'readerDestination': case 'backupSeparate': case 'backupBusy':
        case 'backupKey': case 'backupPhraseError': case 'mismatch': return fail(r.code)
        case 'ok':
          if (r.backupFolder && !creating) return setFolder(r.backupFolder)
          if (r.backupFolder && r.publicKey) {
            change(r.publicKey)
            setKeyFolder(r.backupFolder)
            create(false)
            return
          }
      }
      fail('backupError')
    } catch {
      fail('backupError')
    } finally {
      setBusy(false)
      writing(false)
    }
  }
  if (checking) return <div className="backup"><Preflight access={access} token={token} t={t} lock={lock}
    close={() => { check(false); writing(false) }} /></div>
  return <form className="backup" onSubmit={submit} autoComplete="off">
    {!creating && <button type="button" disabled={busy} className="outline" onClick={() => {
      check(true); writing(true); confirm(false); fail(undefined)
    }}>{t('inspectBackup')}</button>}
    <p>{t('backupScope')}</p>
    <fieldset disabled={busy}>
      {creating ? <>
        <h2>{t('newKey')}</h2>
        <p>{t('keyGuide')}</p>
        <label>{t('phrase')}<input type="password" name="phrase" autoComplete="new-password" required /></label>
        <label>{t('phraseAgain')}<input type="password" name="repeat" autoComplete="new-password" required /></label>
        <div className="actions flex flex-wrap items-center justify-end gap-3">
          <button type="submit" className="primary">{t('saveKey')}</button>
          <button type="button" className="outline" onClick={() => { create(false); fail(undefined) }}>{t('cancel')}</button>
        </div>
      </> : <>
        {keyFolder && <p role="status">{t('keySaved')} <strong>{keyFolder}/key.age</strong></p>}
        <div className="profile-heading flex flex-wrap items-center justify-between gap-3">
          <label htmlFor="recipient">{t('recipient')}</label>
          <button type="button" className="outline" onClick={() => { change(''); create(true) }}>{t('newKey')}</button>
        </div>
        <textarea id="recipient" value={recipient} spellCheck={false} rows={4} maxLength={4096}
          onChange={e => change(e.target.value)} aria-describedby="key-help" />
        <small id="key-help">{t('recipientHelp')}</small>
        <label className="consent"><input type="checkbox" checked={confirmed} disabled={!recipient.trim()}
          onChange={e => confirm(e.target.checked)} />{t('confirmBackup')}</label>
        <button type="submit" className="primary" disabled={!confirmed}>{t('backupSubmit')}</button>
      </>}
    </fieldset>
    {busy && <p role="status">{t('working')}</p>}
    {error && <p role="alert">{t(error)}</p>}
    {folder && <p role="status">{t('backupDone')} <strong>{folder}/README.txt</strong></p>}
  </form>
}
