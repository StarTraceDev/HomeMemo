// 只缓存授权预览。Keep rendered media only, never a playback URL or original upload.
import type { Access } from '../access/AccessPanel'
import { validStream } from '../media/Recordings'
import { validVideoStream } from '../media/videoRecord'

export type Kind = 'photo' | 'audio' | 'video'

import { wave } from '../media/wave'

export async function preview(api: Access, token: string, id: string, kind: Kind) {
  if (kind === 'photo') {
    const { code, image } = await api.PhotoPreview(token, id, true)
    if (code !== 'ok' || !image?.startsWith('/9j/') || image.length > 5592408) throw Error(code)
    const blob = new Blob([Uint8Array.from(atob(image), c => c.charCodeAt(0))], { type: 'image/jpeg' })
    const bitmap = await createImageBitmap(blob)
    bitmap.close()
    return blob
  }
  const audio = kind === 'audio'
  const { stream, code } = await (audio ? api.PlayRecording(token, id) : api.PlayVideo(token, id))
  if (code !== 'ok' || !stream || !(audio ? validStream(stream) : validVideoStream(stream))) throw Error(code)
  const response = await fetch(stream, { mode: 'same-origin', redirect: 'error', cache: 'no-store' })
  if (response.status !== 200) throw Error()
  const data = await response.blob()
  if (!data.size || data.size !== Number(response.headers.get('content-length'))) throw Error()
  if (!audio) return data.slice(0, data.size, 'video/mp4')
  const decoded = await new OfflineAudioContext(1, 1, 16000).decodeAudioData(await data.arrayBuffer())
  if (decoded.sampleRate !== 16000 || !decoded.length) throw Error()
  return wave(decoded)
}
