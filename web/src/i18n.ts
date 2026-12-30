const chinese = {
  heading: '家忆空间',
  tagline: '记下家人的模样、声音和故事，留给未曾谋面的你。',
  preview: '开发预览',
  note: '暂未接入家庭档案，当前可体验语言和主题切换。',
  switchLanguage: 'English',
  dark: '切换到深色模式',
  light: '切换到浅色模式',
}

type Key = keyof typeof chinese
type Language = 'zh-Hans' | 'en'

const english = {
  heading: 'Family archive',
  tagline: 'Keep the faces, voices and stories of your family for generations to come.',
  preview: 'Development preview',
  note: 'Try switching languages and themes. Family archives are not connected yet.',
  switchLanguage: '简体中文',
  dark: 'Switch to dark theme',
  light: 'Switch to light theme',
} satisfies Record<Key, string>

/** 解析本机保存的语言偏好，未设置或无可用译本时使用简体中文。 */
export function languageFor(value: string | null): Language {
  return value && /^en(?:-[a-z0-9]{2,8})*$/i.test(value) ? 'en' : 'zh-Hans'
}

/** 从本地字典读取界面文案，缺少英文译文时返回简中原文。 */
export function translate(language: Language, key: Key, translations: Partial<Record<Key, string>> = english) {
  return language === 'en' ? translations[key] ?? chinese[key] : chinese[key]
}
