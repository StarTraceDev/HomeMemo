// 本地服务请求与会话令牌。Loopback requests and session tokens.

import type { Access } from '../features/access/AccessPanel'

const bootstrap = document.querySelector<HTMLMetaElement>('meta[name="homememo-api"]')?.content

/** 仅由主动启用服务的本机页面选择 HTTP 入口。 */
export const hosted = Boolean(bootstrap) && !window.go && !window.wails

async function post<T>(path: string, csrf: string, body: unknown = {}): Promise<T> {
  const response = await fetch('/api/v1/' + path, {
    method: 'POST', mode: 'same-origin', credentials: 'same-origin', redirect: 'error',
    headers: { 'Content-Type': 'application/json', 'X-HomeMemo-CSRF': csrf },
    body: JSON.stringify(body),
  })
  return response.json()
}

const unavailable = async () => ({ code: 'unavailable' })

/** 会话凭据由 HttpOnly Cookie 传递，界面只持有当前标签页的防伪令牌。 */
export function httpAccess(): Access {
  let current = ''
  async function login(password: string, login?: string) {
    const r = await post<{ code: string, token?: string }>('login', bootstrap ?? '', { login, password })
    current = r.token ?? ''
    return r
  }
  return {
    Begin: async () => ({ code: 'locked' }),
    Recovery: (t, action, value) => post('recovery', t, { action, value }),
    Recover: (code, password, repeat) => post('recover', bootstrap ?? '', { code, password, repeat }),
    Unlock: password => login(password),
    UnlockMember: (name, password) => login(password, name),
    Lock: () => post('logout', current),
    Archive: t => post('archive', t),
    People: t => post('people', t),
    SavePerson: (t, p) => post('people/save', t, p),
    Relationships: (t, focus) => post('relationships', t, { focus }),
    SaveRelationship: (t, link) => post('relationships/save', t, { link }),
    ConfirmRelationship: (t, link, losses) => post('relationships/save', t, { link, losses }),
    Stories: t => post('stories', t),
    Trash: (t, request) => post('trash', t, request),
    SaveStory: (t, entry) => post('stories/save', t, entry),
    Timeline: (t, scope, person) => post('timeline', t, { scope, person }),
    Search: (t, query) => post('search', t, query),
    Photos: t => post('photos', t),
    PhotoPreview: (t, id, large) => post('photos/preview', t, { id, large }),
    Recordings: t => post('recordings', t),
    PlayRecording: (t, id) => post('recordings/play', t, { id }),
    Videos: t => post('videos', t),
    VideoPoster: (t, id) => post('videos/poster', t, { id }),
    PlayVideo: (t, id) => post('videos/play', t, { id }),
    RetryVideo: (t, id) => post('videos/retry', t, { id }),
    CancelVideo: (t, id) => post('videos/cancel', t, { id }),
    Shared: t => post('shared', t),
    Audiences: t => post('audiences', t),
    BindOwner: (t, id, confirmed) => post('audiences/owner', t, { id, confirmed }),
    VerifyMember: (t, id, login, password, repeat, confirmed) =>
      post('audiences/member', t, { id, login, password, repeat, confirmed }),
    PreviewAudience: (t, item) => post('audiences/preview', t, { item }),
    SaveAudience: (t, item, confirmed) => post('audiences/save', t, { item, confirmed }),
    Offers: (t, id, action, confirmed) => post('branches/offers', t, { id, action, confirmed }),
    BranchLinks: t => post('branches', t),
    AssignBranch: (t, root, from, to, confirmed) => post('branches/assign', t, { root, from, to, confirmed }),
    BranchDates: (t, root, id, revision, start, end) => post('branches/dates', t, { root, id, revision, start, end }),
    Create: unavailable, ImportPhoto: unavailable, ImportRecording: unavailable, ImportVideo: unavailable,
    CreateBackupKey: unavailable, ExportBackup: unavailable, CheckBackup: unavailable,
    RestoreBackup: unavailable, ExportReader: unavailable,
  }
}

// 重连时由服务端重新核验受众。Revalidate permissions without sending cached media back.
export async function checkPreviews(token: string, ids: string[]) {
  const allowed: string[] = []
  for (let i = 0; i < ids.length; i += 128) {
    const response = await post<{ code: string, granted?: string[] }>('offline/check', token, { ids: ids.slice(i, i + 128) })
    if (response.code === 'locked') return []
    if (response.code !== 'ok' || !Array.isArray(response.granted)) throw Error()
    allowed.push(...response.granted)
  }
  return allowed
}
