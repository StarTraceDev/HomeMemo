// 人物档案的查询和编辑。Person lookup and editing.

import { ArchiveDate } from '../../shared/ArchiveDate'
import { Settings } from '../settings/Settings'
import { Preferences } from '../settings/preferences'
import { HomeEditor, Homes, validHomes, type Home } from './Homes'
import { Portraits, validPortraits, type PortraitSet } from './Portraits'
import { Recovery, type RecoveryAccess } from '../access/Recovery'
import { Trash } from '../trash/Trash'
import { Sidebar, type View } from '../../app/Sidebar'
import { Family } from '../family/Family'
import { Favorites } from '../offline/Favorites'
import { hosted } from '../../shared/http'
import { Audience, type AudienceAccess } from '../access/Audience'
import { Backup, type BackupAccess } from '../backup/Backup'
import { useContext, useEffect, useState, type FormEvent, type ReactNode } from 'react'
import type { translate } from '../../shared/i18n'
import { Recordings, type RecordingAccess } from '../media/Recordings'
import { Videos, type VideoAccess } from '../media/Videos'
import { Stories, type StoryAccess } from '../stories/Stories'
import { TimelineView, type TimelineAccess } from '../timeline/Timeline'
import { Photos, type PhotoAccess } from '../media/Photos'
import { Relationships, type RelationshipAccess } from '../family/Relationships'

/** 已获准读取的人物档案。 */
export type Profile = {
  homes?: Home[]
  portraits?: PortraitSet
  id: string
  revision: number
  name: string
  aliases: string[]
  birth: string
  death: string
  birthPlace: string
  deathPlace: string
  bio: string
  notes: string
}

type Message = 'badName' | 'badFields' | 'badDate' | 'conflict' | 'saveError'
type Text = (key: Parameters<typeof translate>[1]) => string

/** 本机人物接口，每次操作都须传入当前窗口的会话。 */
export type ProfileAccess = RecoveryAccess & AudienceAccess & BackupAccess & StoryAccess & PhotoAccess & RecordingAccess & VideoAccess & RelationshipAccess & TimelineAccess & {
  Settings?(token: string, english: boolean): Promise<{ code: string }>
  People(token: string): Promise<{ code: string, people?: Profile[] }>
  SavePerson(token: string, profile: Profile): Promise<{ code: string, person?: Profile }>
}

type Props = {
  access: ProfileAccess
  token: string
  relocated(): void
  archive: string
  lock: () => void
  t: Text
}

const fields = ['name', 'birth', 'birthPlace', 'death', 'deathPlace', 'bio', 'notes'] as const

function valid(p: Profile | undefined): p is Profile {
  return !!p && typeof p.id === 'string' && /^[a-f0-9-]{36}$/.test(p.id)
    && Number.isSafeInteger(p.revision) && p.revision > 0
    && (p.homes === undefined || validHomes(p.homes))
    && (p.portraits === undefined || validPortraits(p.portraits))
    && fields.every(key => typeof p[key] === 'string')
    && Array.isArray(p.aliases) && p.aliases.every(name => typeof name === 'string')
}

function Editor({ current, t, cancel, submit, busy, error, access, token, lock }: {
  access: ProfileAccess, token: string, lock(): void,
  current?: Profile, t: Text, cancel: () => void, submit: (data: Profile) => void,
  busy: boolean, error?: Message,
}) {
  const [homes, setHomes] = useState<Home[]>(current?.homes ?? [])
  const [portraits, setPortraits] = useState<PortraitSet>(current?.portraits ?? {})
  function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return
    const data = new FormData(event.currentTarget)
    const value = (key: string) => String(data.get(key) ?? '')
    submit({
      homes, portraits, id: current?.id ?? '', revision: current?.revision ?? 0,
      name: value('name'), aliases: value('aliases').split(/\r?\n/).filter(s => s.trim()),
      birth: value('birth'), death: value('death'),
      birthPlace: value('birthPlace'), deathPlace: value('deathPlace'),
      bio: value('bio'), notes: value('notes'),
    })
  }

  return (
    <form className="profile-editor" spellCheck={false} onSubmit={save} autoComplete="off">
      <h2>{t(current ? 'editPerson' : 'addPerson')}</h2>
      <p id="date-format">{t('dateHelp')}</p>
      <fieldset disabled={busy}>
        <label>{t('name')}
          <input name="name" autoFocus required defaultValue={current?.name} />
        </label>
        <label>{t('aliases')}
          <textarea name="aliases" rows={2} defaultValue={current?.aliases.join('\n')} placeholder={t('aliasHint')} />
        </label>
        {(['birth', 'birthPlace', 'death', 'deathPlace'] as const).map(key => (
          key === 'birth' || key === 'death'
            ? <ArchiveDate key={key} label={t(key)} field={key} hint="date-format" initial={current?.[key] ?? ''} t={t} />
            : <label key={key}>{t(key)}<input name={key} defaultValue={current?.[key]} /></label>
        ))}
        {(['bio', 'notes'] as const).map(key => (
          <label key={key}>{t(key)}
            <textarea name={key} rows={3} defaultValue={current?.[key]} />
          </label>
        ))}
        <Portraits {...{ access, token, lock, t }} value={portraits} change={setPortraits} />
        <HomeEditor {...{ access, token, lock, t, homes }} change={setHomes} />
      </fieldset>
      {error && <p role="alert">{t(error)}</p>}
      <div className="actions flex flex-wrap items-center justify-end gap-3">
        <button type="button" disabled={busy} onClick={cancel}>{t('cancel')}</button>
        <button className="primary" disabled={busy}>{t(busy ? 'working' : 'savePerson')}</button>
      </div>
    </form>
  )
}

