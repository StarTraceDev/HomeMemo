// 离线翻译回退测试。Offline translation fallback tests.

import { describe, expect, it } from 'vitest'
import { languageFor, translate } from './i18n'

describe('offline copy', () => {
  it('defaults to Simplified Chinese without using the browser language', () => {
    for (const value of [null, '', 'unknown', 'english', 'zh-Hant']) {
      expect(languageFor(value)).toBe('zh-Hans')
    }
    expect(translate('zh-Hans', 'heading')).toBe('家忆空间')
  })

  it('uses the bundled English dictionary for English regions', () => {
    expect(languageFor('en-GB')).toBe('en')
    expect(translate('en', 'heading')).toBe('Family archive')
  })

  it('falls back to the Chinese text when the English key is absent', () => {
    expect(translate('en', 'heading', {})).toBe('家忆空间')
  })
})
