import { hosted } from './http'
import { useLayoutEffect, useState } from 'react'
import { AccessPanel } from './AccessPanel'
import { languageFor, translate } from './i18n'

function readPreference(key: string) {
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}

function Landscape() {
  return (
    <svg className="landscape" viewBox="0 0 390 135" aria-hidden="true">
      <circle cx="253" cy="41" r="31" fill="var(--sun)" />
      <path fill="var(--hill)" d="M10 106Q66 55 92 65T146 59Q180 38 219 59T268 68Q285 59 310 71L380 106Z" />
      <g stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" fill="none">
        <path d="M92 34q5-3 10 3 4-6 10-5M165 12q5-3 9 2 4-6 10-4" />
        <path d="M111 107V71L142 43 174 71V107ZM174 107V81L194 64H246L265 81V107Z" fill="var(--surface)" />
        <path d="M100 72Q112 72 142 39 172 72 184 72M119 65H165M134 107V84H149V107" />
        <path d="M193 85H246M201 90V99H214V90M228 90V99H241V90" />
        <path d="M295 107Q302 81 297 62T299 30L310 12M298 39L284 23M298 52L276 36M290 50L267 47M298 75L316 56 319 41M316 56L334 50" />
        <g stroke="none" fill="var(--fruit)">
          <circle cx="276" cy="36" r="6" />
          <circle cx="284" cy="23" r="5" />
          <circle cx="303" cy="28" r="4" />
          <circle cx="293" cy="57" r="6" />
          <circle cx="319" cy="41" r="6" />
          <circle cx="334" cy="54" r="5" />
        </g>
        <path d="M63 103Q71 87 80 103Q89 94 93 103M325 103Q332 92 341 103M28 107H364M65 115H133M154 119H207M230 115H318M178 126H242" />
      </g>
    </svg>
  )
}

function ThemeIcon({ dark }: { dark: boolean }) {
  return (
    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor"
      strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      {dark ? (
        <>
          <circle cx="12" cy="12" r="4" />
          <path d="M12 2V4M12 20V22M2 12H4M20 12H22M5 5L6.5 6.5M17.5 17.5L19 19M5 19L6.5 17.5M17.5 6.5L19 5" />
        </>
      ) : <path d="M21 13A9.5 9.5 0 0 1 11 3 9.5 9.5 0 1 0 21 13Z" />}
    </svg>
  )
}

/** 离线启动页。浏览器无法持久化偏好时，显示设置仍在当前会话内生效。 */
export function App() {
  const [language, setLanguage] = useState(() => languageFor(readPreference('homememo.language')))
  const [dark, setDark] = useState(() => readPreference('homememo.theme') === 'dark')
  const nextLanguage = language === 'en' ? 'zh-Hans' : 'en'
  const desktop = hosted || !!(window.go || window.wails || location.hostname === 'wails.localhost' || location.protocol === 'wails:')
  const native = desktop && !hosted
  const mac = native && navigator.userAgent.includes('Macintosh')
  const theme = dark ? 'dark' : 'light'
  const t = (key: Parameters<typeof translate>[1]) => translate(language, key)

  useLayoutEffect(() => {
    document.documentElement.lang = language
    document.documentElement.dataset.theme = theme
    document.title = translate(language, 'heading') + ' · HomeMemo'
    try {
      localStorage.setItem('homememo.language', language)
      localStorage.setItem('homememo.theme', theme)
    } catch {
      // 隐私模式可能禁止写入，保留当前页面内的选择。
    }
  }, [language, theme])

  return (
    <>
      <header className={native ? (mac ? 'app-bar mac-bar' : 'app-bar') : undefined}>
        <div className="brand"><img src="/homememo.svg" width="32" height="32" alt="" />HomeMemo</div>
        <div className="controls">
          <button lang={nextLanguage} onClick={() => setLanguage(nextLanguage)}>
            {t('switchLanguage')}
          </button>
          <button aria-label={t(dark ? 'light' : 'dark')} onClick={() => setDark(!dark)}>
            <ThemeIcon dark={dark} />
          </button>
        </div>
      </header>
      <main className={desktop ? 'desktop' : undefined}>
        <div className="welcome">
          <Landscape />
          <h1>{t('heading')}</h1>
          <p>{t('tagline')}</p>
        </div>
        {desktop && <AccessPanel t={t} />}
      </main>
      <footer>
        <strong>{t('preview')}</strong>
        <span>{t(hosted ? 'hostedNote' : desktop ? 'localNote' : 'note')}</span>
      </footer>
    </>
  )
}
