import { useEffect, useRef, useState, type FormEvent } from 'react'
import { ApiError } from '../account'
import { adminApi, type Entry } from '../administration/api'
import { instantFromLocal, localDateTime } from './dates'
import { scheduleApi, type Interval, type Lesson } from './api'

type Submit = (request: (signal: AbortSignal) => Promise<Lesson>) => void
type AccessChange = (status: 401 | 403) => void

interface DatesProps {
  starting: string
  ending: string
}

function DateTimeFields({ label, field, value }: { label: string; field: string; value: string }) {
  const [date, time] = value.split('T')
  return <fieldset className="schedule-date-pair">
    <legend>{label}</legend>
    <label>Дата<input type="date" name={field + 'Date'} defaultValue={date} required /></label>
    <label>Время<input type="text" name={field + 'Time'} inputMode="numeric" placeholder="ЧЧ:ММ"
      defaultValue={time} maxLength={5} pattern="([01][0-9]|2[0-3]):[0-5][0-9]"
      title="Введите время от 00:00 до 23:59" required onChange={event => {
        const input = event.currentTarget
        if (/^\d{3,4}$/.test(input.value)) input.value = input.value.slice(0, 2) + ':' + input.value.slice(2)
      }} /></label>
  </fieldset>
}

function Dates({ starting, ending }: DatesProps) {
  return <div className="schedule-dates">
    <DateTimeFields label="Начало" field="startsAt" value={starting} />
    <DateTimeFields label="Окончание" field="endsAt" value={ending} />
  </div>
}

function readInterval(data: FormData, timeZone: string): Interval {
  const startsAt = instantFromLocal(data.get('startsAtDate') + 'T' + data.get('startsAtTime'), timeZone)
  const endsAt = instantFromLocal(data.get('endsAtDate') + 'T' + data.get('endsAtTime'), timeZone)
  if (!startsAt || !endsAt) {
    throw new Error('В выбранном часовом поясе это время пропущено или повторяется. Укажите другой интервал.')
  }
  if (endsAt <= startsAt) throw new Error('Окончание должно быть позже начала.')
  return { startsAt, endsAt }
}

interface FormProps {
  institutionId: number
  timeZone: string
  busy: boolean
  submit: Submit
}

interface CreateProps extends FormProps {
  weekStart: string
  onAccessChange: AccessChange
}

function GroupPicker({ groups, selected, onChange }: {
  groups: Entry[]
  selected: Entry[]
  onChange: (selection: Entry[]) => void
}) {
  const [query, setQuery] = useState('')
  const input = useRef<HTMLInputElement>(null)
  const term = query.trim().toLocaleLowerCase('ru')
  const matches = term ? groups.filter(group =>
    group.name.toLocaleLowerCase('ru').includes(term) && !selected.some(item => item.id === group.id),
  ) : []

  function add(group: Entry) {
    onChange([...selected, group])
    setQuery('')
    input.current?.focus()
  }

  function remove(id: number) {
    onChange(selected.filter(group => group.id !== id))
    input.current?.focus()
  }

  return <div className="schedule-group-picker">
    <label>Поиск группы<input ref={input} type="search" value={query} placeholder="Например, А-101"
      onChange={event => setQuery(event.target.value)} onKeyDown={event => {
        if (event.key !== 'Enter' || event.nativeEvent.isComposing) return
        event.preventDefault()
        if (matches.length === 1) add(matches[0])
      }} /></label>
    {matches.length > 0 && <ul className="schedule-group-results" aria-label="Найденные группы">
      {matches.map(group => <li key={group.id}>
        <button type="button" className="schedule-button" aria-label={'Добавить группу ' + group.name}
          onClick={() => add(group)}>{group.name}<span aria-hidden="true">+</span></button>
      </li>)}
    </ul>}
    {term && !matches.length && <p className="schedule-muted" role="status">Новых групп по этому запросу нет.</p>}
    {selected.length > 0 && <ul className="schedule-selected-groups" aria-label="Выбранные группы">
      {selected.map(group => <li key={group.id}>
        <button type="button" className="schedule-button" aria-label={'Убрать группу ' + group.name}
          onClick={() => remove(group.id)}>{group.name}<span aria-hidden="true">×</span></button>
      </li>)}
    </ul>}
  </div>
}

