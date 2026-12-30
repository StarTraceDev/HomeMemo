import { useEffect, useState, type FormEvent, type ReactNode } from 'react'
import type { translate } from './i18n'
import './people.css'
import { Recordings, type RecordingAccess } from './Recordings'
import { Photos, type PhotoAccess } from './Photos'
import { Relationships, type RelationshipAccess } from './Relationships'

type Profile = {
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
export type ProfileAccess = PhotoAccess & RecordingAccess & RelationshipAccess & {
  People(token: string): Promise<{ code: string, people?: Profile[] }>
  SavePerson(token: string, profile: Profile): Promise<{ code: string, person?: Profile }>
}

type Props = {
  access: ProfileAccess
  token: string
  archive: string
  lock: () => void
  t: Text
}

const fields = ['name', 'birth', 'birthPlace', 'death', 'deathPlace', 'bio', 'notes'] as const

function valid(p: Profile | undefined): p is Profile {
  return !!p && typeof p.id === 'string' && /^[a-f0-9-]{36}$/.test(p.id)
    && Number.isSafeInteger(p.revision) && p.revision > 0
    && fields.every(key => typeof p[key] === 'string')
    && Array.isArray(p.aliases) && p.aliases.every(name => typeof name === 'string')
}

function Editor({ current, t, cancel, submit, busy, error }: {
  current?: Profile, t: Text, cancel: () => void, submit: (data: Profile) => void,
  busy: boolean, error?: Message,
}) {
  function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return
    const data = new FormData(event.currentTarget)
    const value = (key: string) => String(data.get(key) ?? '')
    submit({
      id: current?.id ?? '', revision: current?.revision ?? 0,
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
          <label key={key}>{t(key)}
            <input name={key} defaultValue={current?.[key]}
              aria-describedby={key === 'birth' || key === 'death' ? 'date-format' : undefined} />
          </label>
        ))}
        {(['bio', 'notes'] as const).map(key => (
          <label key={key}>{t(key)}
            <textarea name={key} rows={3} defaultValue={current?.[key]} />
          </label>
        ))}
      </fieldset>
      {error && <p role="alert">{t(error)}</p>}
      <div className="actions">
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
      <div className="profile-heading">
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
export function People({ access, token, archive, lock, t }: Props) {
  const [view, setView] = useState<'photos' | 'recordings' | 'people'>('people')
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
          setPeople(result.people)
          setSelected(result.people[0]?.id ?? '')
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
    <section className="directory">
      <div className="directory-top">
        <div>
          <h1>{t(view)}</h1>
          <small>{t('admin')} · {t('identifier')} <code>{archive.slice(0, 8)}</code></small>
        </div>
        <div className="directory-tools">
          {!editor && (['people', 'photos', 'recordings'] as const).map(tab => tab !== view && (
            <button key={tab} className="outline" onClick={() => setView(tab)}>{t(tab)}</button>
          ))}
          <button className="outline" onClick={lock}>
            <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" aria-hidden="true">
              <rect x="5" y="10" width="14" height="11" rx="2" /><path d="M8 10V7a4 4 0 0 1 8 0v3M12 14v3" />
            </svg>
            {t('lock')}
          </button>
        </div>
      </div>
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
        <Editor current={editor === 'edit' ? current : undefined} t={t} busy={busy}
          submit={save} cancel={() => changeEditor()} error={error} />
      ) : people.length === 0 ? (
        <div className="directory-empty">
          <h2>{t('emptyPeople')}</h2>
          <p>{t('peopleHint')}</p>
          <button className="primary" onClick={() => changeEditor('add')}>{t('addPerson')}</button>
        </div>
      ) : (
        <div className="profile-grid">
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
                <Relationships key={current.id} focus={current.id} people={people}
                  access={access} token={token} lock={lock} t={t} />
              </Details>
            )}
          </div>
        </div>
      )}
      </div>
    </section>
  )
}
