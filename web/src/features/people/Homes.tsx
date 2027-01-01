// 曾居地、房屋照片与地址。Residence history, photos and addresses.

import { useState } from 'react'
import type { translate } from '../../shared/i18n'
import { Preview, Viewer, type PhotoAccess } from '../media/Photos'
import type { StoryAccess } from '../stories/Stories'
import { usePhotoChoices } from '../media/usePhotoChoices'

/** 一个居住时期，地址和照片无权查看时省略。 */
export type Home = { id: string, name: string, period: string, address?: string, photo?: string }
type Props = {
  access: PhotoAccess, lock(): void, token: string,
  t: (key: Parameters<typeof translate>[1]) => string, homes?: Home[] | undefined
}

const validID = (id: unknown) => typeof id === 'string' && /^[a-f0-9-]{36}$/.test(id)

/** 显示或申请预览前检查后端数据。 */
export function validHomes(value: unknown): value is Home[] {
  return Array.isArray(value) && value.every(h => h && validID(h.id) && typeof h.name === 'string'
    && typeof h.period === 'string' && (h.address === undefined || typeof h.address === 'string')
    && (h.photo === undefined || validID(h.photo)))
}

/** 未获准的照片不会触发缩略图请求。 */
export function Homes({ homes = [], ...props }: Props) {
  const { t } = props
  const [view, show] = useState<{ id: string, name: string }>()
  return <section className="homes">
    <h3>{t('homes')}</h3>
    {!homes.length && <small>{t('emptyHomes')}</small>}
    {homes.map(h => {
      const photo = h.photo && { id: h.photo, name: h.name }
      return <div className="home-entry" key={h.id}>
        <div>
          <small>{h.period || t('unknown')}</small>
          <strong>{h.name}</strong>
          {h.address && <details><summary>{t('exactAddress')}</summary>{h.address}</details>}
        </div>
        {photo && <Preview key={photo.id} {...props} photo={photo} open={() => show(photo)} />}
      </div>
    })}
    {view && <Viewer {...props} photo={view} close={() => show(undefined)} />}
  </section>
}

/** 临时行与持久化编号分离，添加、移除和换图随人物一起保存。 */
export function HomeEditor({ homes, change, access, token, t, lock }: Props & {
  homes: Home[], change(next: Home[]): void, access: PhotoAccess & StoryAccess
}) {
  const { choices, status, choose } = usePhotoChoices(access, token, lock)
  function update(index: number, patch: Partial<Home>) {
    change(homes.map((h, i) => i === index ? { ...h, ...patch } : h))
  }
  return <section className="home-editor">
    <h3>{t('homes')}</h3>
    <small>{t('homeHelp')}</small>
    {homes.map((h, index) => <div key={h.id || index} className="home-fields">
      <label>{t('homeName')}<input required maxLength={240} value={h.name} onChange={e => update(index, { name: e.target.value })} /></label>
      <label>{t('homePeriod')}<input placeholder="1980-1990" maxLength={120} value={h.period} onChange={e => update(index, { period: e.target.value })} /></label>
      <label>{t('exactAddress')}<input maxLength={500} value={h.address ?? ''} onChange={e => update(index, { address: e.target.value })} /></label>
      {choices && <label>{t('homePhoto')}<select value={h.photo ?? ''} onChange={e => update(index, { photo: e.target.value })}>
        <option value="">{t('noHomePhoto')}</option>
        {choices.map(m => <option value={m.id} key={m.id}>{m.name} · {m.id.slice(0, 8)}</option>)}
      </select></label>}
      {h.photo && <small>{t('homePhoto')} · {h.photo.slice(0, 8)}</small>}
      <button type="button" onClick={() => change(homes.filter((_, i) => i !== index))}>{t('removeHome')}</button>
    </div>)}
    <div className="actions flex flex-wrap items-center justify-end gap-3">
      <button type="button" className="outline" onClick={() => change([...homes, { id: '', name: '', period: '' }])}>{t('addHome')}</button>
      {!!homes.length && !choices && <button type="button" disabled={status === 'working'} onClick={choose}>
        {t(status === 'working' ? 'working' : status === 'failed' ? 'retry' : 'pickHomePhoto')}
      </button>}
    </div>
    {status === 'failed' && <p role="alert">{t('unavailable')}</p>}
    {choices?.length === 0 && <small>{t('emptyPhotos')}</small>}
  </section>
}
