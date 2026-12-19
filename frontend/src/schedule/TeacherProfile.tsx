import type { MouseEvent } from 'react'
import type { LessonDetail } from './api'

export default function TeacherProfile({ lesson, institutionName, backPath, onBack }: {
  lesson: LessonDetail; institutionName: string; backPath: string; onBack: (event: MouseEvent<HTMLAnchorElement>) => void
}) {
  const { teacher } = lesson
  const fullName = [teacher.lastName, teacher.firstName, teacher.middleName].filter(Boolean).join(' ')
  return <main className="workspace-cabinet schedule-teacher-profile">
    <a className="schedule-profile-back" href={backPath} onClick={onBack}>← К занятию</a>
    <h1>Профиль преподавателя</h1>
    <div className="cabinet-grid">
      <section className="cabinet-card">
        <div className="schedule-teacher-heading">
          <span className="workspace-avatar"><svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="8" r="3.5" /><path d="M5 20v-1a7 7 0 0 1 14 0v1" /></svg></span>
          <h2>{fullName || teacher.name}</h2>
        </div>
        <dl className="cabinet-details">
          <dt>Фамилия</dt><dd>{teacher.lastName || 'Не указана'}</dd>
          <dt>Имя</dt><dd>{teacher.firstName || 'Не указано'}</dd>
          <dt>Отчество</dt><dd>{teacher.middleName || 'Не указано'}</dd>
          <dt>Email</dt><dd>{teacher.email || teacher.name}</dd>
        </dl>
      </section>
      <section className="cabinet-card cabinet-request-card">
        <div className="cabinet-card-header"><h2>Учебные данные</h2></div>
        <dl className="cabinet-details">
          <dt>Заведение</dt><dd>{institutionName}</dd>
          <dt>Роль</dt><dd><span className="role">Преподаватель</span></dd>
          <dt>Дисциплина занятия</dt><dd>{lesson.discipline.name}</dd>
        </dl>
      </section>
    </div>
  </main>
}
