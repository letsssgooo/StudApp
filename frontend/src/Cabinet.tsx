import { useState, type FormEvent } from 'react'
import { ApiError, updateName, type Session } from './account'
import { Dialog } from './Dialog'
import { ApplicationDetails, ApplicationStatus, applicationDate } from './registration/ApplicationDetails'
import { kindNames, primaryRoleNames, withdrawApplication, type Application, type ApplicationKind } from './registration/api'
import InstitutionStep from './registration/InstitutionStep'

type RequestModal = { kind: ApplicationKind; initial?: Application }
function EditNameDialog({ user, close, changed, onUnauthorized }: { user: Session['user']; close: () => void; changed: () => Promise<void>; onUnauthorized: () => void }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return
    const data = new FormData(event.currentTarget)
    setBusy(true); setError('')
    try {
      await updateName({ lastName: String(data.get('lastName')).trim(), firstName: String(data.get('firstName')).trim(), middleName: String(data.get('middleName')).trim() })
      await changed(); close()
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) onUnauthorized()
      else setError(e instanceof ApiError ? e.detail || 'Проверьте ФИО.' : 'Не удалось сохранить данные.')
    } finally { setBusy(false) }
  }
  return <Dialog title="Редактирование ФИО" className="cabinet-dialog" busy={busy} close={close}>
    <form onSubmit={submit}><div className="cabinet-name-fields">
      <label>Фамилия<input name="lastName" autoComplete="family-name" maxLength={100} defaultValue={user.lastName} required disabled={busy} /></label>
      <label>Имя<input name="firstName" autoComplete="given-name" maxLength={100} defaultValue={user.firstName} required disabled={busy} /></label>
      <label>Отчество<input name="middleName" autoComplete="additional-name" maxLength={100} defaultValue={user.middleName} disabled={busy} /></label>
    </div>{error && <p className="adm-error" role="alert">{error}</p>}
      <div className="cabinet-dialog-actions"><button type="button" className="cabinet-button cabinet-button-secondary" onClick={close} disabled={busy}>Отмена</button><button className="cabinet-button" disabled={busy}>Сохранить</button></div>
    </form>
  </Dialog>
}

