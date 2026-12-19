import { useEffect, useRef, useState, type FormEvent } from 'react'
import { ApiError } from '../account'
import { adminApi, type Entry, type MemberSummary } from '../administration/api'
import MemberPicker from '../administration/MemberPicker'
import { instantFromLocal, localDateTime } from './dates'
import { lessonTypes, scheduleApi, type Interval, type Lesson, type LessonInfo, type Slot } from './api'

type Submit = (request: (signal: AbortSignal) => Promise<Lesson>) => void
type AccessChange = (status: 401 | 403) => void

interface DatesProps {
  starting: string
  ending: string
  slots: Slot[]
}

function DateTimeFields({ label, field, date, time, onDate, onTime }: {
  label: string; field: string; date: string; time: string; onDate: (value: string) => void; onTime: (value: string) => void
}) {
  return <fieldset className="schedule-date-pair">
    <legend>{label}</legend>
    <label>Дата<input type="date" name={field + 'Date'} value={date} onChange={event => onDate(event.target.value)} required /></label>
    <label>Время<input type="text" name={field + 'Time'} inputMode="numeric" placeholder="ЧЧ:ММ"
      value={time} maxLength={5} pattern="([01][0-9]|2[0-3]):[0-5][0-9]"
      title="Введите время от 00:00 до 23:59" required onChange={event => {
        const value = event.currentTarget.value
        onTime(/^\d{3,4}$/.test(value) ? value.slice(0, 2) + ':' + value.slice(2) : value)
      }} /></label>
  </fieldset>
}

function Dates({ starting, ending, slots }: DatesProps) {
  const [startDate, setStartDate] = useState(starting.slice(0, 10))
  const [startTime, setStartTime] = useState(starting.slice(11))
  const [endDate, setEndDate] = useState(ending.slice(0, 10))
  const [endTime, setEndTime] = useState(ending.slice(11))
  const selected = startDate === endDate ? slots.find(slot => slot.startsAt === startTime && slot.endsAt === endTime) : undefined

  function chooseSlot(value: string) {
    const slot = slots.find(slot => String(slot.number) === value)
    if (slot) {
      setStartTime(slot.startsAt)
      setEndTime(slot.endsAt)
      setEndDate(startDate)
    } else {
      setStartTime('')
      setEndTime('')
    }
  }

  return <>
    <label>Номер пары<select value={selected ? String(selected.number) : ''} onChange={event => chooseSlot(event.target.value)}>
      <option value="">Время вручную</option>
      {slots.map(slot => <option value={slot.number} key={slot.number}>{slot.number} пара · {slot.startsAt} - {slot.endsAt}</option>)}
    </select></label>
    <div className="schedule-dates">
      <DateTimeFields label="Начало" field="startsAt" date={startDate} time={startTime}
        onDate={date => { setStartDate(date); if (selected) setEndDate(date) }} onTime={setStartTime} />
      <DateTimeFields label="Окончание" field="endsAt" date={endDate} time={endTime} onDate={setEndDate} onTime={setEndTime} />
    </div>
  </>
}

function InfoFields({ lesson, teacherEdit = false }: { lesson?: LessonInfo; teacherEdit?: boolean }) {
  const [format, setFormat] = useState<LessonInfo['format']>(teacherEdit && lesson?.format === 'unspecified' ? 'unspecified' : lesson?.format === 'online' ? 'online' : 'offline')
  const formalType = lesson?.type === 'credit' || lesson?.type === 'exam'
  return <>
    {(!teacherEdit || !formalType) && <label>Тип занятия<select name="type"
      defaultValue={teacherEdit ? lesson?.type : lesson?.type && lesson.type !== 'unspecified' ? lesson.type : 'lecture'}>
      {teacherEdit && lesson?.type === 'unspecified' && <option value="unspecified">Не указан</option>}
      {Object.entries(lessonTypes).filter(([value]) => !teacherEdit || (value !== 'credit' && value !== 'exam'))
        .map(([value, name]) => <option value={value} key={value}>{name}</option>)}
    </select></label>}
    <label>Тема занятия<input name="topic" maxLength={200} defaultValue={lesson?.topic} placeholder="Например, графы и деревья" /></label>
    <label>Формат занятия<select name="format" value={format} onChange={event => setFormat(event.target.value as LessonInfo['format'])}>
      {teacherEdit && lesson?.format === 'unspecified' && <option value="unspecified">Не указан</option>}
      <option value="offline">Очный</option><option value="online">Онлайн</option>
    </select></label>
    {format === 'offline' && <>
      <label>Аудитория<input name="room" required maxLength={100} defaultValue={lesson?.room} placeholder="305" /></label>
      <label>Адрес здания<input name="address" required maxLength={300} defaultValue={lesson?.address} placeholder="Улица, дом" /></label>
    </>}
    {format === 'online' && <label>Ссылка на онлайн-занятие<input name="meetingUrl" type="url" maxLength={2048} defaultValue={lesson?.meetingUrl} placeholder="https://…" /></label>}
    <label>Дополнительная информация<textarea name="description" rows={3} maxLength={2000} defaultValue={lesson?.description} /></label>
  </>
}

