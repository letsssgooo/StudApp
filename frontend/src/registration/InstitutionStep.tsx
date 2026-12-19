import { useRef, useState, type FormEvent } from 'react'
import { ApiError, type Institution, type Session } from '../account'
import { Notice } from '../Screens'
import { primaryRoleNames, readApplications, submitApplication, updateApplication, type Application, type ApplicationKind, type ApplicationInput, type PrimaryRole } from './api'
import CatalogPicker from './CatalogPicker'

interface Props {
  onUnauthorized: () => void
  onLogout: () => void
  onSubmitted: () => Promise<void>
  busy: boolean
  message: string
  kind?: ApplicationKind
  initial?: Application
  session?: Session
  dialog?: boolean
  onClose?: () => void
  onBusyChange?: (busy: boolean) => void
}

export default function InstitutionStep({ onUnauthorized, onLogout, onSubmitted, busy, message, kind = "join", initial, session, dialog, onClose, onBusyChange }: Props) {
  const [institution, setInstitution] = useState<Institution | undefined>(kind === "group_change" ? session?.currentInstitution ?? undefined : initial?.institution)
  const [role, setRole] = useState<PrimaryRole | ''>(kind === 'group_change' ? 'student' : initial?.role ?? '')
  const [group, setGroup] = useState<Institution | undefined>(initial?.group)
  const [disciplines, setDisciplines] = useState<Institution[]>(initial?.disciplines ?? [])
  const [position, setPosition] = useState(initial?.position ?? '')
  const [comment, setComment] = useState(initial?.comment ?? '')
  const [sourceGroup, setSourceGroup] = useState(initial?.sourceGroup?.id ?? (session?.studyGroups?.length === 1 ? session.studyGroups[0].id : 0))
  const [formError, setFormError] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const working = useRef(false)

  function chooseInstitution(value: Institution[]) {
    setInstitution(value[0])
    setGroup(undefined)
    setDisciplines([])
    setFormError('')
  }

  function chooseRole(value: PrimaryRole | '') {
    setRole(value)
    setGroup(undefined)
    setDisciplines([])
    setPosition('')
    setComment('')
    setFormError('')
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (working.current || busy) return
    if (!institution || !role || (role === 'student' && !group) || (role === 'teacher' && !disciplines.length) || (role === 'admin' && !position.trim())) {
      setFormError('Заполните все обязательные сведения для выбранной роли.')
      return
    }
    if (kind === 'group_change' && session?.studyGroups?.length && !sourceGroup) {
      setFormError('Выберите исходную группу.'); return
    }
    const input: ApplicationInput = { institutionId: institution.id, role, kind }
    if (kind === 'group_change' && sourceGroup) input.sourceGroupId = sourceGroup
    if (initial?.status === 'pending') input.version = initial.version
    if (role === 'student') input.groupId = group?.id
    if (role === 'teacher') input.disciplineIds = disciplines.map(item => item.id)
    if (role === 'admin') { input.position = position.trim(); input.comment = comment.trim() }
    working.current = true
    setSubmitting(true)
    onBusyChange?.(true)
    setFormError('')
    try {
      try {
        if (initial?.status === "pending") await updateApplication(initial.id, input)
        else await submitApplication(input)
      } catch (error) {
        if (!(error instanceof ApiError) || error.status !== 409) throw error
        // Если ответ на первую отправку потерян, повторно читаем уже сохраненную заявку.
        const existing = await readApplications()
        const matching = existing.some(item => item.status === 'pending' &&
          (initial?.status !== 'pending' || item.id === initial.id) && item.kind === input.kind &&
          item.institution.id === input.institutionId && item.role === input.role &&
          item.group?.id === input.groupId && item.sourceGroup?.id === input.sourceGroupId &&
          (item.position ?? '') === (input.position ?? '') && (item.comment ?? '') === (input.comment ?? '') &&
          JSON.stringify(item.disciplines.map(d => d.id).sort()) === JSON.stringify([...(input.disciplineIds ?? [])].sort()))
        if (!matching) throw error
      }
      await onSubmitted()
    } catch (error) {
      if (error instanceof ApiError && error.status === 401) onUnauthorized()
      else setFormError(error instanceof ApiError && error.status === 404
        ? 'Выбранные учебные данные изменились. Выберите заведение и сведения заново.'
        : error instanceof ApiError && (error.status === 400 || error.status === 409)
          ? error.status === 409 ? 'Данные изменились. Закройте форму и обновите кабинет перед повторной отправкой.' : error.detail || 'Проверьте данные заявки.'
          : 'Не удалось отправить заявку. Проверьте подключение и повторите.')
    } finally {
      working.current = false
      setSubmitting(false)
      onBusyChange?.(false)
    }
  }

  const disabled = busy || submitting
  return <>
    {!dialog && <><p className="auth-step">Шаг 2 из 2</p><h1>Учебное заведение</h1><p className="intro">Выберите заведение и роль, чтобы отправить заявку на подключение.</p></>}
    <form onSubmit={submit}>
      {kind === "group_change" ? <><p>{institution?.name}</p>{!!session?.studyGroups?.length && <label>Исходная группа<select value={sourceGroup} disabled={disabled} onChange={e => setSourceGroup(Number(e.target.value))} required><option value={0}>Выберите группу</option>{session.studyGroups.map(g => <option key={g.id} value={g.id}>{g.name}</option>)}</select></label>}</> : <CatalogPicker label="Учебное заведение" placeholder="Поиск по названию" path="institutions"
        selected={institution ? [institution] : []} onChange={chooseInstitution} disabled={disabled} onUnauthorized={onUnauthorized} />}
      {institution && <>
        {kind !== "group_change" && <><label htmlFor="primary-role">Роль</label>
        <select id="primary-role" required disabled={disabled} value={role} onChange={event => chooseRole(event.target.value as PrimaryRole | '')}>
          <option value="" disabled>Выберите роль</option>
          {Object.entries(primaryRoleNames).map(([value, name]) => <option key={value} value={value}>{name}</option>)}
        </select></>}
        {role === 'student' && <CatalogPicker key={'group-' + institution.id} label="Учебная группа" placeholder="Поиск группы"
          emptyHint="Если вашей группы нет в списке, обратитесь к администрации заведения."
          path={'institutions/' + institution.id + '/groups'} selected={group ? [group] : []} onChange={items => { setGroup(items[0]); setFormError('') }}
          disabled={disabled} onUnauthorized={onUnauthorized} />}
        {role === 'teacher' && <CatalogPicker key={'disciplines-' + institution.id} label="Дисциплины" placeholder="Поиск дисциплины"
          path={'institutions/' + institution.id + '/disciplines'} selected={disciplines} onChange={items => { setDisciplines(items); setFormError('') }} multiple
          disabled={disabled} onUnauthorized={onUnauthorized} />}
        {role === 'admin' && <>
          <label htmlFor="admin-position">Должность</label>
          <input id="admin-position" maxLength={100} required value={position} readOnly={disabled} onChange={event => setPosition(event.target.value)} />
          <label htmlFor="admin-comment">Комментарий (необязательно)</label>
          <textarea id="admin-comment" maxLength={500} rows={3} value={comment} readOnly={disabled} onChange={event => setComment(event.target.value)} />
        </>}
      </>}
      <Notice message={formError || message} />
      <div className={dialog ? "cabinet-dialog-actions" : undefined}>
        {dialog && <button type="button" className="cabinet-button cabinet-button-secondary" disabled={disabled} onClick={onClose}>Отмена</button>}
        <button className={dialog ? "cabinet-button" : "primary"} disabled={disabled || !institution || !role || (kind === 'institution_change' && institution.id === session?.currentInstitution?.id)}>{submitting ? 'Сохраняем…' : initial?.status === 'pending' ? 'Сохранить заявку' : 'Отправить заявку'}</button>
      </div>
    </form>
    {!dialog && <button className="logout" disabled={disabled} onClick={onLogout}>Выйти</button>}
  </>
}
