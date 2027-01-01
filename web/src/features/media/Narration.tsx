// 故事录音草稿与试听。Keep microphone drafts in memory until the story is submitted.
import { useEffect, useRef, useState } from 'react'
import type { translate } from '../../shared/i18n'
import { hosted } from '../../shared/http'
import { checksum, upload } from './upload'
import { wave } from './wave'

type Key = Parameters<typeof translate>[1]
type Props = { file?: File, change(file?: File): void, pending(active: boolean): void, t(key: Key): string }

export async function stageNarration(token: string, file: File) {
  const signal = new AbortController().signal
  const progress = () => {}
  if (hosted) return upload(file, token, signal, progress, true)
  const bridge = window.go?.main?.Access?.Narration
  if (!bridge) throw Error('unavailable')
  const info = { name: file.name, size: file.size, sha256: await checksum(file, signal, progress) }
  const start = await bridge(token, '', info, 0, '')
  if (!start.upload) throw Error(start.code)
  const { id } = start.upload
  for (let offset = start.upload.offset; offset < file.size;) {
    // 每次桥接最多半兆，避免整段音频转成一个字符串。Bound the size of each bridge message.
    const bytes = new Uint8Array(await file.slice(offset, offset + 524288).arrayBuffer())
    const parts = []
    for (let i = 0; i < bytes.length; i += 16384) parts.push(String.fromCharCode(...bytes.subarray(i, i + 16384)))
    const result = await bridge(token, id, info, offset, btoa(parts.join('')))
    if (result.upload?.offset !== offset + bytes.length) throw Error(result.code)
    offset = result.upload.offset
  }
  return id
}

export function Narration({ file, change, pending, t }: Props) {
  const [phase, setPhase] = useState<'ready' | 'request' | 'capture' | 'decode'>('ready')
  const [issue, report] = useState<Key>()
  const [seconds, tick] = useState(0)
  const active = useRef<MediaRecorder | null>(null)
  const generation = useRef(0)
  const player = useRef<HTMLAudioElement>(null)
  function release() {
    generation.current++
    const recorder = active.current
    active.current = null
    if (recorder?.state === 'recording') recorder.stop()
    recorder?.stream.getTracks().forEach(track => track.stop())
  }
  useEffect(() => release, [])
  useEffect(() => {
    const audio = player.current
    if (!file || !audio) return
    const url = URL.createObjectURL(file)
    audio.src = url
    return () => { audio.pause(); audio.removeAttribute('src'); URL.revokeObjectURL(url) }
  }, [file])
  useEffect(() => {
    if (phase !== 'capture') return
    const timer = setInterval(() => tick(n => n + 1), 1000)
    const stop = setTimeout(() => { if (active.current?.state === 'recording') active.current.stop() }, 600000)
    return () => { clearInterval(timer); clearTimeout(stop) }
  }, [phase])
  function finish(error?: Key) {
    release()
    setPhase('ready')
    pending(false)
    report(error)
  }
  async function start() {
    const ticket = ++generation.current
    report(undefined)
    pending(true)
    setPhase('request')
    player.current?.pause()
    let stream: MediaStream | undefined
    try {
      stream = await navigator.mediaDevices.getUserMedia({ audio: true, video: false })
      if (ticket !== generation.current) {
        stream.getTracks().forEach(track => track.stop())
        return
      }
      const recorder = new MediaRecorder(stream)
      active.current = recorder
      const parts: Blob[] = []
      recorder.ondataavailable = e => { if (ticket === generation.current) parts.push(e.data) }
      recorder.onerror = () => { if (ticket === generation.current) finish('micBlocked') }
      recorder.onstop = async () => {
        recorder.stream.getTracks().forEach(track => track.stop())
        if (ticket !== generation.current) return
        setPhase('decode')
        try {
          const bytes = await new Blob(parts, { type: recorder.mimeType }).arrayBuffer()
          const decoded = await new OfflineAudioContext(1, 1, 16000).decodeAudioData(bytes)
          if (ticket !== generation.current) return
          if (!decoded.length || decoded.sampleRate !== 16000) throw Error()
          change(new File([wave(decoded)], 'HomeMemo-' + Date.now() + '.wav', { type: 'audio/wav' }))
          finish()
        } catch { if (ticket === generation.current) finish('micBlocked') }
      }
      recorder.start()
      tick(0)
      setPhase('capture')
    } catch (error) {
      stream?.getTracks().forEach(track => track.stop())
      if (ticket === generation.current) finish(error instanceof DOMException && error.name === 'NotAllowedError' ? 'micDenied' : 'micBlocked')
    }
  }
  return <div className="wide grid min-w-0 gap-2 rounded-xl bg-(--hill) p-4">
    <small>{t('micHint')}</small>
    {file && phase === 'ready' && <><bdi className="wrap-anywhere">{file.name}</bdi>
      <audio ref={player} controls className="max-w-full" aria-label={t('micListen')} /></>}
    <div className="flex flex-wrap items-center gap-2">
      {phase === 'ready' && <button type="button" className="outline" onClick={start}>{t(file ? 'micAgain' : 'micStart')}</button>}
      {phase === 'capture' && <>
        <span className="tabular-nums">{Math.floor(seconds / 60)}:{String(seconds % 60).padStart(2, '0')}</span>
        <button type="button" className="outline" onClick={() => active.current?.stop()}>{t('micStop')}</button>
      </>}
      {(phase === 'request' || phase === 'decode') && <span role="status">{t('micWait')}</span>}
      {(phase !== 'ready' || file) && <button type="button" onClick={() => { finish(); change() }}>{t('micDrop')}</button>}
    </div>
    {phase === 'ready' && <label>{t('micFallback')}
      <input type="file" accept=".wav,.mp3,.m4a" onChange={event => {
        const candidate = event.target.files?.[0]
        event.target.value = ''
        if (!candidate) return
        if (!/\.(wav|mp3|m4a)$/i.test(candidate.name) || !candidate.size || candidate.size > 64 * 1024 ** 2) return report('micInvalid')
        report(undefined)
        change(candidate)
      }} />
    </label>}
    {issue && <p role="alert">{t(issue)}</p>}
  </div>
}
