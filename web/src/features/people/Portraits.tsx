// 分期肖像与照片关联。Portraits by life stage and photo references.

import { usePhotoChoices } from '../media/usePhotoChoices'
import { useState } from 'react'
import { Preview, Viewer } from '../media/Photos'
import type { ProfileAccess } from './People'
import type { translate } from '../../shared/i18n'

const stages = ['youth', 'adult', 'senior'] as const
type Stage = typeof stages[number]
/** 每个时期独立选图，未选择时不推断。 */
export type PortraitSet = Partial<Record<Stage, string>>
type Choice = { id: string, name: string }
type Props = {
  access: ProfileAccess, lock(): void, token: string,
  t: (key: Parameters<typeof translate>[1]) => string,
  value?: PortraitSet, change?(next: PortraitSet): void
}

/** 仅允许已知时期和档案里的媒体编号。 */
export function validPortraits(value: unknown): value is PortraitSet {
  return !!value && typeof value === 'object' && !Array.isArray(value)
    && Object.entries(value).every(([stage, id]) => stages.some(s => s === stage)
      && typeof id === 'string' && /^[a-f0-9-]{36}$/.test(id))
}

/** 图像始终通过会话预览接口读取，档案里不保存图片内容。 */
export function Portraits({ value = {}, change, access, token, lock, t }: Props) {
  const { choices, status, choose } = usePhotoChoices(access, token, lock)
  const [view, show] = useState<Choice>()
  const props = { access, token, lock, t }

  return <section className="portraits" aria-label={t('portraits')}>
    <h3>{t('portraits')}</h3>
    {change && <>
      <small>{t('portraitPrivacy')}</small>
      {!choices && <button className="outline" type="button" disabled={status === 'working'} onClick={choose}>
        {t(status === 'working' ? 'working' : status === 'failed' ? 'retry' : 'choosePortrait')}
      </button>}
      {status === 'failed' && <p role="alert">{t('unavailable')}</p>}
      {choices?.length === 0 && <p>{t('emptyPhotos')}</p>}
    </>}
    <div className="portrait-grid my-3.5 grid gap-3">
      {stages.map(stage => {
        const id = value[stage]
        const photo = id && { id, name: t(stage) }
        return <div key={stage}>
          <strong>{t(stage)}</strong>
          {photo ? <Preview key={id} {...props} photo={photo} open={() => show(photo)} />
            : <small className="portrait-empty">{t('noPortrait')}</small>}
          {change && choices && <select aria-label={t(stage)} value={id ?? ''} onChange={event => {
            const next = { ...value }
            if (event.target.value) next[stage] = event.target.value
            else delete next[stage]
            change(next)
          }}>
            <option value="">{t('noPortrait')}</option>
            {id && !choices.some(item => item.id === id) && <option value={id}>{id.slice(0, 8)}</option>}
            {choices.map(item => <option key={item.id} value={item.id}>{item.name} · {item.id.slice(0, 8)}</option>)}
          </select>}
        </div>
      })}
    </div>
    {view && <Viewer {...props} photo={view} close={() => show(undefined)} />}
  </section>
}
