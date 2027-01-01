// 将录音降采样成单声道预览。Render a mono WAV at 16 kHz.
export function wave(buffer: AudioBuffer) {
  const count = buffer.length
  const bytes = new ArrayBuffer(44 + count * 2)
  const view = new DataView(bytes)
  const text = (offset: number, value: string) => {
    for (let i = 0; i < value.length; i++) view.setUint8(offset + i, value.charCodeAt(i))
  }
  text(0, 'RIFF')
  view.setUint32(4, count * 2 + 36, true)
  text(8, 'WAVEfmt ')
  view.setUint32(16, 16, true)
  view.setUint16(20, 1, true)
  view.setUint16(22, 1, true)
  view.setUint32(24, 16000, true)
  view.setUint32(28, 32000, true)
  view.setUint16(32, 2, true)
  view.setUint16(34, 16, true)
  text(36, 'data')
  view.setUint32(40, count * 2, true)
  const channels = Array.from({ length: buffer.numberOfChannels }, (_, i) => buffer.getChannelData(i))
  for (let i = 0; i < count; i++) {
    const sum = channels.reduce((n, channel) => n + (channel[i] ?? 0), 0)
    view.setInt16(44 + i * 2, Math.round(Math.min(1, Math.max(-1, sum / channels.length)) * 32767), true)
  }
  return new Blob([bytes], { type: 'audio/wav' })
}
