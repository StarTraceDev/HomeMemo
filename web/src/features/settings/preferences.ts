// 跨界面共享显示偏好。Share display preferences without storing archive data.
import { createContext } from 'react'
import type { translate } from '../../shared/i18n'

export const Preferences = createContext<{
  t: (key: Parameters<typeof translate>[1]) => string
  dark: boolean
  toggleTheme(): void
  toggleLanguage(): void
  open: boolean
  show(value: boolean): void
} | null>(null)
