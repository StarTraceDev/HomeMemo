// 亲属关系与生效日期。Family links and effective dates.

import { ArchiveDate } from '../../shared/ArchiveDate'
import { useEffect, useState, type FormEvent } from 'react'
import type { translate } from '../../shared/i18n'

import { roles, type Kind } from './kinship'

type Link = {
  id: string
  revision: number
  fromId: string
  toId: string
  kind: Kind
  status: 'confirmed' | 'uncertain'
  start: string
  end: string
}
type Person = { id: string, name: string, aliases: string[] }
type Text = (key: Parameters<typeof translate>[1]) => string
type Issue = 'missingPerson' | 'badRelationship' | 'badPeriod' | 'selfLink' | 'ancestorCycle'
  | 'duplicateLink' | 'conflict' | 'saveError'

type Loss = { person: string, kind: 'story' | 'asset' | 'branch' | 'home' | 'address', id: string }
type Result = { code: string, relationship?: Link, losses?: Loss[] }

/** 桌面关系接口，查询和写入均需当前会话。 */
export type RelationshipAccess = {
  Relationships(token: string, focus: string): Promise<{ code: string, relationships?: Link[] }>
  SaveRelationship(token: string, input: Link): Promise<Result>
  ConfirmRelationship(token: string, input: Link, losses: Loss[]): Promise<Result>
}
type Props = {
  access: RelationshipAccess
  focus: string
  people: Person[]
  token: string
  lock: () => void
  t: Text
}

function isKind(value: string): value is Kind {
  return Object.hasOwn(roles, value)
}

function otherID(r: Link, focus: string) {
  return r.fromId === focus ? r.toId : r.fromId
}

function valid(r: Link | undefined, focus: string, people: Person[]): r is Link {
  return !!r && typeof r.id === 'string' && !!r.id && Number.isSafeInteger(r.revision) && r.revision > 0
    && (r.fromId === focus || r.toId === focus) && r.fromId !== r.toId
    && people.some(p => p.id === otherID(r, focus)) && isKind(r.kind)
    && (r.status === 'confirmed' || r.status === 'uncertain')
    && typeof r.start === 'string' && typeof r.end === 'string'
}

function identify(p: Person) {
  return [p.name, p.aliases[0], p.id.slice(0, 8)].filter(Boolean).join(' · ')
}

function LinkEditor({ focus, people, t, initial, busy, error, save, cancel, losses, clear }: {
  focus: string, people: Person[], t: Text, initial?: Link, busy: boolean,
  losses?: Loss[], clear: () => void, error?: Issue, save: (link: Link) => void, cancel: () => void,
}) {
  const [kind, setKind] = useState<Kind>(initial?.kind ?? 'parent')
  const directed = roles[kind].length === 2

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return
    const form = new FormData(event.currentTarget)
    const other = String(form.get('relative') ?? '')
    const reverse = directed && form.get('direction') === 'parent'
    save({
      id: initial?.id ?? '', revision: initial?.revision ?? 0, kind,
      fromId: reverse ? other : focus, toId: reverse ? focus : other,
      status: form.get('status') === 'confirmed' ? 'confirmed' : 'uncertain',
      start: String(form.get('start') ?? ''), end: String(form.get('end') ?? ''),
    })
  }

  return (
    <form className="link-editor" onChange={clear} onSubmit={submit} autoComplete="off">
      <fieldset disabled={busy}>
        <label>{t('relative')}
          <select name="relative" defaultValue={initial ? otherID(initial, focus) : ''} required autoFocus>
            <option value="" disabled>{t('chooseRelative')}</option>
            {people.filter(p => p.id !== focus).map(p => <option key={p.id} value={p.id}>{identify(p)}</option>)}
          </select>
        </label>
        <label>{t('linkStatus')}
          <select name="status" defaultValue={initial?.status ?? 'uncertain'}>
            <option value="uncertain">{t('uncertain')}</option>
            <option value="confirmed">{t('confirmed')}</option>
          </select>
        </label>
        <label className={directed ? undefined : 'full'}>{t('linkType')}
          <select name="kind" value={kind} onChange={e => {
            if (isKind(e.target.value)) setKind(e.target.value)
          }}>
            {Object.keys(roles).filter(isKind).map(k => (
              <option key={k} value={k}>{t(k === 'unknown' ? 'unknownLink' : k)}</option>
            ))}
          </select>
        </label>
        {directed && (
          <label>{t('direction')}
            <select name="direction" defaultValue={initial?.fromId === focus ? 'child' : 'parent'}>
              <option value="parent">{t('otherParent')}</option>
              <option value="child">{t('otherChild')}</option>
            </select>
          </label>
        )}
        <ArchiveDate t={t} field="start" label={t('startDate')} initial={initial?.start} hint="period-help" />
        <ArchiveDate t={t} field="end" label={t('endDate')} initial={initial?.end} hint="period-help" />
      </fieldset>
      <p id="period-help">{t('periodHelp')}</p>
      <p>{t('noGrant')}</p>
      {losses && <div role="alert">
        <strong>{t('reviewLoss')}</strong>
        <ul>{losses.map(l => {
          const p = people.find(person => person.id === l.person)
          return <li key={l.person + l.kind + l.id}>{p ? identify(p) : l.person.slice(0, 8)} · {t(l.kind === 'home' ? 'homes' : l.kind === 'address' ? 'exactAddress' : l.kind === 'branch' ? 'manageBranch' : l.kind === 'story' ? 'stories' : 'lostMedia')} · {l.id.slice(0, 8)}</li>
        })}</ul>
      </div>}
      {error && <p role="alert">{t(error)}</p>}
      <div className="actions flex flex-wrap items-center justify-end gap-3">
        <button type="button" disabled={busy} onClick={cancel}>{t('cancel')}</button>
        <button className="primary" disabled={busy}>{t(busy ? 'working' : losses ? 'confirmLoss' : 'saveLink')}</button>
      </div>
    </form>
  )
}

