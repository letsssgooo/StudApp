import { useEffect, type ReactNode } from 'react'
import Wordmark from '../Wordmark'
import './landing.css'

const features = [
  { icon: 'schedule', title: 'Расписание', description: 'Планируйте занятия и следите за изменениями в учебном расписании.' },
  { icon: 'materials', title: 'Учебные материалы', description: 'Открывайте лекции, семинары, файлы и ссылки к занятиям.' },
  { icon: 'assignments', title: 'Задания и дедлайны', description: 'Находите актуальные задания и отслеживайте сроки выполнения.' },
  { icon: 'submissions', title: 'Сдача и проверка работ', description: 'Сдавайте индивидуальные и командные работы, получайте обратную связь.' },
  { icon: 'results', title: 'Оценки и результаты', description: 'Следите за успеваемостью и итогами по дисциплинам.' },
  { icon: 'notifications', title: 'Уведомления', description: 'Узнавайте о важных учебных событиях и ближайших дедлайнах.' },
  { icon: 'account', title: 'Личный кабинет', description: 'Работайте с учебными заведениями и доступными вам возможностями.' },
  { icon: 'administration', title: 'Администрирование', description: 'Управляйте учебными группами, участниками, ролями и расписанием.' },
] as const

type FeatureIcon = typeof features[number]['icon']

function Icon({ name }: { name: FeatureIcon }) {
  const paths: Record<FeatureIcon, ReactNode> = {
    schedule: <><rect x="3" y="5" width="18" height="16" rx="3" /><path d="M7 3v4m10-4v4M3 10h18m-14 5h2m4 0h4" /></>,
    materials: <><path d="M3 5.5c4-1.6 7-.8 9 2 2-2.8 5-3.6 9-2v14c-4-1.6-7-.8-9 2-2-2.8-5-3.6-9-2zM12 7.5v14" /><path d="M6 10h3m-3 4h3m6-4h3m-3 4h3" /></>,
    assignments: <><rect x="5" y="4" width="14" height="17" rx="3" /><path d="M9 4V3h6v1M9 10h6m-6 4h6m-6 4h3" /></>,
    submissions: <><path d="M7 3h7l5 5v10a3 3 0 0 1-3 3H7a3 3 0 0 1-3-3V6a3 3 0 0 1 3-3Z M14 3v5h5" /><path d="m8 14 2.5 2.5L16 11" /></>,
    results: <><path d="M4 4v13a3 3 0 0 0 3 3h13M9 15v-4m4 4V8m4 7V5" /><path d="m8 6 3-2 2 1 4-2" /></>,
    notifications: <><path d="M18 8a6 6 0 0 0-12 0c0 5-2 6-2 8h16c0-2-2-3-2-8M10 20a2 2 0 0 0 4 0" /></>,
    account: <><circle cx="12" cy="8" r="3.5" /><path d="M5 21v-2a7 7 0 0 1 14 0v2" /></>,
    administration: <><circle cx="9" cy="8" r="3" /><path d="M3 20v-2a6 6 0 0 1 12 0v2m1-15a3 3 0 0 1 0 6m5 9v-2a6 6 0 0 0-3.5-5.5" /></>,
  }

  return <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">{paths[name]}</svg>
}

const steps: { icon: FeatureIcon; title: string; description: string }[] = [
  { icon: 'schedule', title: 'Расписание', description: 'Найдите занятие' },
  { icon: 'materials', title: 'Материалы', description: 'Подготовьтесь к нему' },
  { icon: 'assignments', title: 'Задания', description: 'Узнайте условия и сроки' },
  { icon: 'submissions', title: 'Сдача', description: 'Отправьте работу' },
  { icon: 'results', title: 'Оценки', description: 'Получите результат' },
]

export default function Landing() {
  useEffect(() => {
    const previousTitle = document.title
    document.title = 'StudApp — Все для учебы в одном приложении'
    return () => { document.title = previousTitle }
  }, [])

  return <div className="landing">
    <header className="landing-header">
      <nav className="landing-nav landing-container" aria-label="Главная навигация">
        <a className="landing-home-link" href="/" aria-label="StudApp — главная"><Wordmark /></a>
        <a className="landing-login" href="/login">Войти <span className="landing-login-arrow" aria-hidden="true" /></a>
      </nav>
    </header>

    <main className="landing-container">
      <section className="landing-hero" aria-labelledby="landing-heading">
        <h1 id="landing-heading">Все для учебы<br /><span>в одном приложении.</span></h1>
        <p>Расписание, материалы, задания и оценки — в едином пространстве для студентов, преподавателей и учебных заведений.</p>
      </section>

      <section className="landing-features" aria-labelledby="features-heading">
        <div className="landing-section-heading">
          <h2 id="features-heading">Возможности платформы</h2>
        </div>
        <div className="landing-feature-grid">
          {features.map(feature => <article className="landing-feature-card" key={feature.icon}>
            <div className="landing-feature-icon"><Icon name={feature.icon} /></div>
            <h3>{feature.title}</h3>
            <p>{feature.description}</p>
          </article>)}
        </div>
      </section>

      <section className="landing-workflow" aria-labelledby="workflow-heading">
        <div className="landing-section-heading">
          <h2 id="workflow-heading">От занятия до результата</h2>
        </div>
        <ol className="landing-workflow-steps">
          {steps.map(step => <li key={step.icon}>
            <span className="landing-step-icon"><Icon name={step.icon} /></span>
            <h3>{step.title}</h3>
            <p>{step.description}</p>
          </li>)}
        </ol>
      </section>
    </main>

  </div>
}
