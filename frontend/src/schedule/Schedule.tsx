import { useCallback, useEffect, useRef, useState, type MouseEvent } from 'react'
import { ApiError, type Institution } from '../account'
import { adminApi } from '../administration/api'
import { Dialog } from '../Dialog'
import { scheduleApi, type Lesson, type ResourceInput, type Slot } from './api'
import { addDays, formatDay, formatInterval, localDateTime, weekOf } from './dates'
import GroupFilter from './GroupFilter'
import { CreateLesson, EditLesson, MoveLesson } from './LessonForm'
import LessonDetails, { LessonCard } from './LessonDetails'
import ResourcesEditor from './ResourcesEditor'
import SlotSettings from './SlotSettings'
import TeacherProfile from './TeacherProfile'
import WeekNavigation from './WeekNavigation'
import { readScheduleRoute, schedulePath } from './paths'
import './schedule.css'

interface Props {
  institution: Institution
  admin: boolean
  teacherId?: number
  onAccessChange: (status: 401 | 403) => void
}

type Result<T> = { value: T; error?: never } | { error: unknown; value?: never }
type Action = 'create' | 'move' | 'cancel' | 'edit' | 'slots' | 'materials' | 'assignments'
const clockIntervalMs = 60_000
const lessonPlural = new Intl.PluralRules('ru-RU')
const actionMessages: Record<Action, string> = {
  create: 'Занятие создано.', move: 'Занятие перенесено.', cancel: 'Занятие отменено.',
  edit: 'Данные занятия обновлены.', slots: 'Сетка пар сохранена.',
  materials: 'Материалы обновлены.', assignments: 'Задания обновлены.',
}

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

function saveError(error: unknown, action: Action | null) {
  if (error instanceof ApiError) {
    if (error.status === 400) return action === 'slots'
      ? 'Проверьте время и порядок пар. Интервалы не должны пересекаться.'
      : 'Проверьте время, группы, преподавателя и данные занятия.'
    if (error.status === 404) return 'Занятие больше недоступно.'
    if (error.status === 409) return 'Занятие уже отменено.'
    return 'Не удалось сохранить данные. Попробуйте еще раз.'
  }
  return error instanceof Error && !(error instanceof TypeError)
    ? error.message
    : 'Не удалось связаться с сервером. Проверьте подключение.'
}

