// 视频原件与预览访问测试。Video originals and preview access tests.

import { describe, expect, it } from 'vitest'
import { durationText, validVideo, validVideoStream, type VideoRecord } from './videoRecord'

const sample: VideoRecord = {
  id: 'abc', name: '录像.mp4', format: 'mp4', size: 1000, width: 640, height: 360,
  durationMs: 65000, state: 'done', progress: 100, error: '', poster: true, preview: true, reused: false,
}

describe('video records', () => {
  it('accepts complete records for supported containers only', () => {
    expect(validVideo(sample)).toBe(true)
    for (const format of ['mov', 'm4v', 'mkv', 'webm', 'avi']) {
      expect(validVideo({ ...sample, format })).toBe(true)
    }
    expect(validVideo({ ...sample, format: 'jpeg' })).toBe(false)
    expect(validVideo({ ...sample, state: 'paused' })).toBe(false)
    expect(validVideo({ ...sample, progress: 101 })).toBe(false)
    expect(validVideo({ ...sample, size: 0 })).toBe(false)
    expect(validVideo({ ...sample, poster: 'yes' as unknown as boolean })).toBe(false)
    expect(validVideo(undefined)).toBe(false)
  })

  it('accepts only local video preview paths issued by the backend', () => {
    expect(validVideoStream('/videos/' + 'a'.repeat(26) + '.mp4')).toBe(true)
    expect(validVideoStream('/videos/../originals/x.mp4')).toBe(false)
    expect(validVideoStream('/recordings/' + 'a'.repeat(26) + '.mp4')).toBe(false)
    expect(validVideoStream('/videos/' + 'a'.repeat(26) + '.mov')).toBe(false)
    expect(validVideoStream(undefined)).toBe(false)
  })

  it('formats durations without inventing precision', () => {
    expect(durationText(0)).toBe('0:00')
    expect(durationText(1999)).toBe('0:02')
    expect(durationText(65000)).toBe('1:05')
  })
})
