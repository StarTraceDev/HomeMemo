// 资料受众与授权名单。Access lists and sharing rules.

import { Offers, type OfferAccess } from './Offers'
import { ArchiveDate } from '../../shared/ArchiveDate'
import type { Home } from '../people/Homes'
import { useEffect, useState, type FormEvent } from 'react'
import type { translate } from '../../shared/i18n'
import type { Library, StoryAccess } from '../stories/Stories'

type Key = Parameters<typeof translate>[1]
type Rule = { mode: string, root: string, add: string[], deny: string[] }
type Selection = { profileRevision?: number, homeRevision?: number, kind: string, id: string, rule: Rule, revision: number, approved: string[] }
type Member = { login: string, person: string, active: boolean }
type BranchLink = { root: string, id: string, revision: number, parent: string, child: string, start: string, end: string }
type Event = { position: number, actor: string, action: 'assign' | 'revoke' | 'dates', root: string, target: string, created: string }
type Directory = { managers: {root: string, manager: string}[], events: Event[], owner: string, members: Member[], rules: Selection[] }
type Result = { code: string, selection?: Selection }

/** 成员身份和受众只由业务层校验。预览结果带有策略版本。 */
export type AudienceAccess = OfferAccess & {
  AssignBranch(token: string, root: string, old: string, next: string, confirmed: boolean): Promise<Result>
  BranchLinks(token: string): Promise<Result & { branch?: BranchLink[] }>
  BranchDates(token: string, root: string, id: string, revision: number, start: string, end: string): Promise<Result>
  Audiences(token: string): Promise<Result & { directory?: Directory }>
  BindOwner(token: string, id: string, confirmed: boolean): Promise<Result>
  VerifyMember(token: string, id: string, login: string, password: string, repeat: string, confirmed: boolean): Promise<Result>
  PreviewAudience(token: string, item: Selection): Promise<Result>
  SaveAudience(token: string, item: Selection, confirmed: boolean): Promise<Result>
  UnlockMember(login: string, password: string): Promise<Result & { token?: string }>
  Shared(token: string): Promise<Result & { library?: Library }>
}

type Props = {
  access: AudienceAccess & StoryAccess, t: (key: Key) => string, people: { id: string, name: string, homes?: Home[] }[],
  token: string, lock(): void, onOwner(id: string): void
}
const empty = (): Rule => ({ mode: 'private', root: '', add: [], deny: [] })
const scopes = ['private', 'people', 'close', 'descendants', 'branch'] as const

