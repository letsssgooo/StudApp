import { useCallback, useEffect, useRef, useState } from 'react'
import { ApiError, type Institution } from '../account'
import { Dialog } from '../Dialog'
import { ApplicationDetails, ApplicationStatus, applicantName, applicationDate } from '../registration/ApplicationDetails'
import { primaryRoleNames, statusNames, type Application, type Reviewer } from '../registration/api'
import CatalogPicker from '../registration/CatalogPicker'
import { adminApi } from './api'

type Access = (status: 401 | 403) => void
function errorText(e: unknown) {
  return e instanceof ApiError && e.status === 409 ? e.detail || 'Данные заявки изменились. Откройте ее заново.' :
    e instanceof ApiError && e.status === 403 ? 'Недостаточно полномочий для этой операции.' :
    e instanceof ApiError && e.status === 400 ? 'Проверьте введенные данные.' :
    'Не удалось выполнить запрос. Повторите попытку.'
}
function useReviewerSearch(load: (q: string, signal: AbortSignal) => Promise<Reviewer[]>, onAccessChange: Access) {
  const [query, setQuery] = useState('')
  const [items, setItems] = useState<Reviewer[]>([])
  const [error, setError] = useState('')
  useEffect(() => {
    const controller = new AbortController()
    const timer = setTimeout(() => {
      load(query.trim(), controller.signal).then(result => setItems(result ?? [])).catch(e => {
        if (controller.signal.aborted) return
        if (e instanceof ApiError && e.status === 401) onAccessChange(401)
        else setError(errorText(e))
      })
    }, 180)
    return () => { clearTimeout(timer); controller.abort() }
  }, [query, load, onAccessChange])
  return { query, setQuery, items, error }
}

