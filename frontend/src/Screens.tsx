import type { FormEvent } from 'react'
import type { Institution, Session } from './account'

interface LoginProps {
  busy: boolean
  message: string
  registeredEmail: string
  onLogin: (email: string, password: string) => void
}

export function Login({ busy, message, registeredEmail, onLogin }: LoginProps) {
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    onLogin(String(form.get('email')).trim(), String(form.get('password')))
  }
  return <>
    <h1>Вход в кабинет</h1>
    <p className="intro">Войдите с учетной записью StudApp.</p>
    {registeredEmail && <p className="notice" role="status">Учетная запись создана. Войдите с вашим паролем.</p>}
    <form onSubmit={submit}>
      <label htmlFor="email">Email</label>
      <input id="email" name="email" type="email" required autoComplete="username" placeholder="name@example.ru" defaultValue={registeredEmail} />
      <label htmlFor="password">Пароль</label>
      <input id="password" name="password" type="password" required autoComplete="current-password" />
      <Notice message={message} />
      <button className="primary" disabled={busy}>{busy ? 'Входим…' : 'Войти'}<i className="arrow" aria-hidden="true" /></button>
    </form>
    <a className="account-link" href="/register">Создать учетную запись</a>
  </>
}

export function Notice({ message }: { message: string }) {
  return message ? <p className="notice" role="alert">{message}</p> : null
}

export function Picker({ session, busy, select }: {
  session: Session
  busy: boolean
  select: (id: number) => void
}) {
  return <>
    <h1>{session.institutions.length ? 'Выберите заведение' : 'Нет доступных заведений'}</h1>
    <p className="intro">{session.institutions.length
      ? 'Выберите, в каком кабинете хотите работать.'
      : 'Чтобы получить доступ, обратитесь к администрации вашего учебного заведения.'}</p>
    <div className="options">{session.institutions.map((institution: Institution) =>
      <button key={institution.id} className="option" disabled={busy}
        aria-pressed={session.currentInstitution?.id === institution.id} onClick={() => select(institution.id)}>
        <span>{institution.name}</span>
        {session.currentInstitution?.id === institution.id
          ? <span className="selected-tag">✓ Выбрано</span> : <i className="arrow" aria-hidden="true" />}
      </button>
    )}</div>
  </>
}

export function Cabinet({ session, switchInstitution }: { session: Session; switchInstitution: () => void }) {
  return <>
    <h1>Личный кабинет</h1>
    <dl>
      <dt>Учетная запись</dt><dd>{session.user.email}</dd>
      <dt>Учебное заведение</dt><dd>{session.currentInstitution?.name}</dd>
      <dt>Роли в этом заведении</dt>
      <dd>{session.roles.length ? session.roles.map(role => <span key={role} className="role">{role}</span>) : 'Роли пока не назначены'}</dd>
    </dl>
    {session.institutions.length > 1 && <button className="secondary" onClick={switchInstitution}>Сменить заведение</button>}
  </>
}
