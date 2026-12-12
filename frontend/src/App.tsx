import { useCallback, useEffect, useRef, useState } from 'react'
import Administration from './administration/Administration'
import * as account from './account'
import Register from './Register'
import { Cabinet, Login, Notice, Picker } from './Screens'
import Schedule from './schedule/Schedule'
import { readScheduleRoute } from './schedule/paths'

type Screen = 'loading' | 'login' | 'register' | 'choose' | 'cabinet' | 'unavailable'

function adminAllowed(session: account.Session) {
  return session.roles.includes('Администратор') || session.roles.includes('Преподаватель')
}

function Brand() {
  return <aside className="brand" aria-label="StudApp">
    <div className="wordmark"><span className="book-mark" aria-hidden="true"><i /><i /></span>StudApp</div>
    <div className="book-art" aria-hidden="true"><div className="pages left" /><div className="pages right" /></div>
  </aside>
}

export default function App() {
  const [adminRoute, setAdminRoute] = useState(location.pathname === '/administration')
  const [scheduleRoute, setScheduleRoute] = useState(() => readScheduleRoute().active)
  const [screen, setScreen] = useState<Screen>('loading')
  const [session, setSession] = useState<account.Session | null>(null)
  const [message, setMessage] = useState('')
  const [registeredEmail, setRegisteredEmail] = useState('')
  const [busy, setBusy] = useState(false)
  const serial = useRef(0)
  const writing = useRef(false)
  const picking = useRef(false)
  const selectedInstitution = useRef<number | null>(null)
  const pendingSchedule = useRef<string | null>(null)

  const display = useCallback((data: account.Session) => {
    const institutionId = data.currentInstitution?.id ?? null
    if (!institutionId || (selectedInstitution.current !== null && selectedInstitution.current !== institutionId)) {
      setScheduleRoute(false)
    }
    selectedInstitution.current = institutionId
    if (institutionId && !picking.current && pendingSchedule.current) {
      window.history.replaceState(null, '', pendingSchedule.current)
      pendingSchedule.current = null
      setScheduleRoute(true)
    }
    if (!data.currentInstitution || !adminAllowed(data)) setAdminRoute(false)
    setSession(data)
    setScreen(data.currentInstitution && !picking.current ? 'cabinet' : 'choose')
  }, [])

  const showLogin = useCallback((reason = '') => {
    picking.current = false
    selectedInstitution.current = null
    setAdminRoute(false)
    setScheduleRoute(false)
    setSession(null)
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
    if (id === serial.current) display(data)
  }, [display])

  const handleReadFailure = useCallback((error: unknown) => {
    if (error instanceof account.ApiError && error.status === 401) {
      if (readScheduleRoute().active) pendingSchedule.current = location.pathname + location.search
      if (location.pathname === '/register') setScreen('register')
      else showLogin()
    } else {
      setSession(null)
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
    const url = screen === 'login' ? '/' : screen === 'register' ? '/register'
      : screen === 'cabinet' && adminRoute ? '/administration' : '/cabinet'
    if (window.location.pathname !== url) window.history.replaceState(null, '', url)
  }, [screen, adminRoute, scheduleRoute])

  useEffect(() => {
    const pop = () => {
      setAdminRoute(location.pathname === '/administration')
      setScheduleRoute(readScheduleRoute().active)
      void refresh()
    }
    window.addEventListener('popstate', pop)
    return () => window.removeEventListener('popstate', pop)
  }, [refresh])

  function openAdministration(open: boolean) {
    window.history.pushState(null, '', open ? '/administration' : '/cabinet')
    setAdminRoute(open)
  }

  function openSchedule(open: boolean) {
    window.history.pushState(null, '', open ? '/schedule' : '/cabinet')
    setScheduleRoute(open)
  }

  const onAccessChange = useCallback((status: 401 | 403) => {
    setAdminRoute(false)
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

  async function act(operation: 'login' | 'register' | 'choose' | 'logout', perform: (id: number) => Promise<void>) {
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

  function signUp(email: string, password: string) {
    void act('register', async id => {
      await account.register(email, password)
      if (id !== serial.current) return
      setRegisteredEmail(email.toLowerCase())
      showLogin()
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

  if (screen === 'cabinet' && adminRoute && session?.currentInstitution && adminAllowed(session)) {
    return <Administration key={session.user.id + '/' + session.currentInstitution.id + '/' + session.roles.join(',')}
      institution={session.currentInstitution} email={session.user.email} admin={session.roles.includes('Администратор')}
      onBack={() => openAdministration(false)} onAccessChange={onAccessChange} />
  }

  if (screen === 'cabinet' && scheduleRoute && session?.currentInstitution) {
    return <Schedule key={session.user.id + '/' + session.currentInstitution.id + '/' + session.roles.join(',')}
      institution={session.currentInstitution} admin={session.roles.includes('Администратор')}
      onBack={() => openSchedule(false)} onAccessChange={onAccessChange} />
  }

  return <main className="layout">
    <Brand />
    <section className="panel" aria-label="Личный кабинет StudApp">
      <div className="panel-content">
        {screen === 'loading' && <p role="status">Загружаем кабинет…</p>}
        {screen === 'login' && <Login busy={busy} message={message} registeredEmail={registeredEmail} onLogin={signIn} />}
        {screen === 'register' && <Register busy={busy} message={message} onRegister={signUp} />}
        {screen === 'unavailable' && <>
          <h1>Кабинет недоступен</h1><Notice message={message} />
          <button className="primary" onClick={() => void refresh()}>Повторить</button>
          <button className="logout" disabled={busy} onClick={signOut}>Выйти</button>
        </>}
        {session && <>
          {screen === 'choose' && <Picker session={session} busy={busy} select={select} />}
          {screen === 'cabinet' && <Cabinet session={session} switchInstitution={() => {
            picking.current = true
            setMessage('')
            setScreen('choose')
          }} />}
          {screen === 'cabinet' && <button className="primary" onClick={() => openSchedule(true)}>
            Расписание<i className="arrow" aria-hidden="true" />
          </button>}
          {screen === 'cabinet' && adminAllowed(session) && <button className="primary" onClick={() => openAdministration(true)}>
            {session.roles.includes('Администратор') ? 'Группы и роли' : 'Ассистенты дисциплин'}<i className="arrow" aria-hidden="true" />
          </button>}
          <Notice message={message} />
          <button className="logout" onClick={signOut} disabled={busy}>Выйти</button>
        </>}
      </div>
    </section>
  </main>
}
