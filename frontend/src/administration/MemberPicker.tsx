import { useEffect, useState } from 'react'
import { ApiError } from '../account'
import { adminApi, type MemberSearchScope, type MemberSummary } from './api'
import './member-picker.css'

const searchDelayMs = 180
const maxMemberQueryLength = 600

interface Props {
  institutionId: number
  scope: MemberSearchScope
  disciplineId?: number
  label: string
  selected?: MemberSummary | null
  disabled?: boolean
  onChange: (member: MemberSummary | null) => void
  onAccessChange: (status: 401 | 403) => void
}

export function MemberIdentity({ member }: { member: MemberSummary }) {
  return <span className="member-identity">
    <strong>{member.name || member.email || 'Участник №' + member.id}</strong>
    {member.name && member.email && <small>{member.email}</small>}
  </span>
}

export default function MemberPicker({ institutionId, scope, disciplineId, label, selected, disabled, onChange, onAccessChange }: Props) {
  const [query, setQuery] = useState('')
  const [items, setItems] = useState<MemberSummary[] | null>(null)
  const [error, setError] = useState('')
  const [retry, setRetry] = useState(0)

  useEffect(() => {
    if (selected) return
    const text = query.trim()
    setItems(null)
    setError('')
    if (!text || disabled) return
    const controller = new AbortController()
    const timer = window.setTimeout(async () => {
      try {
        const result = await adminApi(institutionId, controller.signal).searchMembers(text, scope, disciplineId)
        if (!controller.signal.aborted) setItems(result ?? [])
      } catch (failure) {
        if (controller.signal.aborted) return
        if (failure instanceof ApiError && (failure.status === 401 || failure.status === 403)) onAccessChange(failure.status)
        else setError('Не удалось выполнить поиск.')
      }
    }, searchDelayMs)
    return () => { window.clearTimeout(timer); controller.abort() }
  }, [institutionId, scope, disciplineId, query, selected?.id, disabled, retry, onAccessChange])

  function choose(member: MemberSummary) {
    setQuery('')
    setItems(null)
    onChange(member)
  }

  return <div className="member-picker">
    <span className="member-picker-label">{label}</span>
    {selected ? <div className="member-picker-selection">
      <MemberIdentity member={selected} />
      <button type="button" className="member-picker-change" disabled={disabled} onClick={() => onChange(null)}>Изменить</button>
    </div> : <>
      <input type="search" aria-label={label} placeholder={disabled ? 'Сначала выберите дисциплину' : 'ФИО или email'}
        value={query} maxLength={maxMemberQueryLength} disabled={disabled}
        onChange={event => { setQuery(event.target.value); setItems(null); setError('') }}
        onKeyDown={event => {
          if (event.key === 'Enter' && !event.nativeEvent.isComposing) {
            event.preventDefault()
            if (items?.length === 1) choose(items[0])
          }
        }} />
      {!!query.trim() && (error ? <p role="alert" className="member-picker-status">{error} <button type="button" onClick={() => setRetry(value => value + 1)}>Повторить</button></p>
        : items === null ? <p className="member-picker-status" role="status">Поиск…</p>
        : !items.length ? <p className="member-picker-status" role="status">Пользователи не найдены.</p>
        : <ul className="member-picker-options" aria-label="Результаты поиска">
          {items.map(member => <li key={member.id}>
            <button type="button" disabled={disabled} onClick={() => choose(member)}><MemberIdentity member={member} /></button>
          </li>)}
        </ul>)}
    </>}
  </div>
}
