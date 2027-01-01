// 每次登录独占一个预览分区，不保存登录凭据。A per-login cache namespace contains no credentials.
const key = 'homememo.offline'
const lifetime = 30 * 60 * 1000
export type Item = { scope: string, id: string, name: string, data: Blob }

export function current() {
  try {
    const value = JSON.parse(sessionStorage.getItem(key) || 'null')
    if (value && value.expires > Date.now() && typeof value.scope === 'string')
      return value as { scope: string, expires: number }
  } catch { /* 存储被禁用。Storage is unavailable. */ }
}

function transaction<T>(action: (store: IDBObjectStore) => IDBRequest<T>, write = false): Promise<T> {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open('homememo-previews', 1)
    request.onupgradeneeded = () => request.result.createObjectStore('items', { keyPath: ['scope', 'id'] })
    request.onerror = () => reject(request.error)
    request.onsuccess = () => {
      const db = request.result
      try {
        const tx = db.transaction('items', write ? 'readwrite' : 'readonly')
        const result = action(tx.objectStore('items'))
        // 只有事务提交后才显示可用。A successful request alone does not guarantee persistence.
        tx.oncomplete = () => resolve(result.result)
        tx.onabort = () => reject(tx.error)
      } catch (error) { reject(error) }
      finally { db.close() }
    }
  })
}

function range(scope: string) {
  return IDBKeyRange.bound([scope, ''], [scope, '\uffff'])
}
export function list(scope: string): Promise<Item[]> {
  return transaction(store => store.getAll(range(scope)))
}
export function remove(scope: string, id?: string) {
  return transaction(store => store.delete(id ? [scope, id] : range(scope)), true)
}
export async function beginCache() {
  try {
    // 本机服务只允许一个会话。A successful sign-in invalidates the previous session.
    sessionStorage.removeItem(key)
    // 其他标签页的旧会话需立即卸载。Invalidate other tabs before replacing the cache.
    localStorage.setItem('homememo.login', crypto.randomUUID())
    await transaction(store => store.clear(), true)
    sessionStorage.setItem(key, JSON.stringify({ scope: crypto.randomUUID(), expires: Date.now() + lifetime }))
    if ('serviceWorker' in navigator) void navigator.serviceWorker.register('/offline.js').catch(() => {})
  } catch { /* 收藏失败不能阻止登录。Sign-in works even when storage is unavailable. */ }
}
export async function clearSession() {
  try {
    const value = JSON.parse(sessionStorage.getItem(key) || 'null')
    sessionStorage.removeItem(key)
    if (value?.scope) await remove(value.scope)
  } catch { /* 无本地访问权限。Storage is blocked. */ }
}
export async function save(item: Item) {
  const { usage, quota } = await navigator.storage?.estimate?.() ?? {}
  if (quota !== undefined && usage !== undefined && quota - usage < item.data.size) throw new DOMException('', 'QuotaExceededError')
  if (current()?.scope !== item.scope) throw Error('locked')
  await transaction(store => store.put(item), true)
  if (current()?.scope !== item.scope) {
    await remove(item.scope)
    throw Error('locked')
  }
}
