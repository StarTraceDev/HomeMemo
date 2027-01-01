// 五代家谱与亲属导航。Family tree and relative navigation.

import { Homes } from '../people/Homes'
import { Portraits } from '../people/Portraits'
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { PersonStories } from '../stories/Stories'
import type { Profile, ProfileAccess } from '../people/People'
import type { translate } from '../../shared/i18n'
import { layout, relatives } from './kinship'

type Props = {
  life: boolean, showLife(value: boolean): void,
  people: Profile[], initial: string, owner: string, token: string, access: ProfileAccess,
  t: (key: Parameters<typeof translate>[1]) => string, lock(): void, profile(id: string): void
}
type Kin = ReturnType<typeof relatives>
const column = 204, row = 124

/** 家谱只存在于当前解锁会话。浏览中心、选择和登录身份相互独立。 */
export function Family({ life, showLife, people, initial, owner, token, access, lock, profile, t }: Props) {
  const [root, setRoot] = useState(initial)
  const [selected, select] = useState(initial)
  const [autoFit, auto] = useState(true)
  const [near, setNear] = useState(false)
  const [query, search] = useState('')
  const [zoom, scale] = useState(1)
  const [expanded, expand] = useState(new Set([initial]))
  const [graph, load] = useState(new Map<string, Kin>())
  const [failed, fail] = useState(false)
  const [locate, center] = useState(0)
  const viewport = useRef<HTMLDivElement>(null)
  const drag = useRef<{ x: number, y: number } | null>(null)
  const byID = useMemo(() => new Map(people.map(p => [p.id, p])), [people])
  const visible = useMemo(() => new Set(byID.keys()), [byID])
  const tree = useMemo(() => layout(root, graph, expanded), [root, graph, expanded])
  const current = byID.get(selected)!
  const kin = graph.get(selected)
  const related = kin ? [...kin.parents, ...kin.peers, ...kin.children] : []
  const me = graph.get(owner)
  const direct = me && [...me.parents, ...me.peers, ...me.children].find(r => r.id === selected)
  const width = tree.columns * column, height = (tree.depth + 1) * row
  const selection = tree.nodes.find(n => n.id === selected)
  // 代距只在可见路径确实始于本人时才用于描述与本人的关系。
  const distance = (depth: number) => t('levelsUp').replace('{n}', String(depth))
  const relation = direct ? t(direct.label) : root === owner && selection
    ? distance(selection.depth) : me ? t('noDirect') : t('working')
  const focusX = (selection ?? tree.nodes[0]!).x * column
  const focusY = (tree.depth - (selection?.depth ?? 0) + 0.5) * row

  useEffect(() => {
    if (failed) return
    let closed = false
    const ids = [...new Set([selected, owner, ...tree.nodes.map(n => n.id)])]
      .filter(id => visible.has(id) && !graph.has(id)).slice(0, 8)
    if (!ids.length) return
    void Promise.all(ids.map(async id => {
      const r = await access.Relationships(token, id)
      if (r.code === 'locked') { if (!closed) lock(); throw Error() }
      if (r.code !== 'ok' || !Array.isArray(r.relationships)) throw Error()
      return [id, relatives(id, r.relationships, visible)] as const
    })).then(batch => {
      if (!closed) load(previous => new Map([...previous, ...batch]))
    }).catch(() => { if (!closed) fail(true) })
    return () => { closed = true }
  }, [access, failed, graph, lock, owner, selected, token, tree, visible])

  useLayoutEffect(() => {
    const el = viewport.current
    if (!el || !autoFit) return
    const observer = new ResizeObserver(() => {
      if (el.clientWidth) scale(Math.max(0.65, Math.min(1, el.clientWidth / width, el.clientHeight / height)))
    })
    observer.observe(el)
    return () => observer.disconnect()
  }, [width, height, autoFit, near, life])

  useLayoutEffect(() => {
    const el = viewport.current
    if (!el) return
    el.scrollLeft = focusX * zoom - el.clientWidth / 2
    el.scrollTop = focusY * zoom - el.clientHeight / 2
  }, [focusX, focusY, zoom, near, locate, life])

  function start(id: string) {
    auto(true)
    setRoot(id)
    select(id)
    setNear(false)
    search('')
    expand(new Set([id]))
    center(n => n + 1)
  }
  function toggle(id: string) {
    const next = new Set(expanded)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    expand(next)
  }
  function fit() {
    auto(false)
    const el = viewport.current
    if (el) scale(Math.max(0.25, Math.min(1, el.clientWidth / width, el.clientHeight / height)))
    center(n => n + 1)
  }
  // 每次只展开选中支系最靠近当前人物的未展开一层。
  const trace = () => {
    if (!selection || selection.depth === 4) return start(selected)
    const ancestors = new Set([selected])
    for (const { child, parent } of tree.edges) if (ancestors.has(child.id)) ancestors.add(parent.id)
    const pending = tree.nodes.filter(n => ancestors.has(n.id) && n.depth < 4 && !expanded.has(n.id) && graph.get(n.id)?.parents.length)
    const next = pending[0]?.depth
    if (next === undefined) return fit()
    expand(new Set([...expanded, ...pending.filter(n => n.depth === next).map(n => n.id)]))
  }
  const path = new Set([selected])
  for (const e of [...tree.edges].reverse()) if (path.has(e.parent.id)) path.add(e.child.id)
  const term = query.trim().toLowerCase()
  const matches = term ? people.filter(p => [p.name, ...p.aliases, p.id].some(s => s.toLowerCase().includes(term))) : []
  const card = (id: string, label: string, centerCard = false) => {
    const p = byID.get(id)!
    return <button className="kin-card" autoFocus={centerCard} aria-pressed={id === selected} title={p.name + ' · ' + p.id}
      onClick={() => { select(id); center(n => n + 1) }}>
      <span aria-hidden="true">{Array.from(p.name)[0]}</span>
      <strong>{p.name}</strong><small>{label} · {id.slice(0, 6)}</small>
    </button>
  }
  const group = (label: string, items: Kin['parents'], focal = false) =>
    <section><h3>{label}</h3><div>
      {focal && card(selected, t('focal'), true)}
      {items.map(r => <div key={r.id + r.label}>{card(r.id, t(r.label))}</div>)}
      {!focal && !items.length && <small>—</small>}
    </div></section>

  if (life) return <article className="profile-view kin-life">
    <div className="profile-heading flex flex-wrap items-center justify-between gap-3">
      <button className="outline" autoFocus onClick={() => showLife(false)}><span aria-hidden="true">←</span>{t('backFamily')}</button>
      <button className="outline" onClick={() => profile(selected)}>{t('manageProfile')}</button>
    </div>
    <h2>{current.name}</h2>
    <small>{[...current.aliases, selected.slice(0, 8)].join(' · ')}</small>
    <Portraits key={`portraits-${selected}`} {...{ access, token, lock, t }} value={current.portraits} />
    <Homes key={`homes-${selected}`} {...{ access, token, lock, t }} homes={current.homes} />
    <dl>
      {(['birth', 'birthPlace', 'death', 'deathPlace', 'bio'] as const).map(key =>
        <div key={key}><dt>{t(key)}</dt><dd>{current[key] || t('unknown')}</dd></div>)}
    </dl>
    <PersonStories key={selected} {...{ access, token, lock, t }} id={selected} />
  </article>
  return <div className="kin">
    <aside className="kin-summary">
      <input type="search" placeholder={t('findPerson')} aria-label={t('findPerson')} value={query} onChange={e => search(e.target.value)} />
      {term && <div className="kin-results">
        {!matches.length && <small>{t('noMatches')}</small>}
        {matches.map(p => <button key={p.id} onClick={() => start(p.id)}>{p.name} · {p.id.slice(0, 8)}</button>)}
      </div>}
      <small>{t('focal')}</small>
      <h2>{current.name}</h2>
      <small>{current.aliases.join(' · ')} {current.birth || ''} {current.death && '– ' + current.death}</small>
      <p>{!owner ? t('linkSelf') : selected === owner ? t('self') :
        t('relativeToMe') + ' · ' + relation}</p>
      <button className="primary" onClick={() => showLife(true)}>{t('openProfile')}</button>
      {selected !== root && <button onClick={() => start(selected)}>{t('startHere')}</button>}
      {related.length > 0 && <>
        <hr />
        <small>{t('confirmedKin')}</small>
        <div className="kin-links">
          {related.map(({ id, label }) => <button key={id + label} title={byID.get(id)!.name + ' · ' + id}
            onClick={() => {
              if (!near && !tree.nodes.some(node => node.id === id)) return start(id)
              select(id)
              center(n => n + 1)
            }}>
            <span>{byID.get(id)!.name}</span><small>{t(label)}</small>
          </button>)}
        </div>
      </>}
      <hr />
      <small>{t('currentBranch')} · {byID.get(root)?.name}</small>
      <small>{t('shown')} {tree.nodes.length} / {t('profileCount')} {people.length}</small>
      <small>{t('confirmedOnly')}</small>
    </aside>
    <div className="kin-main">
      <div className="kin-tools">
        <button aria-pressed={!near} onClick={() => { if (!selection) start(selected); else setNear(false) }}>{t('fiveGen')}</button>
        <button aria-pressed={near} onClick={() => setNear(true)}>{t('nearFamily')}</button>
        {owner && <button className="outline" onClick={() => start(owner)}>{t('locate')}</button>}
      </div>
      {failed && <div role="alert">{t('linkError')} <button onClick={() => fail(false)}>{t('retry')}</button></div>}
      {near ? <div className="kin-near" aria-live="polite">
        {kin ? <>
          {group(t('parents'), kin.parents)}
          {group(t('peers'), kin.peers, true)}
          {group(t('childRole'), kin.children)}
        </> : !failed && <p role="status">{t('working')}</p>}
      </div> : <>
        <div className="kin-scroll" ref={viewport} tabIndex={0} role="region" aria-label={t('fiveGen')}
          onPointerDown={e => {
            if (e.pointerType !== 'mouse' || e.button || (e.target as Element).closest('button')) return
            const el = e.currentTarget
            el.setPointerCapture(e.pointerId)
            drag.current = { x: e.clientX + el.scrollLeft, y: e.clientY + el.scrollTop }
          }}
          onPointerMove={e => {
            if (!drag.current) return
            e.currentTarget.scrollLeft = drag.current.x - e.clientX
            e.currentTarget.scrollTop = drag.current.y - e.clientY
          }} onLostPointerCapture={() => { drag.current = null }}>
          <div className="kin-space" style={{ width: width * zoom, height: height * zoom }}>
            <div className="lineage" style={{ width, height, transform: 'scale(' + zoom + ')' }}>
              <svg width={width} height={height} aria-hidden="true">
                {tree.edges.map(({ parent, child }) => {
                  const x = parent.x * column, y = (tree.depth - parent.depth + 0.5) * row
                  const u = child.x * column, v = (tree.depth - child.depth + 0.5) * row
                  const mid = (y + v) / 2
                  return <path key={parent.id + child.id} className={path.has(parent.id) && path.has(child.id) ? 'traced' : ''}
                    d={`M${x} ${y} V${mid - 10} Q${x} ${mid} ${x + Math.sign(u - x) * 10} ${mid} H${u - Math.sign(u - x) * 10} Q${u} ${mid} ${u} ${mid + 10} V${v}`} />
                })}
              </svg>
              {tree.nodes.map(n => <div className="kin-node" key={n.id}
                style={{ left: n.x * column, top: (tree.depth - n.depth + 0.5) * row }}>
                {card(n.id, n.id === owner ? t('self') : n.depth > 1 ? distance(n.depth) : n.label ? t(n.label) : t('currentBranch'))}
                {n.depth < 4 && !!graph.get(n.id)?.parents.length && <button className="kin-toggle"
                  aria-expanded={expanded.has(n.id)} aria-label={t(expanded.has(n.id) ? 'hideParents' : 'openParents') + ' · ' + byID.get(n.id)?.name}
                  onClick={() => toggle(n.id)}>{expanded.has(n.id) ? '−' : '+'}</button>}
              </div>)}
            </div>
          </div>
        </div>
        <div className="kin-tools">
          {kin && !kin.parents.length ? <small>{t('noParents')}</small> :
            <button disabled={!kin} onClick={trace}>{t('trace')}</button>}
          <button aria-label={t('zoomOut')} disabled={zoom <= 0.25} onClick={() => { auto(false); scale(Math.max(0.25, zoom - 0.15)) }}>−</button>
          <small>{Math.round(zoom * 100)}%</small>
          <button aria-label={t('zoomIn')} disabled={zoom >= 2} onClick={() => { auto(false); scale(Math.min(2, zoom + 0.15)) }}>+</button>
          <button onClick={fit}>{t('fitTree')}</button>
        </div>
      </>}
    </div>
  </div>
}