/** 展示选中人物的直接亲属。切换人物时按人物 ID 重建，避免旧请求更新另一份档案。 */
export function Relationships({ access, focus, people, token, lock, t }: Props) {
  const [losses, review] = useState<Loss[]>()
  const [links, setLinks] = useState<Link[]>()
  const [attempt, setAttempt] = useState(0)
  const [failed, setFailed] = useState(false)
  const [editor, setEditor] = useState<Link | 'new'>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<Issue>()
  const [saved, setSaved] = useState(false)

  useEffect(() => {
    let stopped = false
    async function load() {
      try {
        const result = await access.Relationships(token, focus)
        if (stopped) return
        if (result.code === 'locked') return lock()
        if (result.code === 'ok' && Array.isArray(result.relationships)
          && result.relationships.every(r => valid(r, focus, people))) {
          setLinks(result.relationships)
          return
        }
      } catch {
        if (stopped) return
      }
      setFailed(true)
    }
    void load()
    return () => { stopped = true }
  }, [access, focus, people, token, lock, attempt])

  function reload() {
    setLinks(undefined)
    setFailed(false)
    setAttempt(n => n + 1)
  }

  function edit(link?: Link | 'new') {
    if (!link && error === 'conflict') reload()
    setSaved(false)
    setError(undefined)
    review(undefined)
    setEditor(link)
  }

  async function save(input: Link) {
    setBusy(true)
    setError(undefined)
    try {
      const result = losses ? await access.ConfirmRelationship(token, input, losses) : await access.SaveRelationship(token, input)
      if (result.code === 'reviewLoss' && Array.isArray(result.losses) && result.losses.length) {
        review(result.losses)
        return
      }
      review(undefined)
      if (result.code === 'locked') return lock()
      const r = result.relationship
      if (result.code === 'ok' && valid(r, focus, people) && (!input.id || input.id === r.id)) {
        setLinks(list => input.id ? list?.map(item => item.id === r.id ? r : item) : [r, ...(list ?? [])])
        setEditor(undefined)
        setSaved(true)
        return
      }
      switch (result.code) {
        case 'badPeriod':
        case 'ancestorCycle':
        case 'duplicateLink':
        case 'missingPerson':
        case 'selfLink':
        case 'badRelationship':
        case 'conflict':
          setError(result.code)
          return
      }
      setError('saveError')
    } catch {
      setError('saveError')
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className="relationships" aria-label={t('relationships')}>
      <div className="profile-heading flex flex-wrap items-center justify-between gap-3">
        <h3>{t(editor ? editor === 'new' ? 'addLink' : 'editLink' : 'relationships')}</h3>
        {!editor && links && people.length > 1 && (
          <button className="outline" onClick={() => edit('new')}>{t('addLink')}</button>
        )}
      </div>
      {failed ? (
        <div><p role="alert">{t('linkFailure')}</p><button onClick={reload}>{t('retry')}</button></div>
      ) : !links ? (
        <p role="status">{t('working')}</p>
      ) : editor ? (
        <LinkEditor initial={editor === 'new' ? undefined : editor} {...{ focus, people, t, busy, error, save, losses }} clear={() => review(undefined)}
          cancel={() => edit()} />
      ) : (
        <>
          {saved && <p role="status">{t('saved')}</p>}
          {!links.length && <p>{t(people.length > 1 ? 'noLinks' : 'needTwo')}</p>}
          {links.map(r => {
            const other = people.find(p => p.id === otherID(r, focus))
            if (!other) return null
            const [parent, child] = roles[r.kind]
            const role = r.fromId === focus && child ? child : parent
            return (
              <div key={r.id} className="relative-row">
                <div>
                  <strong>{t(role)}</strong>
                  <span className={r.status}>{t(r.status)}</span>
                  <div>{identify(other)}</div>
                  {r.start && <small>{t('startDate')} · {r.start}</small>}
                  {r.end && <small>{t('endDate')} · {r.end}</small>}
                </div>
                <button onClick={() => edit(r)}>{t('editLink')}</button>
              </div>
            )
          })}
        </>
      )}
    </section>
  )
}