export default function Schedule({ institution, admin, teacherId, onAccessChange }: Props) {
  const [route, setRoute] = useState(readScheduleRoute)
  const [revision, setRevision] = useState(0)
  const [groupsRevision, setGroupsRevision] = useState(0)
  const [action, setAction] = useState<Action | null>(null)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [message, setMessage] = useState('')
  const [now, setNow] = useState(Date.now)
  const pageRef = useRef<HTMLDivElement>(null)
  const toolbarRef = useRef<HTMLElement>(null)
  const mutation = useRef<AbortController | null>(null)
  const lastWeek = useRef<string | null>(null)
  const scrollRequested = useRef(false)
  const profileScroll = useRef<number | null>(null)
  const { week: date, lessonId, teacher } = route
  const groupId = admin ? route.groupId : null

  useEffect(() => {
    function restoreRoute() {
      mutation.current?.abort()
      mutation.current = null
      setSaving(false)
      setAction(null)
      setError('')
      setMessage('')
      setRoute(readScheduleRoute())
    }
    const timer = window.setInterval(() => setNow(Date.now()), clockIntervalMs)
    window.addEventListener('popstate', restoreRoute)
    return () => {
      window.clearInterval(timer)
      window.removeEventListener('popstate', restoreRoute)
      mutation.current?.abort()
    }
  }, [])

  const loadWeek = useCallback((signal: AbortSignal) => scheduleApi(institution.id).week(date, signal), [institution.id, date])
  const loadGroups = useCallback((signal: AbortSignal) => adminApi(institution.id, signal).groups(), [institution.id])
  const loadDetail = useCallback((signal: AbortSignal) => {
    if (lessonId === null) throw new Error('Занятие не выбрано.')
    return scheduleApi(institution.id).detail(lessonId, signal)
  }, [institution.id, lessonId])
  const weekResult = useScheduleData(date + '/' + revision, loadWeek, onAccessChange)
  const groupsResult = useScheduleData(institution.id + '/' + groupsRevision, admin ? loadGroups : null, onAccessChange)
  const detailResult = useScheduleData(lessonId + '/' + revision, lessonId === null ? null : loadDetail, onAccessChange)
  const week = weekResult?.value
  const lesson = detailResult?.value
  const canManageLesson = lesson && !lesson.cancelled &&
    (admin || (lesson.teacher.id === teacherId && Date.parse(lesson.startsAt) > now))
  const today = week ? localDateTime(now, week.timeZone).slice(0, 10) : ''
  const slots = week?.slots ?? []

  useEffect(() => {
    const page = pageRef.current
    const toolbar = toolbarRef.current
    if (!page || !toolbar) return
    const sidebar = document.querySelector<HTMLElement>('.workspace-sidebar')
    const updateScroll = () => toolbar.classList.toggle('scrolled', window.scrollY > 0)
    const updateLayout = () => {
      const offset = window.innerWidth <= 760 ? sidebar?.offsetHeight ?? 0 : 0
      page.style.setProperty('--schedule-sticky-top', offset + 'px')
      page.style.setProperty('--schedule-scroll-offset', (offset + toolbar.offsetHeight + 16) + 'px')
    }
    updateScroll()
    updateLayout()
    window.addEventListener('scroll', updateScroll, { passive: true })
    window.addEventListener('resize', updateLayout)
    const observer = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(updateLayout)
    observer?.observe(toolbar)
    if (sidebar) observer?.observe(sidebar)
    return () => {
      observer?.disconnect()
      window.removeEventListener('scroll', updateScroll)
      window.removeEventListener('resize', updateLayout)
    }
  }, [teacher, Boolean(week)])

  useEffect(() => {
    if (!week || teacher) return
    if (profileScroll.current !== null) {
      window.scrollTo({ top: profileScroll.current, behavior: 'instant' })
      profileScroll.current = null
      return
    }
    if (lastWeek.current === week.weekStart && !scrollRequested.current) return
    if (lessonId !== null && !lesson) return
    lastWeek.current = week.weekStart
    scrollRequested.current = false
    const targetDay = lessonId !== null && lesson
      ? localDateTime(lesson.startsAt, week.timeZone).slice(0, 10)
      : today
    const target = pageRef.current?.querySelector<HTMLElement>('[data-day="' + targetDay + '"]')
    const reducedMotion = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
    const behavior = lessonId === null && !reducedMotion ? 'smooth' : 'instant'
    if (target) target.scrollIntoView?.({ block: 'start', behavior })
    else if (window.scrollY) window.scrollTo({ top: 0, behavior: 'instant' })
  }, [week, lesson, teacher, lessonId, today])

  function navigate(url: string, replace = false) {
    if (replace) history.replaceState(null, '', url)
    else history.pushState(null, '', url)
    setRoute(readScheduleRoute())
  }

  function goToWeek(date: string | null) {
    setMessage('')
    scrollRequested.current = true
    if (date === route.week) {
      setRevision(value => value + 1)
      return
    }
    navigate(schedulePath(date, undefined, groupId))
  }

  function followLink(event: MouseEvent<HTMLAnchorElement>) {
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
    event.preventDefault()
    setMessage('')
    navigate(event.currentTarget.href)
  }

  function openTeacher(event: MouseEvent<HTMLAnchorElement>) {
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
    profileScroll.current = window.scrollY
    followLink(event)
  }

  function backToLesson(event: MouseEvent<HTMLAnchorElement>) {
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
    event.preventDefault()
    navigate(event.currentTarget.href, true)
  }

  function chooseAction(next: Action | null) {
    setError('')
    setMessage('')
    setAction(next)
  }

  function closeDialog() {
    if (action) chooseAction(null)
    else {
      const shownWeek = lesson && week ? weekOf(localDateTime(lesson.startsAt, week.timeZone).slice(0, 10)) : date
      navigate(schedulePath(shownWeek, undefined, groupId), true)
    }
  }

  async function mutate<T>(request: (signal: AbortSignal) => Promise<T>, onSaved: (value: T) => void) {
    if (!week || mutation.current) return
    const controller = new AbortController()
    mutation.current = controller
    setSaving(true)
    setError('')
    try {
      const saved = await request(controller.signal)
      if (controller.signal.aborted) return
      onSaved(saved)
      setRevision(value => value + 1)
      setAction(null)
      if (action) setMessage(actionMessages[action])
    } catch (failure) {
      if (controller.signal.aborted) return
      if (failure instanceof ApiError && (failure.status === 401 || failure.status === 403)) onAccessChange(failure.status)
      else setError(saveError(failure, action))
    } finally {
      if (mutation.current === controller) {
        mutation.current = null
        if (!controller.signal.aborted) setSaving(false)
      }
    }
  }

  function save(request: (signal: AbortSignal) => Promise<Lesson>) {
    if (!week) return
    return mutate(request, saved => {
      const newWeek = weekOf(localDateTime(saved.startsAt, week.timeZone).slice(0, 10))
      scrollRequested.current = true
      navigate(schedulePath(newWeek, saved.id, groupId), lessonId !== null)
    })
  }

  function saveSlots(items: Slot[]) {
    return mutate(signal => scheduleApi(institution.id).saveSlots(items, signal), () => {
      scrollRequested.current = true
    })
  }

  const days = new Map<string, Lesson[]>()
  if (week) {
    for (let index = 0; index < 7; index++) days.set(addDays(week.weekStart, index), [])
    for (const item of week.lessons) {
      if (groupId !== null && !item.groups.some(group => group.id === groupId)) continue
      const day = localDateTime(item.startsAt, week.timeZone).slice(0, 10)
      days.get(day)?.push(item)
    }
  }

  const hasLessons = [...days.values()].some(entries => entries.length > 0)
  const dialogTitle = action === 'create' ? 'Новое занятие'
    : action === 'move' ? 'Перенести занятие'
    : action === 'cancel' ? 'Отменить занятие'
    : action === 'edit' ? 'Редактировать занятие'
    : action === 'slots' ? 'Сетка пар'
    : action === 'materials' ? 'Материалы занятия'
    : action === 'assignments' ? 'Задания занятия'
    : lesson?.discipline.name ?? 'Занятие'
  const backPath = schedulePath(date, lessonId ?? undefined, groupId)

  const unavailable = detailResult?.error instanceof ApiError && detailResult.error.status === 404
    ? <p role="alert">Занятие не найдено или недоступно.</p>
    : detailResult?.error || weekResult?.error ? <>
      <p role="alert">Не удалось загрузить карточку занятия.</p>
      <button className="schedule-button" onClick={() => setRevision(value => value + 1)}>Повторить</button>
    </> : <p role="status">Загружаем занятие…</p>

  if (teacher) return lesson
    ? <TeacherProfile lesson={lesson} institutionName={institution.name} backPath={backPath} onBack={backToLesson} />
    : <main className="workspace-cabinet"><a className="schedule-profile-back" href={backPath} onClick={backToLesson}>← К занятию</a>{unavailable}</main>

  return <div className="schedule-page" ref={pageRef}>
    <main className="schedule-main" aria-label="Расписание">
      <header className="schedule-toolbar" ref={toolbarRef}>
        <WeekNavigation week={week?.weekStart} timeZone={week?.timeZone} today={today} onSelect={goToWeek} />
        {admin && week && <div className="schedule-admin-actions">
          <GroupFilter groups={groupsResult?.value} selected={groupId} failed={Boolean(groupsResult?.error)}
            onSelect={id => { if (id !== groupId) navigate(schedulePath(date, undefined, id)) }}
            onRetry={() => setGroupsRevision(value => value + 1)} />
          <div className="schedule-admin-buttons">
            <button type="button" className="schedule-button" onClick={() => chooseAction('slots')}>Сетка пар</button>
            <button type="button" className="schedule-button schedule-primary" onClick={() => chooseAction('create')}>Создать занятие</button>
          </div>
        </div>}
      </header>
      <div className="schedule-body">
        {message && <p className="schedule-message" role="status">{message}</p>}
        {!week && (weekResult ? <div className="schedule-empty">
          <p role="alert">Не удалось загрузить расписание.</p>
          <button className="schedule-button" onClick={() => setRevision(value => value + 1)}>Повторить</button>
        </div> : <p className="schedule-empty" role="status">Загружаем расписание…</p>)}
        {week && <>
          {!hasLessons && <p className="schedule-empty">{groupId === null
            ? 'На этой неделе занятий нет.' : 'На этой неделе у выбранной группы занятий нет.'}</p>}
          <div className="schedule-agenda" key={week.weekStart + '/' + groupId}>
            {[...days].map(([day, entries]) => <section className="schedule-day" data-day={day} key={day}>
              <h2><span><time dateTime={day}>{formatDay(day)}</time>{day === today && <span className="schedule-today">Сегодня</span>}</span>
                {entries.length > 0 && <small>{entries.length} {lessonPlural.select(entries.length) === 'one' ? 'занятие' : lessonPlural.select(entries.length) === 'few' ? 'занятия' : 'занятий'}</small>}
              </h2>
              {entries.length ? <ul>{entries.map(item => <li key={item.id}>
                <LessonCard lesson={item} now={now} timeZone={week.timeZone} href={schedulePath(week.weekStart, item.id, groupId)} onOpen={followLink} />
              </li>)}</ul> : <p className="schedule-day-empty">Нет занятий</p>}
            </section>)}
          </div>
        </>}
      </div>
      {(lessonId !== null || action === 'create' || action === 'slots') && <Dialog key={lessonId ?? 'form'} title={dialogTitle}
        className={action === null ? 'schedule-detail-dialog' : 'schedule-modal'} busy={saving} close={closeDialog}
        closeOnBackdrop
        animateClose={action === null || action === 'create' || action === 'slots'}>
        <div className="schedule-dialog-content" key={action ?? (lesson && week ? 'details' : 'status')}>
          {error && <p className="schedule-error" role="alert">{error}</p>}
          {action === 'slots' && week && <SlotSettings slots={slots} busy={saving} submit={saveSlots} />}
          {action === 'materials' && lesson && <ResourcesEditor kind="materials" materials={lesson.materials}
            assignments={lesson.assignments} busy={saving}
            save={(id, input) => void mutate(signal => scheduleApi(institution.id).saveMaterial(lesson.id, id, input, signal), () => {})}
            remove={id => {
              if (!window.confirm('Удалить этот материал?')) return
              void mutate(async signal => { await scheduleApi(institution.id).deleteMaterial(lesson.id, id, signal); return true }, () => {})
            }} />}
          {action === 'assignments' && lesson && <ResourcesEditor kind="assignments" materials={lesson.materials}
            assignments={lesson.assignments} busy={saving}
            save={(id, input: ResourceInput) => void mutate(signal => scheduleApi(institution.id).saveAssignment(lesson.id, id, input, signal), () => {})}
            remove={id => {
              if (!window.confirm('Удалить это задание?')) return
              void mutate(async signal => { await scheduleApi(institution.id).deleteAssignment(lesson.id, id, signal); return true }, () => {})
            }} />}
          {action === 'create' && week && <CreateLesson institutionId={institution.id} weekStart={today && weekOf(today) === week.weekStart ? today : week.weekStart}
            timeZone={week.timeZone} slots={slots} submit={save} busy={saving} onAccessChange={onAccessChange} />}
          {action === 'move' && lesson && week && <MoveLesson institutionId={institution.id} lesson={lesson}
            timeZone={week.timeZone} slots={slots} submit={save} busy={saving} />}
          {action === 'edit' && canManageLesson && lesson && <EditLesson institutionId={institution.id} lesson={lesson} submit={save} busy={saving} teacherEdit={!admin} />}
          {action === 'cancel' && canManageLesson && lesson && week && <>
            <p>Отменить занятие «{lesson.discipline.name}»?</p>
            <p>{formatDay(localDateTime(lesson.startsAt, week.timeZone).slice(0, 10))} · {formatInterval(lesson.startsAt, lesson.endsAt, week.timeZone)}</p>
            <div className="schedule-actions">
              <button className="schedule-button" disabled={saving} onClick={() => chooseAction(null)}>Назад</button>
              <button className="schedule-button schedule-danger" disabled={saving}
                onClick={() => void save(signal => scheduleApi(institution.id).change(lesson.id, { action: 'cancel' }, signal))}>Подтвердить отмену</button>
            </div>
          </>}
          {(action === 'edit' || action === 'cancel') && lesson && !canManageLesson && <p role="status">Изменение занятия больше недоступно.</p>}
          {!action && lesson && week && <>
            <LessonDetails lesson={lesson} timeZone={week.timeZone} now={now}
              teacherPath={schedulePath(week.weekStart, lesson.id, groupId, true)} onTeacher={openTeacher} />
            {canManageLesson && <div className="schedule-actions">
              <button className="schedule-button" onClick={() => chooseAction('materials')}>Материалы</button>
              <button className="schedule-button" onClick={() => chooseAction('assignments')}>Задания</button>
            </div>}
            {canManageLesson && <div className="schedule-actions">
              <button className="schedule-button" onClick={() => chooseAction('edit')}>{admin ? 'Редактировать' : 'Редактировать детали'}</button>
              {admin && <button className="schedule-button" onClick={() => chooseAction('move')}>Перенести</button>}
              <button className="schedule-button schedule-danger" onClick={() => chooseAction('cancel')}>Отменить занятие</button>
            </div>}
          </>}
          {!action && (!lesson || !week) && unavailable}
        </div>
      </Dialog>}
    </main>
  </div>
}
