// 共享日期选择器，模糊日期保留原文。Keep historical dates verbatim without inventing precision.
import { useState } from 'react'
import type { translate } from './i18n'

type Props = {
  field: string
  label: string
  initial?: string
  hint?: string
  t: (key: Parameters<typeof translate>[1]) => string
  onChange?: (value: string) => void
}

function precise(value: string) {
  return /^\d{4}-\d{2}-\d{2}$/.test(value)
}

export function ArchiveDate({ field, label, initial = '', hint, t, onChange }: Props) {
  const [text, setText] = useState(!!initial && !precise(initial))
  const [draft, setDraft] = useState(initial)
  const value = onChange ? initial : draft
  function change(next: string) {
    if (onChange) onChange(next)
    else setDraft(next)
  }
  return <div className="grid min-w-0 content-start gap-1">
    <label>{label}
      <input name={field} type={text ? 'text' : 'date'} max={text ? undefined : '9999-12-31'}
        value={value} onChange={event => change(event.target.value)} aria-describedby={hint} />
    </label>
    <button type="button" className="justify-self-start text-sm text-(--accent)"
      disabled={text && !!value && !precise(value)} onClick={() => setText(!text)}>
      {t(text ? 'exactDate' : 'flexibleDate')}
    </button>
  </div>
}