function Details({ profile, t, edit, children }: { profile: Profile, t: Text, edit: () => void, children: ReactNode }) {
  const details = ['birth', 'birthPlace', 'death', 'deathPlace', 'bio', 'notes'] as const
  return (
    <article className="profile-view">
      <div className="profile-heading flex flex-wrap items-center justify-between gap-3">
        <h2>{profile.name}</h2>
        <button className="outline" onClick={edit}>{t('editPerson')}</button>
      </div>
      <small>{t('personID')} <code>{profile.id}</code></small>
      {children}
      <dl>
        <div><dt>{t('aliases')}</dt><dd>{profile.aliases.join(' · ') || t('unknown')}</dd></div>
        {details.map(key => (
          <div key={key}><dt>{t(key)}</dt><dd>{profile[key] || t('unknown')}</dd></div>
        ))}
      </dl>
    </article>
  )
}

/** 解锁后的本机人物目录。锁定时整个目录和未保存的表单随会话一起卸载。 */
export function People({ access, token, archive, lock, t, relocated }: Props) {
  const prefs = useContext(Preferences)!
  const [settings, setSettings] = useState<'working' | 'occupied' | 'insideArchive' | 'storageError' | 'backupBusy' | 'importBusy'>()
  async function openSettings(english: boolean) {
    if (!access.Settings || settings === 'working') return
    setSettings('working')
    try {
      const { code } = await access.Settings(token, english)
      if (code === 'ok') return relocated()
      if (code === 'locked') return lock()
      if (code === 'cancelled') return setSettings(undefined)
      if (code === 'occupied' || code === 'insideArchive' || code === 'backupBusy' || code === 'importBusy') return setSettings(code)
    } catch { /* 原生窗口无法打开时保留当前页面。 */ }
    setSettings('storageError')
  }
  const [life, showLife] = useState(false)
  const [view, setView] = useState<View>('people')
  const [storyFocus, setStoryFocus] = useState('')
  const [owner, bind] = useState('')
  const [writing, setWriting] = useState(false)
  const [people, setPeople] = useState<Profile[]>()
  const [selected, setSelected] = useState('')
  const [editor, setEditor] = useState<'add' | 'edit'>()
  const [error, setError] = useState<Message>()
  const [busy, setBusy] = useState(false)
  const [failed, setFailed] = useState(false)
  const [saved, setSaved] = useState(false)
  const [attempt, setAttempt] = useState(0)
  const current = people?.find(p => p.id === selected)

  useEffect(() => {
    let stopped = false
    async function load() {
      try {
        const result = await access.People(token)
        if (stopped) return
        if (result.code === 'locked') return lock()
        if (result.code === 'ok' && Array.isArray(result.people) && result.people.every(valid)) {
          const list = result.people
          // 目录可以独立使用，权限预览暂不可用时不猜测本人身份。
          const d = list.length && access.Audiences ? await access.Audiences(token).catch(() => undefined) : undefined
          if (stopped) return
          if (d?.code === 'locked') return lock()
          const me = list.find(p => p.id === d?.directory?.owner)?.id ?? ''
          bind(me)
          setPeople(list)
          setSelected(me || list[0]?.id || '')
          if (me && !attempt) setView('family')
          return
        }
      } catch {
        if (stopped) return
      }
      setFailed(true)
    }
    void load()
    return () => { stopped = true }
  }, [access, token, attempt, lock])

  function reload() {
    setFailed(false)
    setPeople(undefined)
    setAttempt(a => a + 1)
  }

  function changeEditor(mode?: 'edit' | 'add') {
    if (!mode && error === 'conflict') reload()
    setSaved(false)
    setError(undefined)
    setEditor(mode)
  }

  async function save(input: Profile) {
    setBusy(true)
    setError(undefined)
    try {
      const result = await access.SavePerson(token, input)
      if (result.code === 'locked') return lock()
      const p = result.person
      if (result.code === 'ok' && valid(p) && (!input.id || input.id === p.id)) {
        setPeople(list => input.id ? list?.map(item => item.id === p.id ? p : item) : [p, ...(list ?? [])])
        setSelected(p.id)
        setEditor(undefined)
        setSaved(true)
        return
      }
      switch (result.code) {
        case 'badName':
        case 'badFields':
        case 'badDate':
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
    <div className="archive-shell">
      <Settings name={people?.find(p => p.id === owner)?.name}
        blocked={!people || !!editor || writing || busy} moving={settings === 'working'}
        storage={!hosted && access.Settings ? openSettings : undefined}
        edit={() => {
          showLife(false)
          if (!people?.length) { setView('people'); changeEditor('add'); return }
          if (!owner || !people.some(p => p.id === owner)) { setView('audience'); return }
          setSelected(owner)
          setView('people')
          changeEditor('edit')
        }} />
      <Sidebar settings={() => prefs.show(true)} view={view} navigate={next => { setSettings(undefined); showLife(false); setStoryFocus(''); setView(next) }} disabled={!!editor || writing || settings === 'working'}
        hasPeople={!!people?.length} hosted={hosted} t={t} />
      <section className="directory" inert={settings === 'working'}>
        {settings && settings !== 'working' && <p role="alert">{t(settings)}</p>}
        <div className="directory-top flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1>{t(view)}</h1>
            <small>{t('admin')} · {t('identifier')} <code>{archive.slice(0, 8)}</code></small>
          </div>
          <div className="directory-tools">
            {hosted && <Favorites t={t} token={token} lock={lock} />}
            <button className="outline" onClick={lock}>
              <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" aria-hidden="true">
                <rect x="5" y="10" width="14" height="11" rx="2" /><path d="M8 10V7a4 4 0 0 1 8 0v3M12 14v3" />
              </svg>
              {t('lock')}
            </button>
          </div>
        </div>
        {view === 'family' && people && current && <Family {...{ life, showLife, people, owner, access, token, lock, t }} initial={current.id}
          profile={id => { setSelected(id); setSaved(false); setView('people') }} />}
        {view === 'audience' && (people
          ? <Audience access={access} token={token} t={t} lock={lock} people={people} onOwner={bind} />
          : failed ? <button onClick={reload}>{t('retry')}</button> : <p>{t('working')}</p>)}
        {view === 'recovery' && <Recovery {...{ access, token, t }} done={lock} close={() => setView('people')} />}
        {view === 'trash' && <Trash {...{ access, token, lock, t, reload }} />}
        {view === 'backup' && <Backup access={access} token={token} t={t} lock={lock} writing={setWriting} />}
        {view === 'timeline' && <TimelineView access={access} token={token} t={t} lock={lock} people={people ?? []}
          openStory={id => { setStoryFocus(id); setView('stories') }}
          openPerson={id => { setSelected(id); setSaved(false); setView('people') }} />}
        {view === 'stories' && (people
          ? <Stories access={access} token={token} t={t} lock={lock} people={people} writing={setWriting} focus={storyFocus} />
          : failed ? <button onClick={reload}>{t('retry')}</button> : <p role="status">{t('working')}</p>)}
        {view === 'videos' && <Videos paused={settings === 'working'} access={access} token={token} t={t} lock={lock} />}
        {view === 'recordings' && <Recordings access={access} token={token} t={t} lock={lock} />}
        {view === 'photos' && <Photos access={access} token={token} t={t} lock={lock} />}
        <div hidden={view !== 'people'}>
        {failed ? (
          <div className="directory-empty"><p role="alert">{t('unavailable')}</p>
            <button className="primary" onClick={reload}>{t('retry')}</button>
          </div>
        ) : !people ? (
          <p role="status">{t('working')}</p>
        ) : editor ? (
          <Editor {...{ access, token, lock }} current={editor === 'edit' ? current : undefined} t={t} busy={busy}
            submit={save} cancel={() => changeEditor()} error={error} />
        ) : people.length === 0 ? (
          <div className="directory-empty">
            <h2>{t('emptyPeople')}</h2>
            <p>{t('peopleHint')}</p>
            <button className="primary" onClick={() => changeEditor('add')}>{t('addPerson')}</button>
          </div>
        ) : (
          <div className="profile-grid grid">
            <nav aria-label={t('people')}>
              <button className="primary" onClick={() => changeEditor('add')}>{t('addPerson')}</button>
              <div className="profile-list">
                {people.map(p => (
                  <button key={p.id} aria-pressed={selected === p.id} onClick={() => { setSaved(false); setSelected(p.id) }}>
                    <strong>{p.name}</strong>
                    <small>{p.aliases[0] || p.birth || t('unknown')} · <code>{p.id.slice(0, 8)}</code></small>
                  </button>
                ))}
              </div>
            </nav>
            <div>
              {saved && <p role="status">{t('saved')}</p>}
              {current && (
                <Details profile={current} t={t} edit={() => changeEditor('edit')}>
                  <Portraits key={`portraits-${current.id}`} {...{ access, token, lock, t }} value={current.portraits} />
                  <Homes key={`homes-${current.id}`} {...{ access, token, lock, t }} homes={current.homes} />
                  <Relationships key={current.id} focus={current.id} people={people}
                    access={access} token={token} lock={lock} t={t} />
                </Details>
              )}
            </div>
          </div>
        )}
        </div>
      </section>
    </div>
  )
}
