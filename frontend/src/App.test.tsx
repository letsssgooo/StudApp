import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import App from './App'
import * as account from './account'

vi.mock('./account', async importOriginal => ({
  ...await importOriginal<typeof account>(),
  readSession: vi.fn(), chooseInstitution: vi.fn(), login: vi.fn(), logout: vi.fn(),
}))

const a = { id: 1, name: 'Заведение А' }
const b = { id: 2, name: 'Заведение Б' }
const available: account.Session = {
  user: { id: 1, email: 'student@example.test' },
  institutions: [a, b], currentInstitution: null, roles: [],
}
const signedIn = { ...available, currentInstitution: a, roles: ['Студент'] }

beforeEach(() => { vi.resetAllMocks() })
afterEach(() => { cleanup() })

describe('Кабинет', () => {
  it('показывает общую ошибку входа и разрешает повтор', async () => {
    vi.mocked(account.readSession).mockRejectedValueOnce(new account.ApiError(401)).mockResolvedValue(available)
    vi.mocked(account.login).mockRejectedValueOnce(new account.ApiError(401)).mockResolvedValue(undefined)
    render(<App />)
    expect(screen.getByRole('status').textContent).toContain('Загружаем')
    fireEvent.change(await screen.findByLabelText('Email'), { target: { value: available.user.email } })
    fireEvent.change(screen.getByLabelText('Пароль'), { target: { value: 'example' } })
    fireEvent.click(screen.getByRole('button', { name: 'Войти' }))
    expect((await screen.findByRole('alert')).textContent).toContain('Неверный email или пароль')
    fireEvent.click(screen.getByRole('button', { name: 'Войти' }))
    await screen.findByRole('heading', { name: 'Выберите заведение' })
    expect(account.login).toHaveBeenCalledWith(available.user.email, 'example')
  })
  it('объясняет отсутствие членства и позволяет выйти', async () => {
    vi.mocked(account.readSession).mockResolvedValue({ ...available, institutions: [] })
    render(<App />)
    await screen.findByRole('heading', { name: 'Нет доступных заведений' })
    fireEvent.click(screen.getByRole('button', { name: 'Выйти' }))
    await screen.findByRole('button', { name: 'Войти' })
    expect(account.logout).toHaveBeenCalledOnce()
  })
  it('для одного заведения подтверждает выбор на сервере', async () => {
    vi.mocked(account.readSession).mockResolvedValue({ ...available, institutions: [a] })
    vi.mocked(account.chooseInstitution).mockResolvedValue(signedIn)
    render(<App />)
    await screen.findByText('Студент')
    expect(account.chooseInstitution).toHaveBeenCalledWith(a.id)
  })
  it('восстанавливает выбор и скрывает предыдущую роль при переключении', async () => {
    vi.mocked(account.readSession).mockResolvedValue(signedIn)
    vi.mocked(account.chooseInstitution).mockResolvedValue({ ...available, currentInstitution: b, roles: ['Преподаватель'] })
    render(<App />)
    await screen.findByText('Студент')
    fireEvent.click(screen.getByRole('button', { name: 'Сменить заведение' }))
    expect(screen.queryByText('Студент')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Заведение Б' }))
    await screen.findByText('Преподаватель')
    expect(account.chooseInstitution).toHaveBeenCalledWith(b.id)
  })
  it('после отказа при выборе запрашивает актуальный список', async () => {
    vi.mocked(account.readSession).mockResolvedValueOnce(available).mockResolvedValue({ ...available, institutions: [a] })
    vi.mocked(account.chooseInstitution).mockRejectedValue(new account.ApiError(403))
    render(<App />)
    fireEvent.click(await screen.findByRole('button', { name: 'Заведение Б' }))
    await screen.findByRole('alert')
    expect(screen.queryByRole('button', { name: 'Заведение Б' })).toBeNull()
    expect(screen.getByRole('button', { name: 'Заведение А' })).toBeTruthy()
  })
  it('игнорирует запоздавшее чтение после выхода', async () => {
    let finish!: (value: account.Session) => void
    vi.mocked(account.readSession).mockResolvedValueOnce(signedIn)
      .mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    render(<App />)
    await screen.findByText('Студент')
    fireEvent(document, new Event('visibilitychange'))
    fireEvent.click(screen.getByRole('button', { name: 'Выйти' }))
    await screen.findByRole('button', { name: 'Войти' })
    await act(async () => { finish(signedIn) })
    expect(screen.queryByText('Студент')).toBeNull()
  })
  it('позволяет повторить чтение сессии после сбоя сети', async () => {
    vi.mocked(account.readSession).mockRejectedValueOnce(new TypeError()).mockResolvedValue(signedIn)
    render(<App />)
    fireEvent.click(await screen.findByRole('button', { name: 'Повторить' }))
    await screen.findByText('Студент')
  })
})
