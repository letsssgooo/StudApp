import { useState, type FormEvent } from 'react'
import type { Assignment, Material, ResourceInput } from './api'

type Kind = 'materials' | 'assignments'

function localDateTime(value?: string) {
  if (!value) return ''
  const date = new Date(value)
  const local = new Date(date.getTime() - date.getTimezoneOffset() * 60_000)
  return local.toISOString().slice(0, 16)
}

export default function ResourcesEditor({ kind, materials, assignments, busy, save, remove }: {
  kind: Kind
  materials: Material[]
  assignments: Assignment[]
  busy: boolean
  save: (id: number | null, input: ResourceInput) => void
  remove: (id: number) => void
}) {
  const isMaterial = kind === 'materials'
  const items = isMaterial ? materials : assignments
  const [selected, setSelected] = useState<Material | Assignment | null>(null)
  const title = isMaterial ? 'Материалы занятия' : 'Задания занятия'

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const data = new FormData(event.currentTarget)
    const dueLocal = String(data.get('dueAt') ?? '')
    const input: ResourceInput = {
      title: String(data.get('title') ?? ''),
      description: String(data.get('description') ?? ''),
      url: String(data.get('url') ?? ''),
      ...(isMaterial || !dueLocal ? {} : { dueAt: new Date(dueLocal).toISOString() }),
    }
    save(selected?.id ?? null, input)
  }

  return <section className="schedule-resource-editor" aria-label={title}>
    <h3>{title}</h3>
    {items.length > 0 ? <ul className="schedule-resource-list">
      {items.map(item => <li key={item.id}>
        <div><strong>{item.title}</strong>{!isMaterial && (item as Assignment).dueAt &&
          <small>Срок: {new Date((item as Assignment).dueAt!).toLocaleString('ru-RU', { dateStyle: 'short', timeStyle: 'short' })}</small>}</div>
        <div className="schedule-resource-actions">
          <button type="button" className="schedule-button" disabled={busy} onClick={() => setSelected(item)}>Изменить</button>
          <button type="button" className="schedule-button schedule-danger" disabled={busy} onClick={() => remove(item.id)}>Удалить</button>
        </div>
      </li>)}
    </ul> : <p className="schedule-muted">Пока ничего не добавлено.</p>}
    <form className="schedule-form" key={selected?.id ?? 'new'} onSubmit={submit}>
      <h4>{selected ? 'Редактировать запись' : 'Добавить запись'}</h4>
      <label>Название<input name="title" required maxLength={200} defaultValue={selected?.title ?? ''} /></label>
      <label>Описание<textarea name="description" maxLength={isMaterial ? 2000 : 4000} defaultValue={selected?.description ?? ''} /></label>
      <label>{isMaterial ? 'Ссылка на материал' : 'Ссылка'}<input name="url" type="url" required={isMaterial}
        placeholder="https://…" maxLength={2048} defaultValue={selected?.url ?? ''} /></label>
      {!isMaterial && <label>Срок сдачи<input name="dueAt" type="datetime-local" defaultValue={localDateTime((selected as Assignment | null)?.dueAt)} /></label>}
      <div className="schedule-actions">
        {selected && <button type="button" className="schedule-button" disabled={busy} onClick={() => setSelected(null)}>Отмена редактирования</button>}
        <button className="schedule-button schedule-primary" disabled={busy}>{busy ? 'Сохраняем…' : selected ? 'Сохранить' : 'Добавить'}</button>
      </div>
    </form>
  </section>
}