export function CreateLesson({ institutionId, weekStart, timeZone, busy, submit, onAccessChange }: CreateProps) {
  const [choices, setChoices] = useState<{ groups: Entry[]; disciplines: Entry[] }>()
  const [selectedGroups, setSelectedGroups] = useState<Entry[]>([])
  const [lookupError, setLookupError] = useState('')
  const [localError, setLocalError] = useState('')
  const [retry, setRetry] = useState(0)

  useEffect(() => {
    const controller = new AbortController()
    const { signal } = controller
    const api = adminApi(institutionId, signal)
    setLookupError('')
    Promise.all([api.groups(), api.disciplines()]).then(([groups, disciplines]) => {
      if (!signal.aborted) setChoices({ groups, disciplines })
    }).catch(error => {
      if (signal.aborted) return
      if (error instanceof ApiError && (error.status === 401 || error.status === 403)) onAccessChange(error.status)
      else setLookupError('Не удалось загрузить группы и дисциплины.')
    })
    return () => controller.abort()
  }, [institutionId, retry, onAccessChange])

  function submitForm(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setLocalError('')
    const data = new FormData(event.currentTarget)
    const groupIds = selectedGroups.map(group => group.id)
    const disciplineId = Number(data.get('disciplineId'))
    const email = String(data.get('teacher')).trim()
    let interval: Interval
    try {
      if (!groupIds.length) throw new Error('Выберите хотя бы одну группу.')
      interval = readInterval(data, timeZone)
    } catch (error) {
      setLocalError((error as Error).message)
      return
    }

    submit(async signal => {
      let teacher
      try {
        teacher = await adminApi(institutionId, signal).lookup(email)
      } catch (error) {
        if (error instanceof ApiError && error.status === 404) throw new Error('Участник с таким email не найден в заведении.')
        throw error
      }
      if (!teacher.roles.some(role => role.name === 'teacher' && role.disciplineId === disciplineId)) {
        throw new Error('У участника нет роли преподавателя по выбранной дисциплине.')
      }
      return scheduleApi(institutionId).create({ ...interval, groupIds, disciplineId, teacherId: teacher.id }, signal)
    })
  }

  if (lookupError) return <><p className="schedule-error" role="alert">{lookupError}</p>
    <button className="schedule-button" onClick={() => setRetry(value => value + 1)}>Повторить</button></>
  if (!choices) return <p role="status">Загружаем группы и дисциплины…</p>
  if (!choices.groups.length || !choices.disciplines.length) {
    return <p>Для создания занятия в заведении нужны учебная группа и дисциплина.</p>
  }

  return <form className="schedule-form" onSubmit={submitForm}>
    <fieldset disabled={busy}>
      <label>Дисциплина<select name="disciplineId" defaultValue="" required>
        <option value="" disabled>Выберите дисциплину</option>
        {choices.disciplines.map(item => <option value={item.id} key={item.id}>{item.name}</option>)}
      </select></label>
      <label>Email преподавателя<input name="teacher" type="email" placeholder="teacher@example.ru" required /></label>
      <GroupPicker groups={choices.groups} selected={selectedGroups} onChange={setSelectedGroups} />
      <Dates starting={weekStart + 'T09:00'} ending={weekStart + 'T10:30'} />
      {localError && <p className="schedule-error" role="alert">{localError}</p>}
      <button className="schedule-button schedule-primary">{busy ? 'Сохраняем…' : 'Создать занятие'}</button>
    </fieldset>
  </form>
}

export function MoveLesson({ institutionId, lesson, timeZone, submit, busy }: FormProps & { lesson: Lesson }) {
  const [localError, setLocalError] = useState('')

  function submitForm(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setLocalError('')
    let interval: Interval
    try {
      interval = readInterval(new FormData(event.currentTarget), timeZone)
    } catch (error) {
      setLocalError((error as Error).message)
      return
    }
    submit(signal => scheduleApi(institutionId).change(lesson.id, { action: 'move', ...interval }, signal))
  }

  return <form className="schedule-form" onSubmit={submitForm}>
    <fieldset disabled={busy}>
      <Dates starting={localDateTime(lesson.startsAt, timeZone)} ending={localDateTime(lesson.endsAt, timeZone)} />
      {localError && <p className="schedule-error" role="alert">{localError}</p>}
      <button className="schedule-button schedule-primary">{busy ? 'Сохраняем…' : 'Подтвердить перенос'}</button>
    </fieldset>
  </form>
}
