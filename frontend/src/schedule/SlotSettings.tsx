import { useState, type FormEvent } from 'react'
import type { Slot } from './api'

const maxSlots = 20
const timePattern = '([01][0-9]|2[0-3]):[0-5][0-9]'

export default function SlotSettings({ slots, busy, submit }: { slots: Slot[]; busy: boolean; submit: (slots: Slot[]) => void }) {
  const [items, setItems] = useState(slots)
  const [error, setError] = useState('')

  function update(index: number, field: 'startsAt' | 'endsAt', value: string) {
    setItems(previous => previous.map((slot, i) => i === index ? { ...slot, [field]: value } : slot))
    setError('')
  }

  function submitForm(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (items.some((slot, index) => slot.startsAt >= slot.endsAt || index > 0 && slot.startsAt < items[index - 1].endsAt)) {
      setError('Пары должны идти по порядку, без пересечений.')
      return
    }
    submit(items)
  }

  return <form className="schedule-form" onSubmit={submitForm}>
    <fieldset disabled={busy}>
      <p className="schedule-muted">Сетка используется для новых и перенесенных занятий. Существующее расписание сохраняет время и номер пары.</p>
      <div className="schedule-slots">
        <div className="schedule-slots-heading"><span>Пара</span><span>Начало</span><span>Окончание</span></div>
        {items.map((slot, index) => <div className="schedule-slot-row" key={slot.number}>
          <strong>{slot.number}</strong>
          <input aria-label={slot.number + ' пара, начало'} value={slot.startsAt} inputMode="numeric" pattern={timePattern} placeholder="ЧЧ:ММ" required
            onChange={event => update(index, 'startsAt', event.target.value)} />
          <input aria-label={slot.number + ' пара, окончание'} value={slot.endsAt} inputMode="numeric" pattern={timePattern} placeholder="ЧЧ:ММ" required
            onChange={event => update(index, 'endsAt', event.target.value)} />
        </div>)}
      </div>
      <div className="schedule-actions">
        <button type="button" className="schedule-button" disabled={items.length >= maxSlots} onClick={() => setItems(previous => [...previous, { number: previous.length + 1, startsAt: '', endsAt: '' }])}>Добавить пару</button>
        <button type="button" className="schedule-button" disabled={items.length <= 1} onClick={() => setItems(previous => previous.slice(0, -1))}>Удалить последнюю</button>
      </div>
      {error && <p className="schedule-error" role="alert">{error}</p>}
      <button className="schedule-button schedule-primary">{busy ? 'Сохраняем…' : 'Сохранить сетку'}</button>
    </fieldset>
  </form>
}
