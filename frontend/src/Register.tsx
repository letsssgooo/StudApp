import { useState, type FormEvent } from 'react'
import { Notice } from './Screens'

interface RegisterProps {
  busy: boolean
  message: string
  onRegister: (email: string, password: string) => void
}

export default function Register({ busy, message, onRegister }: RegisterProps) {
  const [formError, setFormError] = useState('')
  const [submitted, setSubmitted] = useState(false)

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    const email = String(form.get('email')).trim()
    const password = String(form.get('password'))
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
    onRegister(email, password)
  }

  return <>
    <h1>Создать учетную запись</h1>
    <form onSubmit={submit} onChange={() => { setFormError(''); setSubmitted(false) }}>
      <label htmlFor="register-email">Email</label>
      <input id="register-email" name="email" type="email" autoComplete="username" readOnly={busy} required />
      <label htmlFor="new-password">Пароль</label>
      <span className="field-hint" id="password-hint">От 8 до 128 символов</span>
      <input id="new-password" name="password" type="password" autoComplete="new-password" aria-describedby="password-hint" readOnly={busy} required />
      <label htmlFor="repeat-password">Повторите пароль</label>
      <input id="repeat-password" name="repeatPassword" type="password" autoComplete="new-password" readOnly={busy} required />
      <Notice message={formError || (submitted ? message : '')} />
      <button className="primary" disabled={busy}>{busy ? 'Создаем…' : 'Зарегистрироваться'}<i className="arrow" aria-hidden="true" /></button>
    </form>
    <a className="account-link" href="/">Уже есть аккаунт? Войти</a>
  </>
}
