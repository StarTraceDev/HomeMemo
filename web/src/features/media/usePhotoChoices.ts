// 可选照片加载与会话失效。Photo choices and session expiry.

import { useState } from 'react'
import type { StoryAccess } from '../stories/Stories'

type Choice = { id: string, name: string }

/** 按需读取完整的授权照片列表。选择器只保存名称与编号。 */
export function usePhotoChoices(access: StoryAccess, token: string, lock: () => void) {
  const [choices, setChoices] = useState<Choice[]>()
  const [status, setStatus] = useState<'ready' | 'working' | 'failed'>('ready')
  async function choose() {
    setStatus('working')
    try {
      // 此目录覆盖所有导入记录，包括最近二十张以外的照片。只取媒体选项。
      const result = await access.Stories(token)
      if (result.code === 'locked') return lock()
      const media = result.library?.media
      if (result.code === 'ok' && Array.isArray(media)) {
        setChoices(media.filter(m => m && ['jpeg', 'png'].includes(m.format)
          && typeof m.name === 'string' && typeof m.id === 'string' && /^[a-f0-9-]{36}$/.test(m.id))
          .map(({ id, name }) => ({ id, name })))
        setStatus('ready')
        return
      }
    } catch { /* 保留当前选择，允许重新读取。 */ }
    setStatus('failed')
  }

  return { choices, status, choose }
}
