// 按块计算摘要并从服务端断点继续。Hash incrementally and resume at the server's durable offset.
import { sha256 } from '@noble/hashes/sha2.js'
import { bytesToHex } from '@noble/hashes/utils.js'

const chunk = 8 * 1024 * 1024
const endpoint = '/api/v1/uploads'
export type Phase = 'hashFile' | 'sendFile' | 'verifyFile'

export async function upload(file: File, csrf: string, signal: AbortSignal,
  progress: (phase: Phase, percent: number) => void, stageOnly = false) {
  async function request(method: string, suffix: string, data?: BodyInit, offset?: number) {
    signal.throwIfAborted()
    const headers = new Headers({ 'X-HomeMemo-CSRF': csrf })
    if (method === 'POST') headers.set('Content-Type', 'application/json')
    if (offset !== undefined) {
      headers.set('Content-Type', 'application/offset+octet-stream')
      headers.set('Upload-Offset', String(offset))
    }
    const response = await fetch(endpoint + suffix, {
      method, headers, body: data, signal, mode: 'same-origin', credentials: 'same-origin', redirect: 'error',
    })
    if (response.status === 401 || response.status === 403) throw Error('locked')
    if (response.status === 409 && method === 'PATCH') return response
    if (!response.ok) {
      const message = await response.json().catch(() => ({}))
      throw Error(message.code || 'uploadError')
    }
    return response
  }

  const digest = await checksum(file, signal, progress)
  const begin = await request('POST', '', JSON.stringify({ name: file.name, size: file.size, sha256: digest }))
  const { upload } = await begin.json()
  if (!/^[a-f0-9-]{36}$/.test(upload.id)) throw Error('uploadError')
  const path = '/' + upload.id
  async function checkpoint() {
    const head = await request('HEAD', path)
    const value = head.headers.get('Upload-Offset')
    const offset = Number(value)
    if (!value || !Number.isSafeInteger(offset) || offset < 0 || offset > file.size ||
      Number(head.headers.get('Upload-Length')) !== file.size) throw Error('uploadError')
    return offset
  }
  let offset = await checkpoint()
  let conflicts = 0
  while (offset < file.size) {
    progress('sendFile', Math.floor(100 * offset / file.size))
    const end = Math.min(file.size, offset + chunk)
    const result = await request('PATCH', path, file.slice(offset, end), offset)
    if (result.status === 409) {
      if (++conflicts > 3) throw Error('uploadError')
      offset = await checkpoint()
    } else {
      if (Number(result.headers.get('Upload-Offset')) !== end) throw Error('uploadError')
      offset = end
      conflicts = 0
    }
  }
  if (stageOnly) return upload.id as string
  progress('verifyFile', 100)
  const receipt = await (await request('POST', path + '/complete', '{}')).json()
  if (!receipt.upload?.asset) throw Error('uploadError')
}

export async function checksum(file: File, signal: AbortSignal, progress: (phase: Phase, percent: number) => void) {
  const hash = sha256.create()
  for (let start = 0; start < file.size; start += chunk) {
    signal.throwIfAborted()
    const bytes = await file.slice(start, start + chunk).arrayBuffer()
    hash.update(new Uint8Array(bytes))
    progress('hashFile', Math.floor(100 * (start + bytes.byteLength) / file.size))
  }
  return bytesToHex(hash.digest())
}
