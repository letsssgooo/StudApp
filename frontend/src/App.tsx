import { useCallback, useEffect, useRef, useState } from 'react'
import Administration from './administration/Administration'
import ApplicationsQueue from './administration/ApplicationsQueue'
import { adminApi } from './administration/api'
import * as account from './account'
import Landing from './landing/Landing'
import Register, { CompleteRegistrationName } from './Register'
import InstitutionStep from './registration/InstitutionStep'
import { readApplications, type Application } from './registration/api'
import { Login, Notice, Picker } from './Screens'
import Cabinet from './Cabinet'
import Schedule from './schedule/Schedule'
import { readScheduleRoute } from './schedule/paths'
import Sidebar, { type CabinetPath } from './Sidebar'
import Wordmark from './Wordmark'
import './auth.css'
import './cabinet.css'

type Screen = 'loading' | 'login' | 'register' | 'completeName' | 'onboarding' | 'pending' | 'choose' | 'cabinet' | 'unavailable'

function adminAllowed(session: account.Session) {
  return session.roles.includes('Администратор') || session.roles.includes('Преподаватель')
}

function reviewAllowed(session: account.Session) {
  return session.roles.includes('Администратор') ||
    (session.roles.includes('Преподаватель') && !!session.canReviewApplications)
}

export default function App() {
  return location.pathname === '/' ? <Landing /> : <AccountApp />
}

