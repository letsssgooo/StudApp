import type { MouseEvent } from 'react'
import type { Session } from './account'
import Wordmark from './Wordmark'
import './sidebar.css'

export type CabinetPath = '/cabinet' | '/schedule' | '/administration' | '/applications'

interface Props {
  session: Session
  current: CabinetPath
  pendingInstitutionName?: string
  administrationTitle?: string
  canReviewApplications: boolean
  pendingCount: number
  navigate: (path: CabinetPath) => void
  onLogout: () => void
  busy: boolean
}

export default function Sidebar({ session, current, pendingInstitutionName, administrationTitle, canReviewApplications, pendingCount, navigate, onLogout, busy }: Props) {
  const { user, currentInstitution } = session
  const name = [user.lastName, user.firstName].filter(Boolean).join(' ') || 'Пользователь'

  function follow(event: MouseEvent<HTMLAnchorElement>, path: CabinetPath) {
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
    if (path === '/schedule' && current === path && location.pathname !== path) return
    event.preventDefault()
    if (current !== path) navigate(path)
  }

  return <aside className="workspace-sidebar">
    <div className="workspace-brand"><Wordmark /></div>
    <nav className="workspace-nav" aria-label="Основная навигация">
      <a className="workspace-profile-link" href="/cabinet" title="Личный кабинет" aria-label={`Личный кабинет — ${name}`}
        aria-current={current === '/cabinet' ? 'page' : undefined} onClick={event => follow(event, '/cabinet')}>
        <span className="workspace-avatar">
          <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="8" r="3.5" /><path d="M5 20v-1a7 7 0 0 1 14 0v1" /></svg>
        </span>
        <span className="workspace-profile-text">
          <strong>{name}</strong>
          <span>{currentInstitution?.name ?? pendingInstitutionName}</span>
        </span>
      </a>
      <hr className="workspace-divider" />
      {currentInstitution && <div className="workspace-services">
        <a className="workspace-service" href="/schedule" aria-current={current === '/schedule' ? 'page' : undefined}
          onClick={event => follow(event, '/schedule')}>
          <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3" y="5" width="18" height="16" rx="2" /><path d="M7 3v4M17 3v4M3 10h18M7 14h2M12 14h2M7 17h2" /></svg>
          <span>Расписание</span>
        </a>
        {administrationTitle && <a className="workspace-service" href="/administration"
          aria-current={current === '/administration' ? 'page' : undefined} onClick={event => follow(event, '/administration')}>
          <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="9" cy="8" r="3" /><path d="M3 19v-1a6 6 0 0 1 12 0v1M16 5.2a3 3 0 0 1 0 5.6M18 14a5 5 0 0 1 3 4v1" /></svg>
          <span>{administrationTitle}</span>
        </a>}
        {canReviewApplications && <a className="workspace-service" href="/applications" aria-label="Заявки"
          aria-current={current === '/applications' ? 'page' : undefined} onClick={event => follow(event, '/applications')}>
          <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="5" y="3" width="14" height="18" rx="2" /><path d="M8 8h8M8 12h8M8 16h4" /></svg>
          <span>Заявки</span>
          {pendingCount > 0 && <span className="workspace-service-count" aria-hidden="true">{pendingCount}</span>}
        </a>}
      </div>}
    </nav>
    <div className="workspace-footer">
      <hr className="workspace-divider" />
      <button type="button" className="workspace-logout" disabled={busy} onClick={onLogout}>
        <span>Выйти</span>
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M10 5H5a2 2 0 0 0-2 2v10a2 2 0 0 0 2 2h5M11 12h10M17 8l4 4-4 4" /></svg>
      </button>
    </div>
  </aside>
}
