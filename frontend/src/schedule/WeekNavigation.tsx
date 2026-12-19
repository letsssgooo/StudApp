import { useEffect, useRef, useState } from 'react'
import { addDays, formatWeek, localDateTime, weekOf } from './dates'

const weekdays = ['Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб', 'Вс']
const monthFormatter = new Intl.DateTimeFormat('ru-RU', { month: 'long', year: 'numeric', timeZone: 'UTC' })

function monthOf(date: string) {
  return date.slice(0, 7) + '-01'
}

function shiftMonth(date: string, delta: number) {
  const month = new Date(monthOf(date) + 'T00:00:00Z')
  month.setUTCMonth(month.getUTCMonth() + delta)
  return month.toISOString().slice(0, 10)
}

function monthLabel(date: string) {
  const name = monthFormatter.format(new Date(date + 'T00:00:00Z')).replace(/ г\.$/, '')
  return name[0].toUpperCase() + name.slice(1)
}

function monthWeeks(month: string) {
  const weeks: string[] = []
  const end = shiftMonth(month, 1)
  for (let week = weekOf(month); week < end; week = addDays(week, 7)) weeks.push(week)
  return weeks
}

function Chevron({ next = false }: { next?: boolean }) {
  return <svg viewBox="0 0 24 24" aria-hidden="true"><path d={next ? 'm9 6 6 6-6 6' : 'm15 6-6 6 6 6'} /></svg>
}

export default function WeekNavigation({ week, timeZone, today, onSelect }: {
  week?: string; timeZone?: string; today: string; onSelect: (date: string | null) => void
}) {
  const [open, setOpen] = useState(false)
  const [month, setMonth] = useState('')
  const container = useRef<HTMLDivElement>(null)
  const button = useRef<HTMLButtonElement>(null)

  useEffect(() => {
    if (!open) return
    function outside(event: PointerEvent) {
      if (!container.current?.contains(event.target as Node)) setOpen(false)
    }
    document.addEventListener('pointerdown', outside)
    return () => document.removeEventListener('pointerdown', outside)
  }, [open])

  function choose(date: string | null) {
    onSelect(date)
    setOpen(false)
    if (open) button.current?.focus({ preventScroll: true })
  }

  function toggle() {
    if (!open) setMonth(monthOf(week ?? (timeZone ? localDateTime(Date.now(), timeZone).slice(0, 10) : today)))
    setOpen(!open)
  }

  return <nav className="schedule-week-nav" aria-label="Недели расписания">
    <div className="schedule-week-controls">
      <button type="button" className="schedule-icon-button" aria-label="Предыдущая неделя" disabled={!week}
        onClick={() => week && choose(addDays(week, -7))}><Chevron /></button>
      <div className="schedule-week-label" aria-live="polite">
        {week ? <time dateTime={week}>{formatWeek(week)}</time> : <span>Неделя</span>}
      </div>
      <button type="button" className="schedule-icon-button" aria-label="Следующая неделя" disabled={!week}
        onClick={() => week && choose(addDays(week, 7))}><Chevron next /></button>
    </div>
    <div className="schedule-calendar" ref={container} onKeyDown={event => {
      if (event.key === 'Escape' && open) {
        event.preventDefault()
        setOpen(false)
        button.current?.focus()
      }
    }}>
      <button type="button" ref={button} className="schedule-icon-button" aria-label="Выбрать неделю в календаре"
        aria-expanded={open} aria-controls="schedule-calendar-picker" disabled={!week} onClick={toggle}>
        <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3" y="5" width="18" height="16" rx="2" /><path d="M16 3v4M8 3v4M3 10h18" /></svg>
      </button>
      {open && <section id="schedule-calendar-picker" className="schedule-calendar-picker" aria-label="Календарь выбора недели">
        <header className="schedule-calendar-header">
          <button type="button" className="schedule-icon-button" aria-label="Предыдущий месяц" onClick={() => setMonth(value => shiftMonth(value, -1))}><Chevron /></button>
          <strong aria-live="polite">{monthLabel(month)}</strong>
          <button type="button" className="schedule-icon-button" aria-label="Следующий месяц" onClick={() => setMonth(value => shiftMonth(value, 1))}><Chevron next /></button>
        </header>
        <div className="schedule-calendar-weekdays" aria-hidden="true">{weekdays.map(day => <span key={day}>{day}</span>)}</div>
        {monthWeeks(month).map(start => <button key={start} type="button" className="schedule-calendar-row" aria-label={formatWeek(start)}
          aria-pressed={week === start} onClick={() => choose(start)}>
          {weekdays.map((_, index) => {
            const date = addDays(start, index)
            return <span key={date} className={date === today ? 'schedule-calendar-today' : monthOf(date) !== month ? 'schedule-calendar-outside' : undefined}>
              {Number(date.slice(8))}
            </span>
          })}
        </button>)}
        <button type="button" className="schedule-calendar-return" onClick={() => choose(null)}>Вернуться к текущей неделе</button>
      </section>}
    </div>
  </nav>
}
