// 软件设置窗口。Application settings dialog with session-scoped actions.
import { useContext, useEffectEvent, useLayoutEffect, useRef, useState } from 'react'
import { Preferences } from './preferences'

type Props = {
  name?: string
  edit?: () => void
  storage?: ((english: boolean) => void) | undefined
  blocked?: boolean
  moving?: boolean
}

export function Settings({ name, edit, storage, blocked, moving }: Props) {
  const prefs = useContext(Preferences)!
  const { t, open, show, dark } = prefs
  const dialog = useRef<HTMLDialogElement>(null)
  const [section, select] = useState<'appearance' | 'personal' | 'storage'>('appearance')
  const items = (['appearance', 'personal', 'storage'] as const).filter(key =>
    key === 'appearance' || (key === 'personal' ? edit : storage))
  const active = items.includes(section) ? section : 'appearance'

  const native = window.go?.main?.Access?.Preferences
  const [fallback, setFallback] = useState(false)
  const apply = useEffectEvent((result: { english: boolean, dark: boolean, profile: boolean, storage: boolean } | null) => {
    show(false)
    if (!result) return
    if (result.english !== (document.documentElement.lang === 'en')) prefs.toggleLanguage()
    if (result.dark !== dark) prefs.toggleTheme()
    if (blocked) return
    if (result.profile) edit?.()
    if (result.storage) storage?.(result.english)
  })
  const launch = useEffectEvent(() => native!(document.documentElement.lang === 'en', dark, !!edit, !!name, !!blocked))
  // 模态窗口使主界面和键盘操作一起暂停。The top layer makes the rest of the app inert.
  useLayoutEffect(() => {
    const node = dialog.current!
    if (open && native && !fallback && !moving) {
      let closed = false
      // 延后到挂载完成，避免开发模式重复打开原生窗口。Skip discarded React mounts.
      void Promise.resolve().then(async () => {
        if (closed) return
        try {
          const result = await launch()
          if (!closed) apply(result)
        } catch {
          if (!closed) setFallback(true)
        }
      })
      return () => { closed = true }
    }
    if (open || moving) node.showModal()
    return () => node.close()
  }, [open, moving, native, fallback])

  return <dialog ref={dialog} aria-label={t('settings')} onCancel={event => {
    event.preventDefault()
    if (!moving) show(false)
  }} className="w-[min(42rem,96vw)] max-w-none rounded-2xl border-0 bg-(--surface) p-0 text-(--ink) shadow-xl backdrop:bg-black/35">
    {moving ? <div role="status" className="grid min-h-48 place-content-center gap-4 p-8 text-center">
      <progress className="mx-auto"/>{t('storageBusy')}
    </div> : <div className="grid min-h-80 grid-cols-[32%_1fr] text-left">
      <nav aria-label={t('settings')} className="flex flex-col gap-1 bg-(--hill) p-2 sm:p-4">
        <strong className="px-2 py-4">{t('settings')}</strong>
        {items.map(key => <button key={key} aria-current={active === key ? 'page' : undefined}
          className="justify-items-start rounded-lg text-sm wrap-anywhere aria-[current=page]:bg-(--surface) aria-[current=page]:font-semibold"
          onClick={() => select(key)}>{t(key)}</button>)}
      </nav>
      <div className="min-w-0 p-3 sm:p-6">
        <div className="mb-4 flex items-center justify-between gap-1">
          <h2 className="m-0 text-lg">{t(active)}</h2>
          <button aria-label={t('closeSettings')} onClick={() => show(false)}>✕</button>
        </div>
        {active === 'appearance' && <>
          <div className="flex flex-wrap items-center justify-between gap-2 py-3">
            <span>{t('language')}</span>
            <button className="bg-(--hill)" onClick={prefs.toggleLanguage}>{t('switchLanguage')}</button>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-2 py-3">
            <span>{t('theme')}</span>
            <button className="bg-(--hill)" onClick={prefs.toggleTheme}>{t(dark ? 'light' : 'dark')}</button>
          </div>
        </>}
        {active === 'personal' && <>
          <p className="mb-5 wrap-anywhere">{name || t('personalHint')}</p>
          <button className="bg-(--hill)" disabled={blocked} onClick={() => { show(false); edit?.() }}>
            {t(name ? 'editSelf' : 'chooseSelf')}
          </button>
        </>}
        {active === 'storage' && <>
          <p className="mb-5 text-sm leading-relaxed">{t('moveHint')}</p>
          <button disabled={blocked} className="bg-(--hill)" onClick={() => { show(false); storage?.(document.documentElement.lang === 'en') }}>{t('storageAction')}</button>
        </>}
        {blocked && active !== 'appearance' && <p>{t('finishEdit')}</p>}
      </div>
    </div>}
  </dialog>
}
