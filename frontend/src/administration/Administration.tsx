import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { ApiError, type Institution } from '../account'
import { adminApi, memberName, roleNames, scopeName, type Entry, type Member, type MemberSummary, type Role } from './api'
import { Dialog } from '../Dialog'
import { RoleFields } from './Dialog'
import AssistantsList from './AssistantsList'
import MembersList from './MembersList'
import MemberPicker, { MemberIdentity } from './MemberPicker'
import { GroupReviewers } from './ApplicationsQueue'
import './administration.css'

type Tab = 'groups' | 'people' | 'assistants'
type DialogKind = 'group' | 'enroll' | 'invite' | 'remove' | 'exclude' | 'grant' | 'revoke'
interface Modal { kind: DialogKind; person?: MemberSummary; role?: Role }
interface Props {
  institution: Institution; email: string; admin: boolean
  onAccessChange: (status: 401 | 403) => void
}
const dialogTitles: Record<DialogKind, string> = {
  group: 'Создать группу', enroll: 'Добавить в группу', invite: 'Добавить в заведение',
  remove: 'Прекратить членство', exclude: 'Исключить из группы', grant: 'Назначить роль', revoke: 'Снять роль',
}
const feedback: Record<DialogKind, string> = {
  group: 'Группа создана.', enroll: 'Участник добавлен в группу.', invite: 'Участник добавлен в заведение.',
  remove: 'Членство в заведении прекращено.', exclude: 'Участник исключен из группы.',
  grant: 'Роль назначена.', revoke: 'Роль снята.',
}

