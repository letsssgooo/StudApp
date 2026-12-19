import { useEffect, useState } from 'react'
import { ApiError, type Institution } from '../account'
import { readCatalog } from './api'

interface Props {
  label: string
  placeholder: string
  emptyHint?: string
  path: string
  selected: Institution[]
  multiple?: boolean
  disabled: boolean
  onChange: (selection: Institution[]) => void
  onUnauthorized: () => void
}

const searchDelayMs = 180

export default function CatalogPicker({ label, placeholder, emptyHint, path, selected, multiple = false, disabled, onChange, onUnauthorized }: Props) {
  const [query, setQuery] = useState('')
  const [items, setItems] = useState<Institution[]>()
  const [error, setError] = useState('')
  const [retry, setRetry] = useState(0)
  const showSearch = multiple || selected.length === 0

  useEffect(() => {
    if (!showSearch) return
    const controller = new AbortController()
    setItems(undefined)
    setError('')
    const timer = window.setTimeout(() => {
      void readCatalog(path, query, controller.signal).then(result => {
        if (!controller.signal.aborted) setItems(result)
      }).catch(failure => {
        if (controller.signal.aborted) return
        if (failure instanceof ApiError && failure.status === 401) onUnauthorized()
        else setError('Не удалось загрузить список. Попробуйте еще раз.')
      })
    }, searchDelayMs)
    return () => { window.clearTimeout(timer); controller.abort() }
  }, [path, query, retry, showSearch, onUnauthorized])

  const matches = items?.filter(item => !selected.some(value => value.id === item.id))

  function choose(item: Institution) {
    onChange(multiple ? [...selected, item] : [item])
    setQuery('')
  }

  return <div className="registration-picker">
    <div className="registration-label">{label}</div>
    {selected.length > 0 && <ul className="registration-selection" aria-label={'Выбрано: ' + label}>
      {selected.map(item => <li key={item.id}>
        <span>{item.name}</span>
        <button type="button" disabled={disabled} onClick={() => onChange(selected.filter(value => value.id !== item.id))}
          aria-label={(multiple ? 'Убрать ' : 'Изменить ') + item.name}>{multiple ? '×' : 'Изменить'}</button>
      </li>)}
    </ul>}
    {showSearch && <>
      <input aria-label={'Поиск: ' + label} type="search" value={query} placeholder={placeholder} maxLength={100} disabled={disabled}
        onChange={event => { setQuery(event.target.value); setItems(undefined); setError('') }}
        onKeyDown={event => {
          if (event.key === 'Enter' && !event.nativeEvent.isComposing) {
            event.preventDefault()
            if (matches?.length === 1) choose(matches[0])
          }
        }} />
      {error ? <div className="registration-catalog-status" role="alert">{error} <button type="button" onClick={() => setRetry(value => value + 1)}>Повторить</button></div>
        : !items ? <p className="registration-catalog-status" role="status">Загрузка…</p>
        : !matches?.length ? <p className="registration-catalog-status" role="status">{items.length ? 'Все найденные варианты выбраны.' : query.trim() ? 'По вашему запросу ничего не найдено.' : 'Нет доступных вариантов.'} {!items.length && emptyHint}</p>
        : <ul className="registration-catalog-options" aria-label={label}>
          {matches.map(item => <li key={item.id}>
            <button type="button" disabled={disabled} onClick={() => choose(item)}>{item.name}</button>
          </li>)}
        </ul>}
    </>}
  </div>
}
