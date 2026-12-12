import { useCallback, useEffect, useRef, useState, type MouseEvent } from 'react'
import { ApiError, type Institution } from '../account'
import { Dialog } from '../Dialog'
import { scheduleApi, type Lesson, type LessonDetail, type Ref } from './api'
import { addDays, formatDay, formatInterval, formatWeek, localDateTime, weekOf } from './dates'
import { CreateLesson, MoveLesson } from './LessonForm'
import { readScheduleRoute, schedulePath } from './paths'
import './schedule.css'

interface Props {
  institution: Institution
  admin: boolean
  onBack: () => void
  onAccessChange: (status: 401 | 403) => void
}

type Result<T> = { value: T; error?: never } | { error: unknown; value?: never }

function useScheduleData<T>(key: string, load: ((signal: AbortSignal) => Promise<T>) | null, onAccessChange: Props['onAccessChange']) {
  const [state, setState] = useState<{ key: string; result: Result<T> }>()
  useEffect(() => {
    if (!load) return
    const controller = new AbortController()
    load(controller.signal).then(value => {
      if (!controller.signal.aborted) setState({ key, result: { value } })
    }).catch(error => {
      if (controller.signal.aborted) return
      if (error instanceof ApiError && (error.status === 401 || error.status === 403)) onAccessChange(error.status)
      else setState({ key, result: { error } })
    })
    return () => controller.abort()
  }, [key, load, onAccessChange])
  return state?.key === key ? state.result : undefined
}

function saveError(error: unknown) {
  if (error instanceof ApiError) {
    if (error.status === 400) return 'Проверьте время, группы и назначение преподавателя.'
    if (error.status === 404) return 'Занятие больше недоступно.'
    if (error.status === 409) return 'Занятие уже отменено.'
    return 'Не удалось сохранить занятие. Попробуйте еще раз.'
  }
  return error instanceof Error && !(error instanceof TypeError)
    ? error.message
    : 'Не удалось связаться с сервером. Проверьте подключение.'
}

function LessonLinks({ title, entries, empty }: { title: string; entries: Ref[]; empty: string }) {
  return <section className="schedule-references">
    <h3>{title}</h3>
    {entries.length ? <ul>{entries.map(item => <li key={item.id}>{item.name}</li>)}</ul> : <p>{empty}</p>}
  </section>
}

function Details({ lesson, timeZone }: { lesson: LessonDetail; timeZone: string }) {
  const day = localDateTime(lesson.startsAt, timeZone).slice(0, 10)
  return <>
    {lesson.cancelled && <p className="schedule-cancelled">Занятие отменено</p>}
    <dl className="schedule-detail">
      <dt>Когда</dt><dd>{formatDay(day)} · {formatInterval(lesson.startsAt, lesson.endsAt, timeZone)}</dd>
      <dt>Преподаватель</dt><dd>{lesson.teacher.name}</dd>
      <dt>Группы</dt><dd>{lesson.groups.map(group => group.name).join(', ')}</dd>
    </dl>
    <LessonLinks title="Материалы" entries={lesson.materials} empty="Нет доступных материалов." />
    <LessonLinks title="Задания" entries={lesson.assignments} empty="Нет доступных заданий." />
  </>
}

