import { useState, type FormEvent } from 'react'
import type { Name } from './account'
import { Notice } from './Screens'

interface RegisterProps {
  busy: boolean
  message: string
  onRegister: (email: string, password: string, name: Name) => void
}

function nameFromForm(form: FormData): Name {
  return {
    lastName: String(form.get('lastName')).trim(),
    firstName: String(form.get('firstName')).trim(),
    middleName: String(form.get('middleName')).trim(),
  }
}

function NameFields({ busy }: { busy: boolean }) {
  return <>
    <div className="registration-name-row">
      <label>Фамилия<input name="lastName" autoComplete="family-name" maxLength={100} readOnly={busy} required /></label>
      <label>Имя<input name="firstName" autoComplete="given-name" maxLength={100} readOnly={busy} required /></label>
    </div>
    <label htmlFor="middle-name">Отчество (при наличии)</label>
    <input id="middle-name" name="middleName" autoComplete="additional-name" maxLength={100} readOnly={busy} />
  </>
}

export default function Register({ busy, message, onRegister }: RegisterProps) {
  const [formError, setFormError] = useState('')
  const [submitted, setSubmitted] = useState(false)

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    const email = String(form.get('email')).trim()
    const password = String(form.get('password'))
    const name = nameFromForm(form)
    if (!name.firstName || !name.lastName) {
      setFormError('Укажите имя и фамилию.')
      return
    }
    const length = Array.from(password).length
    if (length < 8 || length > 128 || !password.trim()) {
      setFormError('Используйте от 8 до 128 символов. Добавьте хотя бы один символ кроме пробела.')
      return
    }
    if (password !== form.get('repeatPassword')) {
      setFormError('Пароли не совпадают.')
      return
    }
    setFormError('')
    setSubmitted(true)
    onRegister(email, password, name)
  }

  return <>
    <p className="auth-step">Шаг 1 из 2</p>
    <h1>Создать учетную запись</h1>
    <form onSubmit={submit} onChange={() => { setFormError(''); setSubmitted(false) }}>
      <NameFields busy={busy} />
      <label htmlFor="register-email">Email</label>
      <input id="register-email" name="email" type="email" autoComplete="username" readOnly={busy} required />
      <label htmlFor="new-password">Пароль</label>
      <span className="field-hint" id="password-hint">От 8 до 128 символов</span>
      <input id="new-password" name="password" type="password" autoComplete="new-password" aria-describedby="password-hint" readOnly={busy} required />
      <label htmlFor="repeat-password">Повторите пароль</label>
      <input id="repeat-password" name="repeatPassword" type="password" autoComplete="new-password" readOnly={busy} required />
      <Notice message={formError || (submitted ? message : '')} />
      <button className="primary" disabled={busy}>{busy ? 'Создаем…' : 'Продолжить'}</button>
    </form>
    <a className="account-link" href="/login">Уже есть аккаунт? Войти</a>
  </>
}

export function CompleteRegistrationName({ busy, message, onComplete, onLogout }: {
  busy: boolean; message: string; onComplete: (name: Name) => void; onLogout: () => void
}) {
  const [formError, setFormError] = useState('')

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const name = nameFromForm(new FormData(event.currentTarget))
    if (!name.firstName || !name.lastName) {
      setFormError('Укажите имя и фамилию.')
      return
    }
    setFormError('')
    onComplete(name)
  }

  return <>
    <p className="auth-step">Шаг 1 из 2</p>
    <h1>Завершите регистрацию</h1>
    <p className="intro">Укажите ФИО, чтобы подать заявку в учебное заведение.</p>
    <form onSubmit={submit} onChange={() => setFormError('')}>
      <NameFields busy={busy} />
      <Notice message={formError || message} />
      <button className="primary" disabled={busy}>{busy ? 'Сохраняем…' : 'Продолжить'}</button>
    </form>
    <button className="logout" disabled={busy} onClick={onLogout}>Выйти</button>
  </>
}