export default function Administration({ institution, email, admin, onAccessChange }: Props) {
  const [tab, setTab] = useState<Tab>(admin ? 'groups' : 'assistants')
  const [groups, setGroups] = useState<Entry[]>([])
  const [disciplines, setDisciplines] = useState<Entry[]>([])
  const [group, setGroup] = useState<Entry | null>(null)
  const [roster, setRoster] = useState<Member[]>([])
  const [member, setMember] = useState<Member | null>(null)
  const [membersVersion, setMembersVersion] = useState(0)
  const [assistantsVersion, setAssistantsVersion] = useState(0)
  const [disciplineId, setDisciplineId] = useState(0)
  const [modal, setModal] = useState<Modal | null>(null)
  const [inviteCandidate, setInviteCandidate] = useState<MemberSummary | null>(null)
  const [notice, setNotice] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [ready, setReady] = useState(false)
  const [query, setQuery] = useState('')
  const controller = useRef<AbortController | null>(null)
  const locked = useRef(false)
  const memberCard = useRef<HTMLElement>(null)
  const accessChange = useRef(onAccessChange)
  accessChange.current = onAccessChange
  type Api = ReturnType<typeof adminApi>

  const run = useCallback(async (work: (api: Api) => Promise<void>, missing = 'Запись больше недоступна. Откройте раздел заново.') => {
    const signal = controller.current?.signal
    if (!signal || signal.aborted || locked.current) return
    locked.current = true
    setBusy(true)
    setError('')
    setNotice('')
    try {
      await work(adminApi(institution.id, signal))
    } catch (e) {
      if (signal.aborted) return
      if (e instanceof ApiError && (e.status === 401 || e.status === 403)) {
        accessChange.current(e.status)
        return
      }
      let message = 'Не удалось выполнить запрос. Проверьте соединение и повторите.'
      if (e instanceof ApiError) {
        if (e.status === 400) message = 'Проверьте введенные данные.'
        if (e.status === 404) message = missing
        if (e.status === 409) message = e.detail || 'Запись конфликтует с текущими данными.'
      }
      setError(message)
    } finally {
      if (!signal.aborted) { locked.current = false; setBusy(false) }
    }
  }, [institution.id])

  const load = useCallback(() => run(async api => {
    const [items, subjects] = await Promise.all([
      admin ? api.groups() : [], api.disciplines(),
    ])
    setGroups(items)
    setDisciplines(subjects)
    setDisciplineId(subjects[0]?.id ?? 0)
    setReady(true)
  }), [admin, run])

  useEffect(() => {
    const control = new AbortController()
    controller.current = control
    locked.current = false
    void load()
    return () => control.abort()
  }, [load])

  useEffect(() => {
    memberCard.current?.focus()
  }, [member?.id])

  const selectedSubject = disciplines.find(d => d.id === disciplineId)
  const title = tab === 'groups' ? (group?.name ?? 'Группы') : tab === 'people' ? 'Участники' : 'Ассистенты'
  const scope = (role: Role) => scopeName(role, groups, disciplines, institution.name)
  function navigate(next: Tab) {
    setTab(next)
    setGroup(null)
    setMember(null)
    setRoster([])
    setModal(null)
    setQuery('')
    setError('')
    setNotice('')
  }
  function open(value: Modal) { setModal(value); setInviteCandidate(null); setError(''); setNotice('') }
  function showGroup(item: Entry) {
    void run(async api => {
      const people = await api.roster(item.id)
      setGroup(item)
      setRoster(people)
      setQuery('')
    })
  }
  function showPerson(person: MemberSummary) {
    void run(async api => {
      const roles = await api.roles(person.id)
      if (tab !== 'people') navigate('people')
      setMember({ ...person, roles })
    })
  }
  function lookup(person: MemberSummary | null) {
    setMember(null)
    setError('')
    setNotice('')
    if (person) void run(async api => setMember(await api.lookup(person.email)), 'Участник больше недоступен.')
  }
  function submitDialog(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!modal) return
    const data = new FormData(event.currentTarget)
    const value = (key: string) => String(data.get(key) ?? '').trim()
    const person = modal.person
    if ((modal.kind === 'invite' || modal.kind === 'enroll') && !inviteCandidate) return
    const missing = modal.kind === 'invite' || modal.kind === 'enroll'
      ? 'Учетная запись не найдена. Повторите поиск пользователя StudApp.'
      : modal.kind === 'grant' && value('group') ? 'Сначала добавьте участника в выбранную группу.' : undefined
    void run(async api => {
      let result = feedback[modal.kind]
      switch (modal.kind) {
        case 'group': {
          const item = await api.create(value('name'))
          setGroups(prev => [...prev, item].sort((a, b) => a.name.localeCompare(b.name, 'ru')))
          setGroup(item)
          setRoster([])
          setQuery('')
          break
        }
        case 'enroll':
          if (!group) return
          const enrolled = await api.add(inviteCandidate!.email, group.id)
          if (roster.some(p => p.id === enrolled.id)) result = 'Участник уже в этой группе.'
          setRoster(await api.roster(group.id))
          break
        case 'invite':
          setMember(await api.add(inviteCandidate!.email))
          setMembersVersion(version => version + 1)
          break
        case 'remove':
          if (!person) return
          await api.remove(person.id)
          if (person.email === email) {
            accessChange.current(403)
            return
          }
          setMember(null)
          setMembersVersion(version => version + 1)
          break
        case 'exclude':
          if (!person || !group) return
          await api.remove(person.id, group.id)
          setRoster(await api.roster(group.id))
          break
        case 'grant':
        case 'revoke': {
          if (!person) return
          const role: Role = modal.role ?? { name: value('role') as Role['name'] }
          if (value('group')) role.groupId = Number(value('group'))
          if (value('discipline')) role.disciplineId = Number(value('discipline'))
          if (modal.kind === 'grant') await api.grant(person.id, role)
          else await api.revoke(person.id, role)
          if (admin) {
            setMember({ ...person, roles: await api.roles(person.id) })
          } else {
            setMember(null)
            setAssistantsVersion(version => version + 1)
          }
          break
        }
      }
      setNotice(result)
      setModal(null)
    }, missing)
  }
  const tabs: [Tab, string][] = admin ? [
    ['groups', 'Группы'], ['people', 'Участники'],
  ] : [['assistants', 'Ассистенты']]
  const visibleGroups = groups.filter(g => g.name.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase()))
  const assistant: Role = { name: 'assistant', disciplineId }

  return <div className="adm-layout">
    <main className="adm-main">
      <section className="adm-content">
        <header className="adm-bar">
          <h1>{admin ? 'Группы и роли' : 'Ассистенты дисциплин'}</h1>
          <nav className="adm-tabs" aria-label="Администрирование">{tabs.map(([key, text]) =>
            <button type="button" key={key} disabled={busy} onClick={() => navigate(key)} aria-current={tab === key ? 'page' : undefined}>{text}</button>)}</nav>
        </header>
        <div className="adm-heading"><div>{group && <button className="adm-link" disabled={busy} onClick={() => navigate('groups')}>← Группы</button>}
          <h2>{title}</h2></div>
          {ready && tab === 'groups' && <button className="adm-action" disabled={busy}
            onClick={() => open({ kind: group ? 'enroll' : 'group' })}><span className="adm-plus" aria-hidden="true">+</span>{group ? 'Добавить в группу' : 'Создать группу'}</button>}
          {ready && tab === 'people' && <button className="adm-action" disabled={busy} onClick={() => open({ kind: 'invite' })}><span className="adm-plus" aria-hidden="true">+</span>Добавить в заведение</button>}
        </div>
        {error && !modal && <p className="adm-error" role="alert">{error}</p>}
        {notice && <p className="adm-success" role="status">{notice}</p>}
        {!ready && (error ? <button className="adm-outline" onClick={() => void load()}>Повторить загрузку</button> : <p className="adm-empty adm-card" role="status">Загрузка…</p>)}
        {ready && <fieldset className="adm-work" disabled={busy}>
          {tab === 'groups' && !group && <section className="adm-card">
            <header className="adm-cardhead"><h2>Список групп <small>{groups.length}</small></h2>
              <input aria-label="Поиск группы" value={query} onChange={e => setQuery(e.target.value)} placeholder="Найти группу" type="search" /></header>
            {visibleGroups.map(g => <button className="adm-row adm-group" onClick={() => showGroup(g)} key={g.id}>
              <span className="adm-symbol" aria-hidden="true"><svg viewBox="0 0 24 24"><circle cx="9" cy="8" r="3" /><path d="M3 19v-1a6 6 0 0 1 12 0v1M16 5.2a3 3 0 0 1 0 5.6M18 14a5 5 0 0 1 3 4v1" /></svg></span>
              <strong>{g.name}</strong><svg className="adm-chevron" viewBox="0 0 24 24" aria-hidden="true"><path d="m9 6 6 6-6 6" /></svg></button>)}
            {!visibleGroups.length && <p className="adm-empty">{groups.length ? 'Группы по запросу не найдены.' : 'В заведении пока нет групп.'}</p>}
          </section>}
          {tab === 'groups' && group && <GroupReviewers institutionId={institution.id} group={group} onAccessChange={onAccessChange} />}
          {tab === 'groups' && group && <section className="adm-card"><header className="adm-cardhead"><h2>Состав группы <small>{roster.length}</small></h2></header>
            {roster.map(p => <div className="adm-row" key={p.id}><div className="adm-grow"><button className="adm-person" onClick={() => showPerson(p)}><MemberIdentity member={p} /></button>
              <div className="adm-tags">{p.roles.map(r => <span key={JSON.stringify(r)}>{roleNames[r.name]} · {scope(r)}</span>)}</div></div>
              <button className="adm-link adm-danger" onClick={() => open({ kind: 'exclude', person: p })} aria-label={'Исключить из группы ' + p.email}>Исключить</button></div>)}
            {!roster.length && <p className="adm-empty">В этой группе пока нет участников.</p>}
          </section>}
          {(tab === 'people' || tab === 'assistants') && <>
            <section className="adm-card adm-inset">
              {tab === 'assistants' && <label>Дисциплина<select value={disciplineId} onChange={e => {
                setDisciplineId(Number(e.target.value)); setMember(null); setNotice(''); setError('')
              }}>{disciplines.map(d => <option value={d.id} key={d.id}>{d.name}</option>)}</select></label>}
              {tab === 'assistants' && !selectedSubject ? <p>У вас пока нет назначенных дисциплин.</p> :
                <MemberPicker key={tab + '/' + disciplineId} institutionId={institution.id} scope="members" label="Поиск участника"
                  selected={member} onChange={lookup} disabled={busy} onAccessChange={onAccessChange} />}
            </section>
            {member && <section className="adm-card" tabIndex={-1} ref={memberCard}><header className="adm-cardhead"><h2>{memberName(member)}</h2>
              {admin && <button className="adm-outline" onClick={() => open({ kind: 'grant', person: member })}>Назначить роль</button>}</header>
              {admin ? <>
                {member.roles.map(r => <div className="adm-row" key={JSON.stringify(r)}>
                  <div className="adm-grow"><strong>{roleNames[r.name]}</strong><div className="adm-muted">{scope(r)}</div></div>
                  <button className="adm-link adm-danger" onClick={() => open({ kind: 'revoke', person: member, role: r })}>Снять роль</button></div>)}
                {!member.roles.length && <p className="adm-empty">Роли пока не назначены.</p>}
                <footer><button className="adm-link adm-danger" onClick={() => open({ kind: 'remove', person: member })}>Прекратить членство в заведении</button></footer>
              </> : <div className="adm-row adm-wrap"><button className="adm-action" onClick={() => open({ kind: 'grant', person: member, role: assistant })}>Назначить ассистентом</button></div>}
            </section>}
            {tab === 'people' && <MembersList key={membersVersion} institutionId={institution.id}
              onSelect={showPerson} onAccessChange={onAccessChange} />}
            {tab === 'assistants' && selectedSubject && <AssistantsList
              key={`${institution.id}/${selectedSubject.id}/${assistantsVersion}`}
              institutionId={institution.id} disciplineId={selectedSubject.id}
              onRemove={person => open({ kind: 'revoke', person, role: assistant })} onAccessChange={onAccessChange} />}
          </>}
        </fieldset>}
      </section>
    </main>
    {modal && <Dialog title={dialogTitles[modal.kind]} className="adm-management-dialog" busy={busy} close={() => {setModal(null); setError('')}}>
      <form onSubmit={submitDialog}><fieldset disabled={busy}>
        {(modal.kind === 'enroll' || modal.kind === 'invite') && <MemberPicker institutionId={institution.id} scope="invite" label="Поиск участника" selected={inviteCandidate}
          onChange={setInviteCandidate} disabled={busy} onAccessChange={onAccessChange} />}
        {modal.kind === 'group' && <label>Название группы<input name="name" required maxLength={100} autoFocus /></label>}
        {modal.person && <p className="adm-target">{memberName(modal.person)}</p>}
        {modal.kind === 'grant' && !modal.role && <RoleFields groups={groups} disciplines={disciplines} />}
        {modal.role && <p>{roleNames[modal.role.name]} · {scope(modal.role)}</p>}
        {modal.kind === 'remove' && <p>Участник потеряет доступ к заведению «{institution.name}» и всем своим ролям в нем.</p>}
        {modal.kind === 'exclude' && <p>Участник покинет группу «{group?.name}» и потеряет роли, назначенные в этой группе.</p>}
        {modal.kind === 'enroll' && <p>Группа: {group?.name}</p>}
        {error && <p role="alert" className="adm-error">{error}</p>}
        <div className="adm-dialog-actions"><button type="button" className="adm-outline" onClick={() => {setModal(null); setError('')}}>Отмена</button>
          <button disabled={busy || ((modal.kind === "invite" || modal.kind === "enroll") && !inviteCandidate)} className={modal.kind === 'remove' || modal.kind === 'exclude' || modal.kind === 'revoke' ? 'adm-action adm-danger' : 'adm-action'}>{busy ? 'Сохранение…' : dialogTitles[modal.kind]}</button></div>
      </fieldset></form>
    </Dialog>}
  </div>
}
