import type { Access } from './AccessPanel'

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
    BranchLinks: t => post('branches', t),
    AssignBranch: (t, root, from, to, confirmed) => post('branches/assign', t, { root, from, to, confirmed }),
    BranchDates: (t, root, id, revision, start, end) => post('branches/dates', t, { root, id, revision, start, end }),
    Create: unavailable, ImportPhoto: unavailable, ImportRecording: unavailable, ImportVideo: unavailable,
    CreateBackupKey: unavailable, ExportBackup: unavailable, CheckBackup: unavailable,
    RestoreBackup: unavailable, ExportReader: unavailable,
  }
}
