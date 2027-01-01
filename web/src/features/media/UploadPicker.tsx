// 自托管媒体上传。Keep selected files and progress in memory only while signed in.
import { useEffect, useRef, useState } from 'react'
import type { translate } from '../../shared/i18n'
import { upload, type Phase } from './upload'

const extensions = {
  photos: '.jpg,.jpeg,.png',
  recordings: '.wav,.mp3,.m4a',
  videos: '.mp4,.m4v,.mov,.mkv,.webm,.avi',
}
type Props = {
  kind: keyof typeof extensions
  token: string
  lock(): void
  refresh(): void
  t(key: Parameters<typeof translate>[1]): string
}

export function UploadPicker({ kind, token, t, lock, refresh }: Props) {
  const [file, select] = useState<File>()
  const [phase, update] = useState<Phase>()
  const [percent, progress] = useState(0)
  const [message, notify] = useState<Parameters<typeof t>[0]>()
  const active = useRef<AbortController | null>(null)
  useEffect(() => () => active.current?.abort(), [])
  async function start(input: File) {
    if (active.current) return
    notify(undefined)
    select(undefined)
    if (input.size < 1 || input.size > (kind === 'videos' ? 10 * 1024 ** 3 : 64 * 1024 ** 2) ||
        !extensions[kind].split(',').some(ext => input.name.toLowerCase().endsWith(ext))) {
      notify('uploadInvalid')
      return
    }
    const controller = new AbortController()
    active.current = controller
    select(input)
    progress(0)
    update('hashFile')
    try {
      await upload(input, token, controller.signal, (step, value) => { update(step); progress(value) })
      select(undefined)
      notify('originalSaved')
      refresh()
    } catch (error) {
      const code = error instanceof Error ? error.message : ''
      if (code === 'locked') return lock()
      if (controller.signal.aborted) notify('filePaused')
      else if (code === 'quota' || code === 'noSpace') notify('uploadQuota')
      else if (['invalidPhoto', 'invalidVideo', 'checksum', 'invalid', 'tooLarge'].includes(code)) notify('uploadInvalid')
      else notify('uploadError')
    } finally {
      active.current = null
      update(undefined)
    }
  }
  return <div className="mb-5 grid min-w-0 gap-3 rounded-xl bg-(--hill) p-4">
    <strong>{t('uploadTitle')}</strong>
    <small>{t('uploadHint')}</small>
    <input type="file" className="max-w-full" aria-label={t('uploadTitle')} accept={extensions[kind]} disabled={!!phase}
      onChange={event => {
        const input = event.target.files?.[0]
        event.target.value = ''
        if (input) void start(input)
      }} />
    {file && <bdi className="wrap-anywhere">{file.name}</bdi>}
    {phase && <div className="flex flex-wrap items-center gap-3">
      <progress aria-label={t(phase)} max={100} value={percent} />
      <span role="status">{t(phase)} {percent}%</span>
      {phase !== 'verifyFile' && <button className="outline" onClick={() => active.current?.abort()}>{t('filePause')}</button>}
    </div>}
    {message && <span role="status">{t(message)}</span>}
    {file && !phase && <button className="outline justify-self-start" onClick={() => void start(file)}>{t('fileResume')}</button>}
  </div>
}
