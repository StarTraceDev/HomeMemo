const chinese = {
  create: '创建管理员',
  guidance: '请设置 15 至 256 个字符的密码，可使用中文长句。预览版暂不支持找回密码，请妥善保存。',
  password: '管理员密码',
  confirmation: '确认密码',
  createAndOpen: '创建并打开档案',
  unlock: '解锁档案',
  lock: '锁定档案',
  opened: '档案已解锁',
  admin: '当前身份为管理员',
  identifier: '档案编号前八位',
  working: '正在处理…',
  retry: '重试',
  mismatch: '两次输入的密码不一致，请重新输入。',
  invalid: '密码须为 15 至 256 个字符，不能全是空格。',
  denied: '密码错误，请重新输入。',
  exists: '管理员已创建，请使用原密码解锁。',
  wait: '尝试次数过多，请在 30 秒后重试。',
  unavailable: '无法访问档案，请检查磁盘连接后重试。',
  lockFailed: '无法确认档案是否已锁定。请重试或退出应用。',
  localNote: '密码仅用于本机登录，磁盘上的档案未加密。请使用虚构资料。',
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
  create: 'Create administrator',
  guidance: 'Use 15 to 256 characters. A long phrase works well. Keep your password safe. This preview has no password recovery.',
  password: 'Administrator password',
  confirmation: 'Confirm password',
  createAndOpen: 'Create and open archive',
  unlock: 'Unlock archive',
  lock: 'Lock archive',
  opened: 'Archive unlocked',
  admin: 'Signed in as administrator',
  identifier: 'Archive ID prefix',
  working: 'Please wait…',
  retry: 'Retry',
  mismatch: 'Passwords do not match. Enter both again.',
  invalid: 'Use 15 to 256 characters and include a non-space character.',
  denied: 'Incorrect password. Try again.',
  exists: 'An administrator exists. Enter the original password.',
  wait: 'Too many attempts. Try again in 30 seconds.',
  unavailable: 'Cannot access the archive. Check the drive and retry.',
  lockFailed: 'Could not confirm the lock. Retry or quit the app.',
  localNote: 'The password protects local sign-in only. Files are unencrypted. Use sample data.',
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