export default function Cabinet({ session, applications, onChanged, onUnauthorized }: {
  session: Session; applications: Application[]; onChanged: () => Promise<void>; onUnauthorized: () => void
}) {
  const [nameOpen, setNameOpen] = useState(false)
  const [request, setRequest] = useState<RequestModal>()
  const [details, setDetails] = useState<number>()
  const [history, setHistory] = useState(false)
  const [requestBusy, setRequestBusy] = useState(false)
  const [withdrawing, setWithdrawing] = useState(false)
  const [error, setError] = useState('')
  const { user, currentInstitution, roles } = session
  const groups = session.groups ?? []
  const active = applications.find(a => a.status === 'pending')
  const latest = applications[0]
  const selected = applications.find(a => a.id === details)
  const displayed = active ?? latest
  function newRequest(kind: ApplicationKind, initial?: Application) { setRequest({ kind, initial }); setDetails(undefined); setHistory(false) }
  async function withdraw() {
    if (!active || withdrawing) return
    setWithdrawing(true); setError('')
    try { await withdrawApplication(active.id, active.version); await onChanged(); setDetails(undefined) }
    catch (e) {
      if (e instanceof ApiError && e.status === 401) onUnauthorized()
      else { setError('Не удалось отозвать заявку. Проверьте ее актуальный статус.'); await onChanged() }
    } finally { setWithdrawing(false) }
  }
  return <>
    <h1>Личный кабинет</h1>
    <div className="cabinet-grid">
      <section className="cabinet-card" aria-labelledby="account-heading">
        <header className="cabinet-card-header"><h2 id="account-heading">Данные учетной записи</h2>
          <button type="button" className="cabinet-button cabinet-button-secondary cabinet-edit-button" aria-label="Редактировать ФИО" onClick={() => setNameOpen(true)}>
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" aria-hidden="true"><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L8 18l-4 1 1-4L16.5 3.5ZM15 5l4 4" /></svg>Редактировать
          </button></header>
        <dl className="cabinet-details"><dt>Фамилия</dt><dd>{user.lastName || 'Пока не указана'}</dd><dt>Имя</dt><dd>{user.firstName || 'Пока не указано'}</dd><dt>Отчество</dt><dd>{user.middleName || 'Не указано'}</dd><dt>Email</dt><dd>{user.email}</dd></dl>
      </section>
      <section className="cabinet-card cabinet-request-card" aria-labelledby="request-heading">
        <header className="cabinet-card-header"><h2 id="request-heading">Учебные данные и заявки</h2><span className="cabinet-request-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7"><path d="M3 9 12 4l9 5-9 5-9-5ZM6 11v5c3 2 9 2 12 0v-5M21 9v6" /></svg></span></header>
        <dl className="cabinet-details"><dt>Учебное заведение</dt><dd>{currentInstitution?.name ?? 'Пока нет учебного заведения'}</dd><dt>Учебная группа</dt><dd>{groups.length ? groups.join(', ') : 'Пока нет учебной группы'}</dd><dt>Роли в этом заведении</dt><dd>{roles.length ? roles.map(role => <span key={role} className="role">{role}</span>) : 'Роли пока не назначены'}</dd></dl>
        {displayed && <section className="application-summary"><header className="cabinet-card-header"><h3>{active ? 'Заявка отправлена' : 'Последняя заявка'}</h3><ApplicationStatus application={displayed} /></header>
          <p className="application-summary-title">{kindNames[displayed.kind]}</p>
          <p className="cabinet-description">Подана {applicationDate(displayed.createdAt)}</p>
          <dl className="cabinet-details application-summary-fields"><dt>Запрашиваемое заведение</dt><dd>{displayed.institution.name}</dd>
            <dt>Роль</dt><dd>{primaryRoleNames[displayed.role]}</dd>
            {displayed.group && <><dt>Группа</dt><dd>{displayed.group.name}</dd></>}
            {!!displayed.disciplines?.length && <><dt>Дисциплины</dt><dd>{displayed.disciplines.map(d => d.name).join(', ')}</dd></>}
            {displayed.position && <><dt>Должность</dt><dd>{displayed.position}</dd></>}
          </dl>
          {displayed.status === 'rejected' && <p className="application-reason">{displayed.reviewComment}</p>}
          {active && <p className="cabinet-description">{active.assignedReviewer ? 'Ответственный: ' + active.assignedReviewer.name : active.groupRouted ? 'Заявка направлена ответственным за группу.' : 'Заявка направлена администрации заведения.'}</p>}
          <div className="application-summary-actions">
            <button className="cabinet-button" onClick={() => setDetails(displayed.id)}>Подробнее</button>
            {active && <><button className="cabinet-button cabinet-button-secondary" onClick={() => newRequest(active.kind || 'join', active)}>Изменить заявку</button>
              <button className="adm-link application-danger" disabled={withdrawing} onClick={() => setDetails(active.id)}>Отозвать заявку</button></>}
          </div>
        </section>}
        {error && <p className="adm-error" role="alert">{error}</p>}
        <div className="cabinet-request-actions">
          {!active && (
            currentInstitution ? <>{roles.includes('Студент') && <button className="cabinet-button" onClick={() => newRequest('group_change')}>{groups.length ? 'Сменить группу' : 'Вступить в группу'}</button>}
              <button className="cabinet-button cabinet-button-secondary" onClick={() => newRequest('institution_change')}>Сменить учебное заведение</button>
              {latest && (latest.status === 'rejected' || latest.status === 'withdrawn') && latest.kind !== 'join' && <button className="cabinet-button cabinet-button-secondary" onClick={() => newRequest(latest.kind, latest)}>Подать новую заявку</button>}
            </> : <button className="cabinet-button" onClick={() => newRequest('join', latest?.kind === 'join' && latest.status !== 'approved' ? latest : undefined)}>{latest ? 'Подать новую заявку' : 'Подать заявку'}</button>)}
          {!!applications.length && <button className="cabinet-button cabinet-button-secondary" onClick={() => setHistory(true)}>История заявок</button>}
        </div>
      </section>
    </div>
    {nameOpen && <EditNameDialog user={user} close={() => setNameOpen(false)} changed={onChanged} onUnauthorized={onUnauthorized} />}
    {request && <Dialog title={request.initial?.status === 'pending' ? 'Изменение заявки' : kindNames[request.kind]} busy={requestBusy} close={() => setRequest(undefined)} className="cabinet-dialog">
      <InstitutionStep onBusyChange={setRequestBusy} dialog kind={request.kind} initial={request.initial} session={session} busy={false} message="" onLogout={onUnauthorized} onUnauthorized={onUnauthorized} onClose={() => setRequest(undefined)} onSubmitted={async () => { await onChanged(); setRequest(undefined) }} />
    </Dialog>}
    {history && !selected && <Dialog title="История заявок" busy={false} close={() => setHistory(false)} className="cabinet-dialog">{applications.map(a => <button key={a.id} className="application-history-row" onClick={() => setDetails(a.id)}><span><strong>{kindNames[a.kind]}</strong><small>{a.institution.name} · {applicationDate(a.createdAt)}</small></span><ApplicationStatus application={a} /></button>)}</Dialog>}
    {selected && <Dialog title="Детали заявки" busy={withdrawing} close={() => setDetails(undefined)} className="cabinet-dialog"><ApplicationDetails application={selected} />
      {error && <p className="adm-error" role="alert">{error}</p>}
      {selected.status === 'pending' && <div className="cabinet-dialog-actions"><button className="cabinet-button cabinet-button-secondary" disabled={withdrawing} onClick={() => newRequest(selected.kind, selected)}>Изменить</button><button className="cabinet-button cabinet-button-secondary application-danger" disabled={withdrawing} onClick={() => void withdraw()}>Подтвердить отзыв заявки</button></div>}
    </Dialog>}
  </>
}