function AccountApp() {
  const [adminRoute, setAdminRoute] = useState(location.pathname === '/administration')
  const [applicationsRoute, setApplicationsRoute] = useState(location.pathname === '/applications')
  const [pendingCount, setPendingCount] = useState(0)
  const [scheduleRoute, setScheduleRoute] = useState(() => readScheduleRoute().active)
  const [screen, setScreen] = useState<Screen>('loading')
  const [session, setSession] = useState<account.Session | null>(null)
  const [applications, setApplications] = useState<Application[]>([])
  const pendingApplication = applications.find(item => item.status === "pending")
  const [message, setMessage] = useState('')
  const [registeredEmail, setRegisteredEmail] = useState('')
  const [busy, setBusy] = useState(false)
  const serial = useRef(0)
  const writing = useRef(false)
  const picking = useRef(false)
  const selectedInstitution = useRef<number | null>(null)
  const pendingSchedule = useRef<string | null>(null)

  const display = useCallback((data: account.Session, items: Application[] = []) => {
    const institutionId = data.currentInstitution?.id ?? null
    if (!institutionId || (selectedInstitution.current !== null && selectedInstitution.current !== institutionId)) {
      setScheduleRoute(false)
      setAdminRoute(false)
      setApplicationsRoute(false)
      setPendingCount(0)
    }
    selectedInstitution.current = institutionId
    if (institutionId && !picking.current && pendingSchedule.current) {
      window.history.replaceState(null, '', pendingSchedule.current)
      pendingSchedule.current = null
      setScheduleRoute(true)
    }
    if (!data.currentInstitution || !adminAllowed(data)) setAdminRoute(false)
    if (!data.currentInstitution || !reviewAllowed(data)) {
      setApplicationsRoute(false)
      setPendingCount(0)
    }
    setSession(data)
    setApplications(items)
    const application = items.find(item => item.status === "pending")
    if (data.institutions.length === 0) {
      pendingSchedule.current = null
      const registration = location.pathname === '/register' || location.pathname.startsWith('/register/')
      setScreen(application ? 'pending' : !data.user.firstName || !data.user.lastName ? 'completeName'
        : registration ? 'onboarding' : 'cabinet')
      return
    }
    setScreen(data.currentInstitution && !picking.current ? 'cabinet' : 'choose')
  }, [])

  const showLogin = useCallback((reason = '') => {
    picking.current = false
    selectedInstitution.current = null
    setAdminRoute(false)
    setApplicationsRoute(false)
    setPendingCount(0)
    setScheduleRoute(false)
    setSession(null)
    setApplications([])
    setMessage(reason)
    setScreen('login')
  }, [])

  const restore = useCallback(async (id: number, allowAutoSelect: boolean) => {
    let data = await account.readSession()
    if (id !== serial.current) return
    if (allowAutoSelect && !picking.current && data.institutions.length === 1 && !data.currentInstitution) {
      writing.current = true
      setBusy(true)
      try {
        data = await account.chooseInstitution(data.institutions[0].id)
      } catch (error) {
        if (!(error instanceof account.ApiError) || error.status !== 403) throw error
        data = await account.readSession()
      }
    }
    if (id !== serial.current) return
    const items = data.user.firstName && data.user.lastName ? await readApplications() : []
    if (id === serial.current) display(data, items)
  }, [display])

  const handleReadFailure = useCallback((error: unknown) => {
    if (error instanceof account.ApiError && error.status === 401) {
      if (readScheduleRoute().active) pendingSchedule.current = location.pathname + location.search
      if (location.pathname === '/register') setScreen('register')
      else showLogin()
    } else {
      setSession(null)
      setApplications([])
      setScreen('unavailable')
      setMessage('Не удалось загрузить кабинет. Проверьте подключение и попробуйте еще раз.')
    }
  }, [showLogin])

  // Проверяем сессию заново при возврате во вкладку, в том числе после выхода в другом окне.
  const refresh = useCallback(async (successMessage = '') => {
    if (writing.current) return
    const id = ++serial.current
    try {
      await restore(id, true)
      if (id === serial.current) setMessage(successMessage)
    } catch (error) {
      if (id === serial.current) handleReadFailure(error)
    } finally {
      if (id === serial.current) {
        writing.current = false
        setBusy(false)
      }
    }
  }, [restore, handleReadFailure])

  useEffect(() => {
    void refresh()
    const visible = () => { if (document.visibilityState === 'visible') void refresh() }
    const resume = (event: PageTransitionEvent) => { if (event.persisted) void refresh() }
    document.addEventListener('visibilitychange', visible)
    window.addEventListener('pageshow', resume)
    return () => {
      serial.current++
      document.removeEventListener('visibilitychange', visible)
      window.removeEventListener('pageshow', resume)
    }
  }, [refresh])

  useEffect(() => {
    if (screen === 'loading' || screen === 'unavailable') return
    if (screen === 'cabinet' && scheduleRoute) return
    const url = screen === 'login' ? '/login' : screen === 'register' ? '/register' : screen === 'completeName' ? '/register/name' : screen === 'onboarding' ? '/register/institution'
      : screen === 'cabinet' && adminRoute ? '/administration'
      : screen === 'cabinet' && applicationsRoute ? '/applications' : '/cabinet'
    if (window.location.pathname !== url) window.history.replaceState(null, '', url)
  }, [screen, adminRoute, scheduleRoute, applicationsRoute])

  useEffect(() => {
    const pop = () => {
      setAdminRoute(location.pathname === '/administration')
      setApplicationsRoute(location.pathname === '/applications')
      setScheduleRoute(readScheduleRoute().active)
      void refresh()
    }
    window.addEventListener('popstate', pop)
    return () => window.removeEventListener('popstate', pop)
  }, [refresh])

  useEffect(() => {
    if (!session?.currentInstitution || !reviewAllowed(session) || applicationsRoute) return
    const controller = new AbortController()
    adminApi(session.currentInstitution.id, controller.signal).applications(new URLSearchParams({ status: 'pending' }))
      .then(page => { if (!controller.signal.aborted) setPendingCount(page.pendingCount) })
      .catch(() => {})
    return () => controller.abort()
  }, [session, applicationsRoute])

  function navigateCabinet(path: CabinetPath) {
    window.history.pushState(null, '', path)
    setAdminRoute(path === '/administration')
    setApplicationsRoute(path === '/applications')
    setScheduleRoute(path === '/schedule')
    if (path === "/cabinet") void refresh()
  }

  const onAccessChange = useCallback((status: 401 | 403) => {
    setAdminRoute(false)
    setApplicationsRoute(false)
    setPendingCount(0)
    setScheduleRoute(false)
    if (status === 401) {
      serial.current++
      showLogin('Сессия завершена. Войдите снова.')
      return
    }
    setSession(null)
    setScreen('loading')
    void refresh('Доступ изменился. Проверьте выбранное заведение и свои роли.')
  }, [refresh, showLogin])

  const onOnboardingUnauthorized = useCallback(() => onAccessChange(401), [onAccessChange])

  async function act(operation: 'login' | 'register' | 'name' | 'choose' | 'logout', perform: (id: number) => Promise<void>) {
    if (writing.current) return
    writing.current = true
    const id = ++serial.current
    setMessage('')
    setBusy(true)
    try {
      await perform(id)
    } catch (error) {
      if (id !== serial.current) return
      if (error instanceof account.ApiError && error.status === 401) {
        showLogin(operation === 'login' ? 'Неверный email или пароль.' : 'Сессия завершена. Войдите снова.')
      } else if (operation === 'choose' && error instanceof account.ApiError && error.status === 403) {
        picking.current = true
        try {
          await restore(id, false)
          if (id === serial.current) setMessage('Доступ к этому заведению изменился. Выберите доступное заведение.')
        } catch (readError) {
          if (id === serial.current) handleReadFailure(readError)
        }
      } else if (error instanceof account.ApiError && error.status === 429) {
        setMessage('Слишком много попыток. Попробуйте чуть позже.')
      } else if (operation === 'register' && error instanceof account.ApiError && error.status === 409) {
        setMessage('Этот email уже зарегистрирован. Войдите в учетную запись.')
      } else if (operation === 'register' && error instanceof account.ApiError && error.status === 400) {
        setMessage(error.detail || 'Проверьте email и пароль.')
      } else if (operation === 'name' && error instanceof account.ApiError && (error.status === 400 || error.status === 409)) {
        setMessage(error.detail || 'Проверьте ФИО.')
      } else {
        setMessage('Не удалось выполнить запрос. Проверьте подключение и попробуйте еще раз.')
      }
    } finally {
      if (id === serial.current) {
        setBusy(false)
        writing.current = false
      }
    }
  }

  function signIn(email: string, password: string) {
    void act('login', async id => {
      await account.login(email, password)
      if (id !== serial.current) return
      try {
        await restore(id, true)
        if (id === serial.current) setRegisteredEmail('')
      } catch (error) {
        if (id === serial.current) handleReadFailure(error)
      }
    })
  }

  function signUp(email: string, password: string, name: account.Name) {
    void act('register', async id => {
      await account.register(email, password, name)
      if (id !== serial.current) return
      setRegisteredEmail(email.toLowerCase())
      try {
        await account.login(email, password)
        if (id !== serial.current) return
        await restore(id, true)
        if (id === serial.current) setRegisteredEmail('')
      } catch {
        if (id === serial.current) showLogin('Войдите, чтобы продолжить регистрацию.')
      }
    })
  }

  function completeName(name: account.Name) {
    void act('name', async id => {
      await account.completeName(name)
      if (id === serial.current) await restore(id, true)
    })
  }

  function select(id: number) {
    void act('choose', async request => {
      const data = await account.chooseInstitution(id)
      if (request !== serial.current) return
      picking.current = false
      display(data)
    })
  }

  function signOut() {
    void act('logout', async id => {
      await account.logout()
      if (id === serial.current) {
        pendingSchedule.current = null
        showLogin()
      }
    })
  }

  const content = <div className="panel-content">
    {screen === 'loading' && <p role="status">Загружаем кабинет…</p>}
    {screen === 'login' && <Login busy={busy} message={message} registeredEmail={registeredEmail} onLogin={signIn} />}
    {screen === 'register' && <Register busy={busy} message={message} onRegister={signUp} />}
    {screen === 'completeName' && <CompleteRegistrationName busy={busy} message={message} onComplete={completeName} onLogout={signOut} />}
    {screen === 'onboarding' && session && <InstitutionStep key={session.user.id} busy={busy} message={message}
      onUnauthorized={onOnboardingUnauthorized} onLogout={signOut} onSubmitted={refresh} />}
    {screen === 'unavailable' && <>
      <h1>Кабинет недоступен</h1><Notice message={message} />
      <button className="primary" onClick={() => void refresh()}>Повторить</button>
      <button className="logout" disabled={busy} onClick={signOut}>Выйти</button>
    </>}
    {session && screen !== 'onboarding' && screen !== 'completeName' && <>
      {screen === 'choose' && <Picker session={session} busy={busy} select={select} />}
      {(screen === 'cabinet' || screen === 'pending') && <Cabinet key={session.user.id}
        session={session} applications={applications} onChanged={refresh} onUnauthorized={onOnboardingUnauthorized} />}
      <Notice message={message} />
      {screen === 'choose' && <button className="logout" onClick={signOut} disabled={busy}>Выйти</button>}
    </>}
  </div>

  if (session && (screen === 'pending' || screen === 'cabinet')) {
    const admin = session.roles.includes('Администратор')
    const institution = session.currentInstitution
    const current = institution && screen === 'cabinet'
      ? adminRoute && adminAllowed(session) ? '/administration'
        : applicationsRoute && reviewAllowed(session) ? '/applications' : scheduleRoute ? '/schedule' : '/cabinet'
      : '/cabinet'
    const key = session.user.id + '/' + institution?.id + '/' + session.roles.join(',')

    return <div className="workspace-layout">
      <Sidebar session={session} current={current} navigate={navigateCabinet} onLogout={signOut} busy={busy} pendingInstitutionName={pendingApplication?.institution.name}
        administrationTitle={institution && adminAllowed(session) ? (admin ? 'Группы и роли' : 'Ассистенты дисциплин') : undefined}
        canReviewApplications={!!institution && reviewAllowed(session)} pendingCount={pendingCount} />
      <div className="workspace-content">
        {current !== '/cabinet' && <Notice message={message} />}
        {current === '/administration' && institution ? <Administration key={key} institution={institution}
          email={session.user.email} admin={admin} onAccessChange={onAccessChange} />
          : current === '/applications' && institution ? <main className="adm-layout adm-main" key={key}>
            <section className="adm-content">
              <header className="adm-bar"><h1>Заявки</h1></header>
              <ApplicationsQueue institution={institution} admin={admin} userId={session.user.id}
                onAccessChange={onAccessChange} onCount={setPendingCount} />
            </section>
          </main>
          : current === '/schedule' && institution ? <Schedule key={key} institution={institution} admin={admin} teacherId={session.roles.includes("Преподаватель") ? session.user.id : undefined} onAccessChange={onAccessChange} />
          : <main className="workspace-cabinet">{content}</main>}
      </div>
    </div>
  }

  return <div className="auth-page">
    <header className="auth-header">
      <a className="auth-home-link" href="/" aria-label="StudApp — главная"><Wordmark /></a>
    </header>
    <main className="auth-main">{content}</main>
  </div>
}
