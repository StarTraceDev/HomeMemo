// 视频记录和播放路径校验。Video record and playback path validation.

/** 视频容器格式，与存储层的 blob.format 保持一致。 */
export const videoFormats = ['mp4', 'mov', 'm4v', 'mkv', 'webm', 'avi']
const states = ['queued', 'running', 'done', 'failed', 'cancelled']

/** 视频元数据与预览任务状态，不包含原件路径或摘要。 */
export type VideoRecord = {
  id: string, name: string, format: string, size: number, width: number, height: number,
  durationMs: number, state: string, progress: number, error: string,
  poster: boolean, preview: boolean, reused: boolean,
}

/** 校验单条视频响应，拒绝缺字段或类型不符的数据。 */
export function validVideo(value?: VideoRecord): value is VideoRecord {
  return !!value && typeof value.id === 'string' && !!value.id && typeof value.name === 'string'
    && videoFormats.includes(value.format) && Number.isSafeInteger(value.size) && value.size > 0
    && [value.width, value.height, value.durationMs, value.progress].every(n => Number.isSafeInteger(n) && n >= 0)
    && states.includes(value.state) && value.progress <= 100 && typeof value.error === 'string'
    && typeof value.poster === 'boolean' && typeof value.preview === 'boolean' && typeof value.reused === 'boolean'
}

/** 只接受视频授权接口签发的本地预览路径。 */
export function validVideoStream(stream: unknown): stream is string {
  return typeof stream === 'string' && /^\/videos\/[a-zA-Z0-9]{20,64}\.mp4$/u.test(stream)
}

/** 将毫秒时长显示为分:秒，不补造精度。 */
export function durationText(ms: number) {
  const total = Math.max(0, Math.round(ms / 1000))
  return Math.floor(total / 60) + ':' + String(total % 60).padStart(2, '0')
}