function readInfo(data: FormData): LessonInfo {
  const value = (name: string) => String(data.get(name) ?? '').trim()
  return {
    type: value('type') as LessonInfo['type'], format: value('format') as LessonInfo['format'],
    topic: value('topic'), room: value('room'), address: value('address'),
    meetingUrl: value('meetingUrl'), description: value('description'),
  }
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
  slots: Slot[]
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
    <label>Поиск группы<input ref={input} type="search" value={query} placeholder="Например, ПМИ249"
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

export function CreateLesson({ institutionId, weekStart, timeZone, busy, submit, onAccessChange, slots }: CreateProps) {
  const [choices, setChoices] = useState<{ groups: Entry[]; disciplines: Entry[] }>()
  const [selectedGroups, setSelectedGroups] = useState<Entry[]>([])
  const [disciplineId, setDisciplineId] = useState(0)
  const [teacher, setTeacher] = useState<MemberSummary | null>(null)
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
    let interval: Interval
    try {
      if (!disciplineId || !teacher) throw new Error('Выберите дисциплину и преподавателя.')
      if (!groupIds.length) throw new Error('Выберите хотя бы одну группу.')
      interval = readInterval(data, timeZone)
    } catch (error) {
      setLocalError((error as Error).message)
      return
    }

    if (!teacher) return
    submit(signal => scheduleApi(institutionId).create({ ...interval, ...readInfo(data), groupIds, disciplineId, teacherId: teacher.id,
      ...(data.has('repeatWeekly') ? { repeatWeekly: true } : {}) }, signal))

  }

  if (lookupError) return <><p className="schedule-error" role="alert">{lookupError}</p>
    <button className="schedule-button" onClick={() => setRetry(value => value + 1)}>Повторить</button></>
  if (!choices) return <p role="status">Загружаем группы и дисциплины…</p>
  if (!choices.groups.length || !choices.disciplines.length) {
    return <p>Для создания занятия в заведении нужны учебная группа и дисциплина.</p>
  }

  return <form className="schedule-form" onSubmit={submitForm}>
    <fieldset disabled={busy}>
      <label>Дисциплина<select name="disciplineId" value={disciplineId || ""} onChange={event => {setDisciplineId(Number(event.target.value));setTeacher(null)}} required>
        <option value="" disabled>Выберите дисциплину</option>
        {choices.disciplines.map(item => <option value={item.id} key={item.id}>{item.name}</option>)}
      </select></label>
      <MemberPicker key={disciplineId} institutionId={institutionId} scope="teachers" disciplineId={disciplineId}
        label="Поиск преподавателя" selected={teacher} onChange={setTeacher} disabled={busy || !disciplineId} onAccessChange={onAccessChange} />
      <GroupPicker groups={choices.groups} selected={selectedGroups} onChange={setSelectedGroups} />
      <Dates starting={weekStart + 'T09:00'} ending={weekStart + 'T10:30'} slots={slots} />
      <InfoFields />
      <label className="schedule-repeat-option"><input type="checkbox" name="repeatWeekly" /> Повторять каждую неделю</label>
      {localError && <p className="schedule-error" role="alert">{localError}</p>}
      <button className="schedule-button schedule-primary">{busy ? 'Сохраняем…' : 'Создать занятие'}</button>
    </fieldset>
  </form>
}

export function MoveLesson({ institutionId, lesson, timeZone, submit, busy, slots }: FormProps & { lesson: Lesson }) {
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
      <Dates starting={localDateTime(lesson.startsAt, timeZone)} ending={localDateTime(lesson.endsAt, timeZone)} slots={slots} />
      {localError && <p className="schedule-error" role="alert">{localError}</p>}
      <button className="schedule-button schedule-primary">{busy ? 'Сохраняем…' : 'Подтвердить перенос'}</button>
    </fieldset>
  </form>
}

export function EditLesson({ institutionId, lesson, submit, busy, teacherEdit = false }: {
  institutionId: number; lesson: Lesson; submit: Submit; busy: boolean; teacherEdit?: boolean
}) {
  function submitForm(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const data = new FormData(event.currentTarget)
    const info = readInfo(data)
    if (teacherEdit && !info.type) info.type = lesson.type
    const scope = lesson.seriesId ? (data.get('scope') === 'series' ? 'series' : 'occurrence') : undefined
    submit(signal => scheduleApi(institutionId).change(lesson.id, { action: 'edit', info, scope }, signal))
  }
  return <form className="schedule-form" onSubmit={submitForm}>
    <fieldset disabled={busy}>
      {lesson.seriesId && <fieldset className="schedule-edit-scope">
        <legend>Применить изменения</legend>
        <label className="schedule-repeat-option"><input type="radio" name="scope" value="occurrence" defaultChecked /> Только это занятие</label>
        <label className="schedule-repeat-option"><input type="radio" name="scope" value="series" /> {teacherEdit ? 'Все предстоящие занятия серии' : 'Все занятия серии'}</label>
      </fieldset>}
      <InfoFields lesson={lesson} teacherEdit={teacherEdit} />
      <button className="schedule-button schedule-primary">{busy ? 'Сохраняем…' : 'Сохранить'}</button>
    </fieldset>
  </form>
}
