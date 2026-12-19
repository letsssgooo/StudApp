import { useRef, useState } from 'react'
import type { Ref } from './api'

interface Props {
  groups?: Ref[]
  selected: number | null
  failed: boolean
  onSelect: (id: number | null) => void
  onRetry: () => void
}

export default function GroupFilter({ groups, selected, failed, onSelect, onRetry }: Props) {
  const [query, setQuery] = useState('')
  const disclosure = useRef<HTMLDetailsElement>(null)
  const summary = useRef<HTMLElement>(null)
  const search = useRef<HTMLInputElement>(null)
  const term = query.trim().toLocaleLowerCase('ru')
  const matches = groups?.filter(group => group.name.toLocaleLowerCase('ru').includes(term)) ?? []
  const selectedName = groups?.find(group => group.id === selected)?.name

  function close() {
    if (disclosure.current) disclosure.current.open = false
    summary.current?.focus({ preventScroll: true })
  }

  function choose(id: number | null) {
    onSelect(id)
    close()
  }

  return <details className="schedule-group-filter" ref={disclosure} onToggle={event => {
    if (event.currentTarget.open) {
      setQuery('')
      // Первый кадр запускает смену видимости содержимого. Фокус доступен со следующего.
      requestAnimationFrame(() => requestAnimationFrame(() => {
        if (disclosure.current?.open) search.current?.focus({ preventScroll: true })
      }))
    }
  }} onKeyDown={event => {
    if (event.key === 'Escape' && disclosure.current?.open) {
      event.preventDefault()
      close()
    }
  }}>
    <summary className="schedule-button" ref={summary}>
      <span>Группа</span>
      <strong>{selectedName ?? (selected === null ? 'Все группы' : 'Выбранная группа')}</strong>
    </summary>
    <div className="schedule-filter-options">
      <label>Поиск группы<input ref={search} type="search" value={query} placeholder="Например, ПМИ249"
        onChange={event => setQuery(event.target.value)} onKeyDown={event => {
          if (event.key !== 'Enter' || event.nativeEvent.isComposing || matches.length !== 1) return
          event.preventDefault()
          choose(matches[0].id)
        }} /></label>
      <button type="button" className="schedule-button schedule-filter-choice"
        aria-pressed={selected === null} onClick={() => choose(null)}>Все группы</button>
      {failed ? <><p role="alert">Не удалось загрузить группы.</p>
        <button type="button" className="schedule-button" onClick={onRetry}>Повторить</button></>
        : !groups ? <p role="status">Загружаем группы…</p>
        : !matches.length ? <p role="status">{term ? 'Группы по этому запросу не найдены.' : 'В заведении пока нет групп.'}</p>
        : <ul aria-label="Группы для фильтра">
          {matches.map(group => <li key={group.id}>
            <button type="button" className="schedule-button schedule-filter-choice"
              aria-pressed={selected === group.id} onClick={() => choose(group.id)}>{group.name}</button>
          </li>)}
        </ul>}
    </div>
  </details>
}