export function GroupReviewers({ institutionId, group, onAccessChange }: { institutionId: number; group: Institution; onAccessChange: Access }) {
  const [open, setOpen] = useState(false)
  const [selected, setSelected] = useState<Reviewer[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [loaded, setLoaded] = useState(false)
  const load = useCallback(async (q: string, signal: AbortSignal) => {
    const result = await adminApi(institutionId, signal).groupReviewers(group.id, q)
    return result.items
  }, [institutionId, group.id])
  useEffect(() => {
    const c = new AbortController()
    adminApi(institutionId, c.signal).groupReviewers(group.id, '').then(result => {setSelected(result.selected ?? []);setLoaded(true)}).catch(e => {
      if (!c.signal.aborted) { if (e instanceof ApiError && e.status === 401) onAccessChange(401); else setError(errorText(e)) }
    })
    return () => c.abort()
  }, [institutionId, group.id, onAccessChange])
  async function save(next: Reviewer[]) {
    setBusy(true); setError('')
    try { await adminApi(institutionId, new AbortController().signal).setGroupReviewers(group.id, next.map(x => x.id)); setSelected(next); setOpen(false) }
    catch (e) { if (e instanceof ApiError && e.status === 401) onAccessChange(401); else setError(errorText(e)) }
    finally { setBusy(false) }
  }
  return <section className="adm-card"><header className="adm-cardhead"><h2>Ответственные за заявки</h2><button className="adm-outline" disabled={!loaded} onClick={() => setOpen(true)}>Настроить</button></header>
    {selected.map(p => <div key={p.id} className="adm-row"><div><strong>{p.name}</strong><div className="adm-muted">{p.email}</div></div></div>)}
    {!selected.length && <p className="adm-empty">Заявки рассматривает администрация заведения.</p>}
    {error && <p role="alert" className="adm-error">{error}</p>}
    {open && <ReviewerDialog initial={selected} load={load} busy={busy} save={save} close={() => setOpen(false)} onAccessChange={onAccessChange} multiple error={error} />}
  </section>
}

function ReviewerDialog({ load, initial, busy, save, close, onAccessChange, multiple, error, filter }: {
  load: (q: string, signal: AbortSignal) => Promise<Reviewer[]>; initial: Reviewer[]; busy: boolean; save: (values: Reviewer[]) => Promise<void>; close: () => void; onAccessChange: Access; multiple?: boolean; error: string; filter?: boolean
}) {
  const [selected, setSelected] = useState(initial)
  const search = useReviewerSearch(load, onAccessChange)
  return <Dialog title={filter ? 'Фильтр по ответственному' : multiple ? 'Ответственные за группу' : 'Назначить ответственного'} busy={busy} close={close} className="cabinet-dialog">
    <label>Поиск по ФИО или email<input type="search" value={search.query} onChange={e => search.setQuery(e.target.value)} disabled={busy} /></label>
    <div className="application-reviewer-list">{selected.map(p => <button key={p.id} className="adm-outline" disabled={busy} onClick={() => setSelected(prev => prev.filter(x => x.id !== p.id))}>{p.name} ×</button>)}</div>
    {search.items.filter(p => !selected.some(x => x.id === p.id)).map(p => <button key={p.id} className="application-history-row" disabled={busy} onClick={() => setSelected(prev => multiple ? [...prev,p] : [p])}><span><strong>{p.name}</strong><small>{p.email}</small></span><span>+</span></button>)}
    {!multiple && <button className="adm-link" disabled={busy} onClick={() => setSelected([])}>{filter ? "Все ответственные" : "Вернуть автоматическое распределение"}</button>}
    {(error || search.error) && <p className="adm-error" role="alert">{error || search.error}</p>}
    <div className="cabinet-dialog-actions"><button className="cabinet-button cabinet-button-secondary" disabled={busy} onClick={close}>Отмена</button><button className="cabinet-button" disabled={busy} onClick={() => void save(selected)}>Сохранить</button></div>
  </Dialog>
}

export default function ApplicationsQueue({ institution, admin, userId, onAccessChange, onCount }: { institution: Institution; admin: boolean; userId: number; onAccessChange: Access; onCount: (count: number) => void }) {
  const [query, setQuery] = useState('')
  const [status, setStatus] = useState('pending')
  const [role, setRole] = useState('')
  const [group, setGroup] = useState<Institution>()
  const [personal, setPersonal] = useState(false)
  const [filterReviewer, setFilterReviewer] = useState<Reviewer>()
  const [filterOpen,setFilterOpen]=useState(false)
  const [groupOpen,setGroupOpen]=useState(false)
  const loadCandidates=useCallback((q:string, signal:AbortSignal)=>adminApi(institution.id,signal).reviewerCandidates(q),[institution.id])
  const [items, setItems] = useState<Application[]>([])
  const [next, setNext] = useState<number>()
  const [detail, setDetail] = useState<Application>()
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [loading, setLoading] = useState(false)
  const [revision, setRevision] = useState(0)
  const [comment, setComment] = useState('')
  const [rejecting, setRejecting] = useState(false)
  const [assigning, setAssigning] = useState(false)
  const serial = useRef(0)
  const pendingRef = useRef(false)
  const load = useCallback(async (after: number | undefined, signal: AbortSignal) => {
    const id = ++serial.current
    const params = new URLSearchParams({ q: query.trim(), status, role })
    if (group) params.set('groupId', String(group.id))
    if (personal) params.set('reviewerId', String(userId))
    else if (filterReviewer) params.set('reviewerId',String(filterReviewer.id))
    if (after) params.set('after', String(after))
    setLoading(true)
    try {
      const result = await adminApi(institution.id, signal).applications(params)
      if (id !== serial.current || signal.aborted) return
      setItems(prev => after ? [...prev, ...(result.items ?? [])] : result.items ?? [])
      setNext(result.nextAfter); onCount(result.pendingCount)
    } catch (e) {
      if (signal.aborted || id !== serial.current) return
      if (e instanceof ApiError && (e.status === 401 || e.status === 403)) onAccessChange(e.status)
      else setError(errorText(e))
    } finally { if (id === serial.current && !signal.aborted) setLoading(false) }
  }, [query,status,role,group,personal,filterReviewer,userId,institution.id,onCount,onAccessChange])
  useEffect(() => {
    const c = new AbortController()
    setItems([]);setNext(undefined)
    const timer = setTimeout(() => void load(undefined,c.signal), 150)
    return () => { clearTimeout(timer); c.abort(); serial.current++ }
  }, [load, revision])
  async function open(id: number) {
    if (pendingRef.current) return
    pendingRef.current=true;setBusy(true);setError('');setComment('');setRejecting(false)
    try { setDetail(await adminApi(institution.id,new AbortController().signal).application(id)) }
    catch(e) { if (e instanceof ApiError && e.status === 401) onAccessChange(401);else setError(errorText(e)) }
    finally {setBusy(false);pendingRef.current=false}
  }
  async function mutate(status: 'approved' | 'rejected') {
    if (!detail || pendingRef.current || status === 'rejected' && !comment.trim()) return
    pendingRef.current=true;setBusy(true);setError('')
    try { await adminApi(institution.id,new AbortController().signal).decide(detail,status,comment.trim());setDetail(undefined);setRevision(x=>x+1) }
    catch(e) {
      if(e instanceof ApiError && e.status===401) onAccessChange(401)
      else {setError(errorText(e)); if(e instanceof ApiError&&(e.status===409||e.status===403)){setDetail(undefined);setRevision(x=>x+1)}}
    } finally {setBusy(false);pendingRef.current=false}
  }
  const loadReviewers=useCallback((q:string,signal:AbortSignal)=>adminApi(institution.id,signal).applicationReviewers(detail!.id,q),[institution.id,detail?.id])
  async function assign(values: Reviewer[]) {
    if(!detail || pendingRef.current)return
    pendingRef.current=true;setBusy(true);setError('')
    const api=adminApi(institution.id,new AbortController().signal)
    try { await api.assign(detail,values[0]?.id ?? null);setAssigning(false);setDetail(await api.application(detail.id));setRevision(x=>x+1) }
    catch(e){if(e instanceof ApiError&&e.status===401)onAccessChange(401);else setError(errorText(e))}
    finally{setBusy(false);pendingRef.current=false}
  }
  return <div className="application-queue">
    <section className="adm-card application-filters">
      {admin && <div className="application-queue-tabs"><button className={!personal?'adm-action':'adm-outline'} onClick={()=>setPersonal(false)}>Все заявки</button><button className={personal?'adm-action':'adm-outline'} onClick={()=>{setFilterReviewer(undefined);setPersonal(true)}}>Назначенные мне</button></div>}
      <div className="application-filter-grid"><label>Поиск<input type="search" placeholder="ФИО, email или группа" value={query} onChange={e=>setQuery(e.target.value)} /></label><label>Статус<select value={status} onChange={e=>setStatus(e.target.value)}><option value="">Все статусы</option>{Object.entries(statusNames).map(([v,n])=><option key={v} value={v}>{n}</option>)}</select></label>
        <label>Роль<select value={role} onChange={e=>setRole(e.target.value)}><option value="">Все роли</option>{Object.entries(primaryRoleNames).map(([v,n])=><option key={v} value={v}>{n}</option>)}</select></label>
        <div className="application-group-filter"><span>Учебная группа</span><button className="adm-outline" aria-expanded={groupOpen} onClick={()=>setGroupOpen(x=>!x)}>{group?.name ?? 'Все группы'} ▾</button>
          {groupOpen && <div className="application-group-popover"><button className="adm-link" onClick={()=>{setGroup(undefined);setGroupOpen(false)}}>Все группы</button>
            <CatalogPicker label="Учебная группа" placeholder="Найти группу" path={'institutions/'+institution.id+'/groups'} selected={group?[group]:[]} onChange={g=>{setGroup(g[0]);if(g.length)setGroupOpen(false)}} disabled={false} onUnauthorized={()=>onAccessChange(401)} /></div>}
        </div>
      </div>
      {admin&&!personal&&<div className="application-reviewer-list"><button className="adm-outline" onClick={()=>setFilterOpen(true)}>{filterReviewer?.name ?? 'Все ответственные'}</button>{filterReviewer&&<button className="adm-link" onClick={()=>setFilterReviewer(undefined)}>Сбросить</button>}</div>}
    </section>
    {filterOpen&&<ReviewerDialog filter load={loadCandidates} initial={filterReviewer?[filterReviewer]:[]} busy={false} save={async values=>{setFilterReviewer(values[0]);setFilterOpen(false)}} close={()=>setFilterOpen(false)} error="" onAccessChange={onAccessChange}/>}
    {error&&!detail&&<p className="adm-error" role="alert">{error}</p>}
    <section className="adm-card"><header className="adm-cardhead"><h2>Список заявок</h2></header>
      {items.map(a=><button key={a.id} className="application-queue-row" disabled={busy} onClick={()=>void open(a.id)}>
        <span className="application-avatar">{(a.applicant?.lastName||'?')[0]}{(a.applicant?.firstName||'')[0]}</span><span className="application-person"><strong>{applicantName(a)}</strong><small>{a.applicant.email}</small><small>{primaryRoleNames[a.role]}{a.group?' · '+a.group.name:''}</small><small>{a.assignedReviewer?.name || (a.groupRouted?'Ответственные группы':'Администрация')}</small></span><span className="application-row-status"><ApplicationStatus application={a}/><small>{applicationDate(a.createdAt)}</small></span><span aria-hidden="true">›</span>
      </button>)}
      {!items.length&&<p className="adm-empty">{loading?'Загрузка…':'Заявок по выбранным фильтрам нет.'}</p>}
      {next&&<button className="adm-outline application-more" disabled={loading} onClick={()=>void load(next,new AbortController().signal)}>Показать больше</button>}
    </section>
    {detail&&!assigning&&<Dialog title={'Заявка №'+detail.id} close={()=>{setDetail(undefined);setError('')}} busy={busy} closeOnBackdrop animateClose className="application-drawer cabinet-dialog">
      <ApplicationDetails application={detail} reviewer />
      {error&&<p className="adm-error" role="alert">{error}</p>}
      {detail.status==='pending'&&detail.applicant.id!==userId&&<div className="application-decision">
        {admin&&<button className="adm-outline" disabled={busy} onClick={()=>{setAssigning(true);setError('')}}>Назначить ответственного</button>}
        <label>{rejecting?'Причина отклонения':'Комментарий (необязательно)'}<textarea value={comment} maxLength={500} onChange={e=>setComment(e.target.value)} rows={3} disabled={busy}/></label>
        <div className="cabinet-dialog-actions">{rejecting?<><button className="cabinet-button cabinet-button-secondary" disabled={busy} onClick={()=>setRejecting(false)}>Отмена</button><button className="cabinet-button application-danger" disabled={busy||!comment.trim()} onClick={()=>void mutate('rejected')}>Подтвердить отклонение</button></>:<><button className="cabinet-button cabinet-button-secondary application-danger" disabled={busy} onClick={()=>setRejecting(true)}>Отклонить</button><button className="cabinet-button" disabled={busy} onClick={()=>void mutate('approved')}>Одобрить</button></>}</div>
      </div>}
    </Dialog>}
    {detail&&assigning&&<ReviewerDialog load={loadReviewers} initial={detail.assignedReviewer?[detail.assignedReviewer]:[]} busy={busy} save={assign} close={()=>setAssigning(false)} error={error} onAccessChange={onAccessChange}/>}
  </div>
}