/** 绑定主人、核验成员及逐项预览。每次调整范围都必须重新确认名单。 */
export function Audience({ access, t, token, people, lock, onOwner }: Props) {
  const [root, setRoot] = useState('')
  const [data, setData] = useState<{ directory: Directory, library: Library }>()
  const [attempt, reload] = useState(0)
  const [busy, working] = useState(false)
  const [error, fail] = useState<Key>()
  const [saved, success] = useState(false)
  const [item, choose] = useState('')
  const [rule, setRule] = useState<Rule>(empty)
  const [preview, show] = useState<Selection>()
  useEffect(() => {
    let closed = false
    async function load() {
      try {
        const [a, b] = await Promise.all([access.Audiences(token), access.Stories(token)])
        if (closed) return
        if (a.code === 'locked' || b.code === 'locked') return lock()
        if (a.code === 'ok' && b.code === 'ok' && a.directory && b.library
          && Array.isArray(a.directory.managers) && Array.isArray(a.directory.events)
          && Array.isArray(a.directory.members) && Array.isArray(a.directory.rules)
          && Array.isArray(b.library.stories) && Array.isArray(b.library.media)) {
          onOwner(a.directory.owner)
          setData({ directory: a.directory, library: b.library })
          return
        }
      } catch {
        if (closed) return
      }
      fail('unavailable')
    }
    void load()
    return () => { closed = true }
  }, [access, token, lock, attempt, onOwner])
  function change(next: Rule) {
    setRule(next)
    show(undefined)
    success(false)
    fail(undefined)
  }
  async function run(action: () => Promise<Result>, reviewing = false) {
    if (busy) return
    working(true)
    success(false)
    fail(undefined)
    show(undefined)
    try {
      const r = await action()
      if (r.code === 'locked') return lock()
      if (r.code === 'invalid' || r.code === 'mismatch' || r.code === 'audienceInvalid') return fail(r.code)
      if (r.code === 'ok') {
        if (reviewing) {
          if (r.selection && Array.isArray(r.selection.approved)) return show(r.selection)
          return fail('unavailable')
        }
        success(true)
        setData(undefined)
        choose('')
        reload(n => n + 1)
        return
      }
      fail('unavailable')
    } catch {
      fail('unavailable')
    } finally {
      working(false)
    }
  }
  if (!data) return error ? <button onClick={() => { fail(undefined); reload(n => n + 1) }}>{t('retry')}</button> : <p>{t('working')}</p>
  const { directory: d, library } = data
  const name = (id: string) => (people.find(p => p.id === id)?.name ?? t('unknown')) + ' · ' + id.slice(0, 8)
  const manager = d.managers.find(m => m.root === root)?.manager ?? ''
  const active = d.members.filter(m => m.active)
  const candidates = people.filter(p => p.id !== d.owner && !active.some(m => m.person === p.id))
  const current = d.rules.find(r => r.kind + '/' + r.id === item)
  const [kind = '', id = ''] = item.split('/')
  function enroll(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const fields = new FormData(e.currentTarget)
    const person = String(fields.get('person'))
    if (!person || !fields.has('verified')) return
    e.currentTarget.reset()
    void run(() => d.owner ? access.VerifyMember(token, person, String(fields.get('login')),
      String(fields.get('password')), String(fields.get('repeat')), true) : access.BindOwner(token, person, true))
  }
  return <section className="audience">
    <p>{t('scopeHelp')}</p>
    {d.owner && <p>{t('ownerLabel')} · <strong>{name(d.owner)}</strong></p>}
    {saved && <p role="status">{t('saved')}</p>}
    {error && <p role="alert">{t(error)}</p>}
    <fieldset disabled={busy}>
      <details open={!d.owner || !active.length}>
        <summary>{t(d.owner ? 'verifyMember' : 'bindOwner')}</summary>
        {d.members.map(m => <p key={m.person}>{name(m.person)} · {m.login} · {t(m.active ? 'readOnly' : 'reverify')}</p>)}
        {!candidates.length ? <p>{t('addProfiles')}</p> : <form onSubmit={enroll} autoComplete="off">
          <label>{t('confirmPerson')}<select required name="person" defaultValue="">
            <option disabled value="">{t('confirmPerson')}</option>
            {candidates.map(p => <option key={p.id} value={p.id}>{name(p.id)}</option>)}
          </select></label>
          {d.owner && <>
            <label>{t('memberLogin')}<input required name="login" pattern="[A-Za-z0-9._\-]{3,48}" /></label>
            <small>{t('loginGuide')}</small>
            <label>{t('memberPassword')}<input name="password" type="password" required autoComplete="new-password" /></label>
            <label>{t('confirmation')}<input name="repeat" type="password" required autoComplete="new-password" /></label>
          </>}
          <label><input name="verified" type="checkbox" required />{t(d.owner ? 'verifiedMember' : 'verifiedOwner')}</label>
          <button className="primary">{t(d.owner ? 'verifyMember' : 'bindOwner')}</button>
        </form>}
      </details>
      {d.owner && <>
        <details>
          <summary>{t('manageBranch')}</summary>
          <p>{t('branchGuide')}</p>
          <Offers {...{ access, token, t, lock, name }} />
          {d.managers.map(m => <p key={m.root}>{name(m.root)} · {t('currentManager')} · {name(m.manager)}</p>)}
          <label>{t('manageRoot')}<select value={root} onChange={e => setRoot(e.target.value)}>
            <option value="">—</option>
            {people.filter(p => p.id !== d.owner).map(p => <option key={p.id} value={p.id}>{name(p.id)}</option>)}
          </select></label>
          {root && <form key={root} onSubmit={e => {
            e.preventDefault()
            const fields = new FormData(e.currentTarget)
            void run(() => access.AssignBranch(token, root, manager, String(fields.get('next')), fields.has('approved')))
          }}>
            <label>{t('newManager')}<select name="next" required={!manager} defaultValue="">
              <option value="">{manager ? t('revokeRole') : '—'}</option>
              {active.filter(m => m.person !== manager).map(m => <option key={m.person} value={m.person}>{name(m.person)}</option>)}
            </select></label>
            <label><input type="checkbox" required name="approved" />{t('roleConfirm')}</label>
            <button className="primary">{t('saveRole')}</button>
          </form>}
          <h3>{t('branchHistory')}</h3>
          {d.events.slice().reverse().map(e => <p key={e.position}>
            {new Date(e.created).toLocaleString()} · {name(e.actor)} · {t(e.action)} · {name(e.root)} · {e.action === 'dates' ? e.target.slice(0, 8) : name(e.target)}
          </p>)}
        </details>
        <label>{t('scopeItem')}<select value={item} onChange={e => {
          const next = e.target.value
          choose(next)
          const existing = d.rules.find(r => r.kind + '/' + r.id === next)
          change(existing?.rule ?? empty())
        }}>
          <option value="">{t('scopePlaceholder')}</option>
          {library.stories.map(s => <option key={s.id} value={'story/' + s.id}>{s.title} · {s.id.slice(0, 8)}</option>)}
          {library.media.map(m => <option key={m.id} value={'asset/' + m.id}>{m.name} · {m.id.slice(0, 8)}</option>)}
          {people.flatMap(p => (p.homes ?? []).map(h => <optgroup key={h.id} label={p.name + ' · ' + p.id.slice(0, 8)}>
            <option value={'home/' + h.id}>{t('homes')} · {h.name} · {h.period} · {h.id.slice(0, 8)}</option>
            {h.address && <option value={'address/' + h.id}>{t('exactAddress')} · {h.name} · {h.id.slice(0, 8)}</option>}
          </optgroup>))}
        </select></label>
        {(kind === 'home' || kind === 'address') && <p>{t('homeScope')}</p>}
        {item && <>
          <p>{t('approvedNames')} · {current?.approved.map(name).join(' / ') || t('scope_private')}</p>
          <label>{t('scopeMode')}<select value={rule.mode} onChange={e => change({ ...empty(), mode: e.target.value })}>
            {scopes.map(s => <option key={s} value={s}>{t(`scope_${s}`)}</option>)}
          </select></label>
          {rule.mode === 'branch' && <label>{t('branchRoot')}<select value={rule.root} onChange={e => change({ ...rule, root: e.target.value })}>
            <option value="">{t('confirmPerson')}</option>
            {[d.owner, ...active.map(m => m.person)].map(pid => <option value={pid} key={pid}>{name(pid)}</option>)}
          </select></label>}
          {rule.mode !== 'private' && <>
            <p>{t('kinGuide')}</p>
            {active.map(m => <label key={m.person}>{name(m.person)} · {m.login}
              <select value={rule.deny?.includes(m.person) ? 'deny' : rule.add?.includes(m.person) ? 'add' : ''}
                onChange={e => {
                  const add = (rule.add ?? []).filter(p => p !== m.person)
                  const deny = (rule.deny ?? []).filter(p => p !== m.person)
                  if (e.target.value === 'add') add.push(m.person)
                  if (e.target.value === 'deny') deny.push(m.person)
                  change({ ...rule, add, deny })
                }}>
                <option value="">{t('byRule')}</option>
                <option value="add">{t('includeMember')}</option>
                <option value="deny">{t('excludeMember')}</option>
              </select>
            </label>)}
          </>}
          <button className="outline" onClick={() => run(() => access.PreviewAudience(token, {
            kind, id, revision: current?.revision ?? 0, rule, approved: [],
          }), true)}>{t('previewScope')}</button>
          {preview && <div className="audience-preview">
            <p>{t('actualNames')} · {preview.approved.map(name).join(' / ') || t('scope_private')}</p>
            <button className="primary" onClick={() => run(() => access.SaveAudience(token, preview, true))}>{t('saveScope')}</button>
          </div>}
        </>}
      </>}
      {busy && <p role="status">{t('working')}</p>}
    </fieldset>
  </section>
}

