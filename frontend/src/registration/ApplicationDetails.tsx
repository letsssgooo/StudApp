import { kindNames, primaryRoleNames, statusNames, type Application } from './api'

export function ApplicationStatus({ application }: { application: Application }) {
  return <span className={'application-status status-' + application.status}>{statusNames[application.status]}</span>
}
export function applicationDate(value?: string) {
  return value ? new Date(value).toLocaleString('ru-RU', { dateStyle: 'medium', timeStyle: 'short' }) : '—'
}
export function applicantName(a: Application) {
  return [a.applicant?.lastName, a.applicant?.firstName, a.applicant?.middleName].filter(Boolean).join(' ') || a.applicant?.email
}
export function ApplicationDetails({ application: a, reviewer = false }: { application: Application; reviewer?: boolean }) {
  return <><div className="application-detail-heading"><strong>{kindNames[a.kind] || 'Вступление в заведение'}</strong><ApplicationStatus application={a} /></div>
    <dl className="cabinet-details">
      {reviewer && <><dt>ФИО</dt><dd>{applicantName(a)}</dd><dt>Email</dt><dd>{a.applicant?.email}</dd></>}
      {a.sourceInstitution && <><dt>Текущее заведение при подаче</dt><dd>{a.sourceInstitution.name}</dd></>}
      {a.sourceGroup && <><dt>Исходная группа</dt><dd>{a.sourceGroup.name}</dd></>}
      <dt>Запрашиваемое заведение</dt><dd>{a.institution.name}</dd>
      <dt>Запрашиваемая роль</dt><dd>{primaryRoleNames[a.role]}</dd>
      {a.group && <><dt>Запрашиваемая группа</dt><dd>{a.group.name}</dd></>}
      {!!a.disciplines?.length && <><dt>Дисциплины</dt><dd>{a.disciplines.map(d => d.name).join(', ')}</dd></>}
      {a.position && <><dt>Должность</dt><dd>{a.position}</dd></>}
      {a.comment && <><dt>Комментарий заявителя</dt><dd>{a.comment}</dd></>}
      <dt>Дата подачи</dt><dd>{applicationDate(a.createdAt)}</dd>
      <dt>Обновлено</dt><dd>{applicationDate(a.updatedAt)}</dd>
      <dt>Ответственный</dt><dd>{a.assignedReviewer?.name || (a.groupRouted ? 'Ответственные за группу' : 'Администрация заведения')}</dd>
      {a.reviewedBy && <><dt>Рассмотрел</dt><dd>{a.reviewedBy.name}</dd></>}
      {a.reviewedAt && <><dt>Дата решения</dt><dd>{applicationDate(a.reviewedAt)}</dd></>}
      {a.reviewComment && <><dt>{a.status === 'rejected' ? 'Причина отклонения' : 'Комментарий проверяющего'}</dt><dd>{a.reviewComment}</dd></>}
    </dl></>
}