export default function Schedule({ institution, admin, onBack, onAccessChange }: Props) {
  const [route, setRoute] = useState(readScheduleRoute)
  const [revision, setRevision] = useState(0)
  const [action, setAction] = useState<'create' | 'move' | 'cancel' | null>(null)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [message, setMessage] = useState('')
  const mutation = useRef<AbortController | null>(null)
  const { week: date, lessonId } = route

  useEffect(() => {
    function restoreRoute() {
      mutation.current?.abort()
      setSaving(false)
      setAction(null)
      setError('')
      setMessage('')
      setRoute(readScheduleRoute())
    }
    window.addEventListener('popstate', restoreRoute)
    return () => {
      window.removeEventListener('popstate', restoreRoute)
      mutation.current?.abort()
    }
  }, [])

  const loadWeek = useCallback((signal: AbortSignal) => scheduleApi(institution.id).week(date, signal), [institution.id, date])
  const loadDetail = useCallback((signal: AbortSignal) => {
    if (lessonId === null) throw new Error('Занятие не выбрано.')
    return scheduleApi(institution.id).detail(lessonId, signal)
  }, [institution.id, lessonId])
  const weekResult = useScheduleData(date + '/' + revision, loadWeek, onAccessChange)
  const detailResult = useScheduleData(lessonId + '/' + revision, lessonId === null ? null : loadDetail, onAccessChange)
  const week = weekResult?.value
  const lesson = detailResult?.value

  function navigate(url: string, replace = false) {
    if (replace) history.replaceState(null, '', url)
    else history.pushState(null, '', url)
    setRoute(readScheduleRoute())
  }

  function goToWeek(date: string | null) {
    setMessage('')
    if (date === route.week) {
      setRevision(value => value + 1)
      return
    }
    navigate(schedulePath(date))
  }

  function openLesson(event: MouseEvent<HTMLAnchorElement>) {
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
    event.preventDefault()
    setMessage('')
    navigate(event.currentTarget.href)
  }

  function chooseAction(next: typeof action) {
    setError('')
    setMessage('')
    setAction(next)
  }

  function closeDialog() {
    if (action) chooseAction(null)
    else {
      const shownWeek = lesson && week ? weekOf(localDateTime(lesson.startsAt, week.timeZone).slice(0, 10)) : date
      navigate(schedulePath(shownWeek), true)
    }
  }

  async function save(request: (signal: AbortSignal) => Promise<Lesson>) {
    if (!week || mutation.current) return
    const controller = new AbortController()
    mutation.current = controller
    setSaving(true)
    setError('')
    try {
      const saved = await request(controller.signal)
      if (controller.signal.aborted) return
      const newWeek = weekOf(localDateTime(saved.startsAt, week.timeZone).slice(0, 10))
      navigate(schedulePath(newWeek, saved.id), lessonId !== null)
      setRevision(value => value + 1)
      setAction(null)
      setMessage(action === 'create' ? 'Занятие создано.' : action === 'move' ? 'Занятие перенесено.' : 'Занятие отменено.')
    } catch (failure) {
      if (controller.signal.aborted) return
      if (failure instanceof ApiError && (failure.status === 401 || failure.status === 403)) onAccessChange(failure.status)
      else setError(saveError(failure))
    } finally {
      if (mutation.current === controller) {
        mutation.current = null
        if (!controller.signal.aborted) setSaving(false)
      }
    }
  }

  const days = new Map<string, Lesson[]>()
  if (week) {
    for (const item of week.lessons) {
      const day = localDateTime(item.startsAt, week.timeZone).slice(0, 10)
      const group = days.get(day) ?? []
      group.push(item)
      days.set(day, group)
    }
  }

  const dialogTitle = action === 'create' ? 'Новое занятие'
    : action === 'move' ? 'Перенести занятие'
    : action === 'cancel' ? 'Отменить занятие'
    : lesson?.discipline.name ?? 'Занятие'

  return <div className="schedule-page">
    <header className="schedule-bar">
      <span className="wordmark"><span className="book-mark" aria-hidden="true"><i /><i /></span>StudApp</span>
      <div><span className="schedule-institution">{institution.name}</span>
        <button className="schedule-back" onClick={onBack}>Личный кабинет</button></div>
    </header>
    <main className="schedule-main">
      <header className="schedule-heading">
        <h1>Расписание</h1>
        {admin && week && <button className="schedule-button schedule-primary" onClick={() => chooseAction('create')}>Создать занятие</button>}
      </header>
      <nav className="schedule-week-nav" aria-label="Недели расписания">
        <div className="schedule-week-label">
          {week ? <time dateTime={week.weekStart}>{formatWeek(week.weekStart)}</time> : <span>Неделя</span>}
        </div>
        <div className="schedule-week-controls">
          <button className="schedule-button" disabled={!week} onClick={() => week && goToWeek(addDays(week.weekStart, -7))}>Предыдущая</button>
          <button className="schedule-button" onClick={() => goToWeek(null)}>Сегодня</button>
          <button className="schedule-button" disabled={!week} onClick={() => week && goToWeek(addDays(week.weekStart, 7))}>Следующая</button>
        </div>
      </nav>
      {message && <p className="schedule-message" role="status">{message}</p>}
      {!week && (weekResult ? <div className="schedule-empty">
        <p role="alert">Не удалось загрузить расписание.</p>
        <button className="schedule-button" onClick={() => setRevision(value => value + 1)}>Повторить</button>
      </div> : <p className="schedule-empty" role="status">Загружаем расписание…</p>)}
      {week && (days.size ? <div className="schedule-agenda">
        {[...days].map(([day, entries]) => <section className="schedule-day" key={day}>
          <h2><time dateTime={day}>{formatDay(day)}</time></h2>
          <ul>{entries.map(item => <li key={item.id}>
            <a className="schedule-entry" href={schedulePath(week.weekStart, item.id)} onClick={openLesson}>
              <time className="schedule-time" dateTime={item.startsAt}>{formatInterval(item.startsAt, item.endsAt, week.timeZone)}</time>
              <span className="schedule-subject"><strong>{item.discipline.name}</strong>
                {item.cancelled && <span className="schedule-cancelled">Отменено</span>}</span>
              <span className="schedule-tags">{item.groups.map(group => <span key={group.id}>{group.name}</span>)}</span>
            </a>
          </li>)}</ul>
        </section>)}
      </div> : <p className="schedule-empty">На этой неделе занятий нет.</p>)}

      {(lessonId !== null || action === 'create') && <Dialog title={dialogTitle} busy={saving} close={closeDialog}>
        {error && <p className="schedule-error" role="alert">{error}</p>}
        {action === 'create' && week && <CreateLesson institutionId={institution.id} weekStart={week.weekStart}
          timeZone={week.timeZone} submit={save} busy={saving} onAccessChange={onAccessChange} />}
        {action === 'move' && lesson && week && <MoveLesson institutionId={institution.id} lesson={lesson}
          timeZone={week.timeZone} submit={save} busy={saving} />}
        {action === 'cancel' && lesson && week && <>
          <p>Отменить занятие «{lesson.discipline.name}»?</p>
          <p>{formatDay(localDateTime(lesson.startsAt, week.timeZone).slice(0, 10))} · {formatInterval(lesson.startsAt, lesson.endsAt, week.timeZone)}</p>
          <div className="schedule-actions">
            <button className="schedule-button" disabled={saving} onClick={() => chooseAction(null)}>Назад</button>
            <button className="schedule-button schedule-primary" disabled={saving}
              onClick={() => void save(signal => scheduleApi(institution.id).change(lesson.id, { action: 'cancel' }, signal))}>Подтвердить отмену</button>
          </div>
        </>}
        {!action && lesson && week && <>
          <Details lesson={lesson} timeZone={week.timeZone} />
          {admin && !lesson.cancelled && <div className="schedule-actions">
            <button className="schedule-button" onClick={() => chooseAction('move')}>Перенести</button>
            <button className="schedule-button" onClick={() => chooseAction('cancel')}>Отменить занятие</button>
          </div>}
        </>}
        {!action && (!lesson || !week) && (detailResult?.error instanceof ApiError && detailResult.error.status === 404
          ? <p role="alert">Занятие не найдено или недоступно.</p>
          : detailResult?.error || weekResult?.error ? <>
            <p role="alert">Не удалось загрузить карточку занятия.</p>
            <button className="schedule-button" onClick={() => setRevision(value => value + 1)}>Повторить</button>
          </> : <p role="status">Загружаем занятие…</p>)}
      </Dialog>}
    </main>
  </div>
}
