import type { MouseEvent } from 'react'
import { lessonType, type Lesson, type LessonDetail, type Ref } from './api'
import { formatDay, formatInterval, localDateTime } from './dates'

export function lessonStatus(lesson: Lesson, now: number) {
  if (lesson.cancelled) return 'Отменено'
  if (Date.parse(lesson.endsAt) <= now) return 'Завершено'
  if (Date.parse(lesson.startsAt) <= now) return 'Сейчас идет'
  return 'Запланировано'
}

function place(lesson: Lesson) {
  if (lesson.format === 'online') return 'Онлайн'
  if (lesson.format === 'offline') return ['Аудитория ' + lesson.room, lesson.address].filter(Boolean).join(', ')
  return 'Место проведения не указано'
}

function PersonIcon() {
  return <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="8" r="3.5" /><path d="M5 20v-1a7 7 0 0 1 14 0v1" /></svg>
}

function PlaceIcon({ online }: { online: boolean }) {
  return <svg viewBox="0 0 24 24" aria-hidden="true">{online ? <><rect x="3" y="5" width="13" height="14" rx="2" /><path d="m16 10 5-3v10l-5-3" /></>
    : <><path d="M20 10c0 5-8 11-8 11S4 15 4 10a8 8 0 1 1 16 0Z" /><circle cx="12" cy="10" r="2.5" /></>}</svg>
}

export function LessonCard({ lesson, timeZone, now, href, onOpen }: {
  lesson: Lesson; timeZone: string; now: number; href: string; onOpen: (event: MouseEvent<HTMLAnchorElement>) => void
}) {
  const status = lessonStatus(lesson, now)
  return <a className="schedule-entry" href={href} onClick={onOpen} data-status={status}>
    <span className="schedule-entry-head">
      <span className="schedule-pair">{lesson.pairNumber != null ? lesson.pairNumber + ' пара' : 'Вне сетки'}</span>
      <span>{lessonType(lesson)}</span>
      <time className="schedule-time" dateTime={lesson.startsAt}>{formatInterval(lesson.startsAt, lesson.endsAt, timeZone)}</time>
    </span>
    <span className="schedule-subject">{lesson.discipline.name}</span>
    <span className="schedule-entry-info schedule-entry-teacher"><PersonIcon />{lesson.teacher.name}</span>
    <span className="schedule-entry-info"><PlaceIcon online={lesson.format === 'online'} />{place(lesson)}</span>
    <span className="schedule-entry-footer">
      <span className="schedule-tags">{lesson.groups.map(group => <span key={group.id}>{group.name}</span>)}</span>
      {lesson.movedFrom && !lesson.cancelled && <span className="schedule-status">Перенесено</span>}
      {status !== 'Запланировано' && <span className={'schedule-status' + (lesson.cancelled ? ' schedule-cancelled' : '')}>{status}</span>}
    </span>
  </a>
}

function LessonLinks({ title, entries, empty }: { title: string; entries: (Ref | { id: number; title: string; url?: string; description?: string; dueAt?: string })[]; empty: string }) {
  return <section className="schedule-references">
    <h3>{title}</h3>
    {entries.length ? <ul>{entries.map(item => {
      const name = 'title' in item ? item.title : item.name
      return <li key={item.id}>
        {'url' in item && item.url ? <a href={item.url} target="_blank" rel="noopener noreferrer">{name}</a> : name}
        {'description' in item && item.description && <p>{item.description}</p>}
        {'dueAt' in item && item.dueAt && <small>Срок: {new Date(item.dueAt).toLocaleString('ru-RU', { dateStyle: 'short', timeStyle: 'short' })}</small>}
      </li>
    })}</ul> : <p>{empty}</p>}
  </section>
}

function safeMeetingURL(value?: string) {
  if (!value) return null
  try {
    const url = new URL(value)
    if (url.protocol === 'https:' || url.protocol === 'http:') return url.href
  } catch {
    return null
  }
  return null
}

export default function LessonDetails({ lesson, timeZone, now, teacherPath, onTeacher }: {
  lesson: LessonDetail; timeZone: string; now: number; teacherPath: string; onTeacher: (event: MouseEvent<HTMLAnchorElement>) => void
}) {
  const day = localDateTime(lesson.startsAt, timeZone).slice(0, 10)
  const meetingURL = safeMeetingURL(lesson.meetingUrl)
  return <>
    <div className="schedule-detail-badges">
      <span className="schedule-pair">{lesson.pairNumber != null ? lesson.pairNumber + ' пара' : 'Вне сетки'}</span>
      <span className="schedule-pair">{lessonType(lesson)}</span>
      {lesson.cancelled && <span className="schedule-status schedule-cancelled">Занятие отменено</span>}
      {lesson.movedFrom && !lesson.cancelled && <span className="schedule-status">Перенесено</span>}
    </div>
    <dl className="schedule-detail">
      <div><dt>Дата и время</dt><dd>{formatDay(day)} · {formatInterval(lesson.startsAt, lesson.endsAt, timeZone)}</dd></div>
      {lesson.movedFrom && lesson.movedUntil && <div><dt>До переноса</dt><dd>{formatDay(localDateTime(lesson.movedFrom, timeZone).slice(0, 10))}
        {' · '}{formatInterval(lesson.movedFrom, lesson.movedUntil, timeZone)}</dd></div>}
      <div className="schedule-teacher-row">
        <dt>Преподаватель</dt>
        <dd><a className="schedule-teacher-link" href={teacherPath} onClick={onTeacher}>
          <PersonIcon /><span>{lesson.teacher.name}</span><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m9 6 6 6-6 6" /></svg>
        </a></dd>
      </div>
      <div><dt>Формат и место проведения</dt><dd>{lesson.format === 'offline' ? 'Очный · ' : ''}{place(lesson)}
        {lesson.format === 'online' && meetingURL && !lesson.cancelled &&
          <a className="schedule-meeting-link" href={meetingURL} target="_blank" rel="noopener noreferrer">Подключиться к занятию</a>}
      </dd></div>
      <div><dt>Группы</dt><dd>{lesson.groups.map(group => group.name).join(', ')}</dd></div>
      {lesson.topic && <div><dt>Тема занятия</dt><dd>{lesson.topic}</dd></div>}
      {lesson.description && <div><dt>Дополнительная информация</dt><dd className="schedule-description">{lesson.description}</dd></div>}
    </dl>
    <LessonLinks title="Материалы" entries={lesson.materials} empty="Нет доступных материалов." />
    <LessonLinks title="Задания" entries={lesson.assignments} empty="Нет доступных заданий." />
  </>
}