/** 成员只接收可维护的关系摘要，提交时重新校验权限和版本。 */
export function BranchEditor({ access, t, token, lock }: Pick<Props, 'token' | 'lock' | 't'> & { access: AudienceAccess }) {
  const [links, setLinks] = useState<BranchLink[]>([])
  const [attempt, refresh] = useState(0)
  const [status, update] = useState<Key>()
  useEffect(() => {
    let closed = false
    void access.BranchLinks(token).then(r => {
      if (closed) return
      if (r.code === 'locked') return lock()
      if (r.code === 'ok' && Array.isArray(r.branch)) setLinks(r.branch)
      else update('unavailable')
    }).catch(() => { if (!closed) update('unavailable') })
    return () => { closed = true }
  }, [token, access, lock, attempt])
  async function save(e: FormEvent<HTMLFormElement>, l: BranchLink) {
    e.preventDefault()
    const fields = new FormData(e.currentTarget)
    update('working')
    try {
      const r = await access.BranchDates(token, l.root, l.id, l.revision, String(fields.get('start')), String(fields.get('end')))
      if (r.code === 'locked') return lock()
      if (r.code !== 'ok') return update('dateFailure')
      update('saved')
      refresh(n => n + 1)
    } catch {
      update('unavailable')
    }
  }
  const offers = <Offers {...{ access, token, t, lock }} accepted={() => refresh(n => n + 1)} />
  if (!links.length && !status) return offers
  return <section className="audience">
    <h2>{t('manageBranch')}</h2>
    {offers}
    {status && <p role="status">{t(status)}</p>}
    {links.map(l => <form key={l.id + '/' + l.revision} onSubmit={e => void save(e, l)}>
      <strong>{l.parent} → {l.child} · {l.id.slice(0, 8)}</strong>
      <ArchiveDate t={t} field="start" label={t('startDate')} initial={l.start} />
      <ArchiveDate t={t} field="end" label={t('endDate')} initial={l.end} />
      <button disabled={status === 'working'} className="primary">{t('saveDates')}</button>
    </form>)}
  </section>
}
