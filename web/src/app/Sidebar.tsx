// 档案模块导航与折叠状态。Archive navigation and sidebar state.

import { useState } from 'react'
import type { translate } from '../shared/i18n'

const icons = {
  family: 'M9 3h6v5H9zM12 8v5m-7 3v-3h14v3M2 16h6v5H2zM16 16h6v5h-6z',
  people: 'M16 8a4 4 0 1 1-8 0 4 4 0 0 1 8 0ZM4 21a8 7 0 0 1 16 0',
  timeline: 'M5 4v16M5 8h6M5 13h9M5 18h5',
  photos: 'M3 4h18v16H3zM3 17l6-6 5 5 3-3 4 4M16 8h.1',
  recordings: 'M9 6a3 3 0 0 1 6 0v6a3 3 0 0 1-6 0zM5 11a7 7 0 0 0 14 0M12 18v4',
  videos: 'M4 6h16v12H4zM10 9l5 3-5 3z',
  stories: 'M12 6Q8 3 2 5v14q6-2 10 1 4-3 10-1V5q-6-2-10 1v14',
  audience: 'M12 2l9 4v5q0 7-9 11-9-4-9-11V6zM8 12l3 3 5-6',
  recovery: 'M14 4a5 5 0 1 1-2 9l-8 8H2v-4l8-8a5 5 0 0 1 4-5M16 8h.1',
  trash: 'M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7M14 10v7',
  backup: 'M3 5h18v5H3zM5 10v10h14V10M10 14h4',
}

/** 管理员解锁后的主视图。 */
export type View = keyof typeof icons

type Props = {
  settings?: (() => void) | undefined, view: View, navigate(view: View): void, disabled: boolean, hasPeople: boolean,
  hosted: boolean, t: (key: Parameters<typeof translate>[1]) => string
}

/** 桌面保留图标栏，窄屏菜单在选中页面后自动关闭。 */
export function Sidebar({ settings, view, navigate, disabled, hasPeople, hosted, t }: Props) {
  const [folded, fold] = useState(false)
  const [open, show] = useState(false)
  const toggle = (mobile: boolean, expanded: boolean) => {
    const label = t(expanded ? 'foldNav' : 'expandNav')
    return <button className={mobile ? 'mobile-toggle' : 'rail-toggle'} title={label} aria-label={label}
      aria-expanded={expanded} aria-controls="archive-links" onClick={() => mobile ? show(!open) : fold(!folded)}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="2" y="4" width="20" height="16" rx="3" /><path d="M9 4v16" /></svg>
      {mobile && t('archiveNav')}
    </button>
  }
  function link(tab: View) {
    return <button key={tab} title={t(tab)} aria-label={t(tab)} aria-current={tab === view ? 'page' : undefined}
      disabled={disabled || (tab === 'family' && !hasPeople)} onClick={() => { navigate(tab); show(false) }}>
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d={icons[tab]} /></svg>
      <span>{t(tab)}</span>
    </button>
  }
  return <nav className="archive-nav" aria-label={t('archiveNav')} data-folded={folded} data-open={open}>
    {toggle(false, !folded)}
    {toggle(true, open)}
    <div id="archive-links">
      <small>{t('archiveGroup')}</small>
      {link('family')}{link('people')}{link('timeline')}{link('photos')}{link('videos')}{link('recordings')}{link('stories')}
      <small>{t('manageGroup')}</small>
      {link('audience')}{link('trash')}{link('recovery')}{!hosted && link('backup')}
      {settings && <button title={t('settings')} aria-label={t('settings')} aria-haspopup="dialog"
        disabled={disabled} onClick={() => { show(false); settings() }}>
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M4 7h4m4 0h8M4 17h8m4 0h4" /><circle cx="10" cy="7" r="2.5" /><circle cx="14" cy="17" r="2.5" />
        </svg>
        <span>{t('settings')}</span>
      </button>}
    </div>
  </nav>
}
