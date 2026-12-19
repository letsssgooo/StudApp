import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react'
import App from './App'
import * as account from './account'
import * as onboarding from './registration/api'

vi.mock('./account', async importOriginal => ({
  ...await importOriginal<typeof account>(),
  readSession: vi.fn(), chooseInstitution: vi.fn(), login: vi.fn(), logout: vi.fn(), register: vi.fn(), completeName: vi.fn(),
}))

vi.mock('./registration/api', async importOriginal => ({
  ...await importOriginal<typeof onboarding>(),
  readApplications: vi.fn(), readCatalog: vi.fn(), submitApplication: vi.fn(),
}))

const a = { id: 1, name: 'Заведение А' }
const b = { id: 2, name: 'Заведение Б' }
const available: account.Session = {
  user: { id: 1, email: 'student@example.test' },
  institutions: [a, b], currentInstitution: null, roles: [], groups: [],
}
const signedIn = { ...available, currentInstitution: a, roles: ['Студент'], groups: ['ПМИ249'] }

beforeEach(() => {
  vi.resetAllMocks()
  vi.mocked(onboarding.readApplications).mockResolvedValue([])
  window.history.replaceState(null, '', '/login')
})
afterEach(() => { cleanup(); vi.unstubAllGlobals() })

describe('Главная страница', () => {
  it('показывает публичное описание платформы и ссылку на вход без запроса сессии', () => {
    window.history.replaceState(null, '', '/')
    render(<App />)
    expect(screen.getByRole('heading', { level: 1 }).textContent).toContain('Все для учебы')
    expect(screen.getByRole('link', { name: 'Войти' }).getAttribute('href')).toBe('/login')
    expect(screen.getAllByRole('article')).toHaveLength(8)
    expect(account.readSession).not.toHaveBeenCalled()
  })
})

describe('Кабинет', () => {
  it('показывает форму регистрации и ссылку на главную страницу', async () => {
    window.history.replaceState(null, '', '/register')
    vi.mocked(account.readSession).mockRejectedValue(new account.ApiError(401))
    render(<App />)
    await screen.findByRole('heading', { name: 'Создать учетную запись' })
    expect(screen.getByRole('link', { name: 'StudApp — главная' }).getAttribute('href')).toBe('/')
    expect(screen.getByRole('link', { name: 'Уже есть аккаунт? Войти' }).getAttribute('href')).toBe('/login')
    expect(screen.getByLabelText('Повторите пароль')).toBeTruthy()
  })

  it('после создания аккаунта открывает второй шаг и сохраняет заявку без выдачи роли', async () => {
    window.history.replaceState(null, '', '/register')
    const name = { firstName: 'Иван', lastName: 'Барбашин', middleName: '' }
    const group = { id: 11, name: 'ПМИ249' }
    const newSession = { ...available, institutions: [], user: { ...available.user, ...name } }
    vi.mocked(account.readSession).mockRejectedValueOnce(new account.ApiError(401)).mockResolvedValue(newSession)
    vi.mocked(account.register).mockResolvedValue(undefined)
    vi.mocked(account.login).mockResolvedValue(undefined)
    vi.mocked(onboarding.readApplications).mockResolvedValueOnce([]).mockResolvedValue([{ id: 1, institution: a, role: 'student', group, disciplines: [], status: 'pending', kind: 'join', createdAt: '2026-12-19T10:00:00Z', updatedAt: '2026-12-19T10:00:00Z', version: 1, applicant: {id: 1, email: 'new@example.test', firstName: 'Иван', lastName: 'Иванов', nameVersion: 1}, groupRouted: false }])
    vi.mocked(onboarding.readCatalog).mockImplementation(async path => path === 'institutions' ? [a] : [group])
    vi.mocked(onboarding.submitApplication).mockResolvedValue(undefined)
    render(<App />)
    fireEvent.change(await screen.findByLabelText('Фамилия'), { target: { value: name.lastName } })
    fireEvent.change(screen.getByLabelText('Имя', { exact: true }), { target: { value: name.firstName } })
    fireEvent.change(screen.getByLabelText('Email', { exact: true }), { target: { value: available.user.email } })
    fireEvent.change(screen.getByLabelText('Пароль', { exact: true }), { target: { value: 'sample-password' } })
    fireEvent.change(screen.getByLabelText('Повторите пароль'), { target: { value: 'sample-password' } })
    fireEvent.click(screen.getByRole('button', { name: 'Продолжить' }))
    fireEvent.click(await screen.findByRole('button', { name: a.name }))
    fireEvent.change(screen.getByLabelText('Роль'), { target: { value: 'student' } })
    expect(screen.queryByRole('option', { name: 'Ассистент' })).toBeNull()
    fireEvent.click(await screen.findByRole('button', { name: group.name }))
    fireEvent.click(screen.getByRole('button', { name: 'Отправить заявку' }))
    await screen.findByRole('heading', { name: 'Заявка отправлена' })
    expect(location.pathname).toBe('/cabinet')
    expect(screen.getByRole('heading', { level: 1, name: 'Личный кабинет' })).toBeTruthy()
    const navigation = within(screen.getByRole('navigation', { name: 'Основная навигация' }))
    expect(navigation.getByRole('link', { name: 'Личный кабинет — Барбашин Иван' }).getAttribute('aria-current')).toBe('page')
    expect(navigation.getByText(a.name)).toBeTruthy()
    expect(account.register).toHaveBeenCalledWith(available.user.email, 'sample-password', name)
    expect(onboarding.submitApplication).toHaveBeenCalledWith({ institutionId: a.id, role: 'student', groupId: group.id, kind: 'join' })
    expect(screen.getByText('На рассмотрении')).toBeTruthy()
    expect(screen.queryByRole('link', { name: 'Расписание' })).toBeNull()
    expect(account.chooseInstitution).not.toHaveBeenCalled()
  })

  it('открывает кабинет ожидающего пользователя по старой или защищенной ссылке и обновляет доступ после подтверждения', async () => {
    window.history.replaceState(null, '', '/administration')
    const user = { ...available.user, firstName: 'Иван', lastName: 'Тестов' }
    const waiting = { ...available, user, institutions: [] }
    vi.mocked(account.readSession).mockResolvedValue(waiting)
    vi.mocked(onboarding.readApplications).mockResolvedValue([{ id: 1, institution: a, role: 'teacher', disciplines: [{ id: 2, name: 'Математика' }], status: 'pending', kind: 'join', createdAt: '2026-12-19T10:00:00Z', updatedAt: '2026-12-19T10:00:00Z', version: 1, applicant: {id: 1, email: 'new@example.test', firstName: 'Иван', lastName: 'Иванов', nameVersion: 1}, groupRouted: false }])
    render(<App />)
    await screen.findByRole('heading', { name: 'Заявка отправлена' })
    expect(location.pathname).toBe('/cabinet')
    expect(screen.getByText('Математика')).toBeTruthy()
    const profile = screen.getByRole('link', { name: 'Личный кабинет — Тестов Иван' })
    expect(profile.getAttribute('aria-current')).toBe('page')
    expect(screen.queryByRole('link', { name: 'Ассистенты дисциплин' })).toBeNull()
    expect(screen.queryByRole('link', { name: 'Расписание' })).toBeNull()

    vi.mocked(account.readSession).mockResolvedValue({ ...waiting, institutions: [a], currentInstitution: a, roles: ['Преподаватель'] })
    vi.mocked(onboarding.readApplications).mockResolvedValue([])
    fireEvent(document, new Event('visibilitychange'))
    await screen.findByRole('link', { name: 'Расписание' })
    expect(screen.getByRole('link', { name: 'Ассистенты дисциплин' })).toBeTruthy()
    expect(screen.queryByRole('heading', { name: 'Заявка отправлена' })).toBeNull()
    expect(profile.getAttribute('aria-current')).toBe('page')
    expect(location.pathname).toBe('/cabinet')
  })

  it('показывает общую ошибку входа и разрешает повтор', async () => {
    vi.mocked(account.readSession).mockRejectedValueOnce(new account.ApiError(401)).mockResolvedValue(available)
    vi.mocked(account.login).mockRejectedValueOnce(new account.ApiError(401)).mockResolvedValue(undefined)
    render(<App />)
    expect(screen.getByRole('status').textContent).toContain('Загружаем')
    fireEvent.change(await screen.findByLabelText('Email'), { target: { value: available.user.email } })
    expect(screen.getByRole('link', { name: 'StudApp — главная' }).getAttribute('href')).toBe('/')
    fireEvent.change(screen.getByLabelText('Пароль'), { target: { value: 'example' } })
    fireEvent.click(screen.getByRole('button', { name: 'Войти' }))
    expect((await screen.findByRole('alert')).textContent).toContain('Неверный email или пароль')
    fireEvent.click(screen.getByRole('button', { name: 'Войти' }))
    await screen.findByRole('heading', { name: 'Выберите заведение' })
    expect(account.login).toHaveBeenCalledWith(available.user.email, 'example')
  })
  it('предлагает завершить регистрацию старой учетной записи без членства и позволяет выйти', async () => {
    vi.mocked(account.readSession).mockResolvedValue({ ...available, institutions: [] })
    render(<App />)
    await screen.findByRole('heading', { name: 'Завершите регистрацию' })
    fireEvent.click(screen.getByRole('button', { name: 'Выйти' }))
    await screen.findByRole('button', { name: 'Войти' })
    expect(account.logout).toHaveBeenCalledOnce()
  })
  it('позволяет заполнить ФИО ранее зарегистрированного пользователя', async () => {
    const name = { firstName: 'Иван', lastName: 'Барбашин', middleName: '' }
    const legacy = { ...available, institutions: [] }
    vi.mocked(account.readSession).mockResolvedValueOnce(legacy).mockResolvedValue({ ...legacy, user: { ...legacy.user, ...name } })
    vi.mocked(account.completeName).mockResolvedValue(undefined)
    vi.mocked(onboarding.readApplications).mockResolvedValue([])
    vi.mocked(onboarding.readCatalog).mockResolvedValue([a])
    render(<App />)
    fireEvent.change(await screen.findByLabelText('Фамилия'), { target: { value: name.lastName } })
    fireEvent.change(screen.getByLabelText('Имя', { exact: true }), { target: { value: name.firstName } })
    fireEvent.click(screen.getByRole('button', { name: 'Продолжить' }))
    await screen.findByRole('heading', { name: 'Учебное заведение' })
    expect(account.completeName).toHaveBeenCalledWith(name)
  })
  it('для одного заведения подтверждает выбор на сервере', async () => {
    vi.mocked(account.readSession).mockResolvedValue({ ...available, institutions: [a] })
    vi.mocked(account.chooseInstitution).mockResolvedValue(signedIn)
    render(<App />)
    await screen.findByText('Студент')
    expect(screen.getByText('ПМИ249', { exact: true })).toBeTruthy()
    const accountCard = within(screen.getByRole('region', { name: 'Данные учетной записи' }))
    const academicCard = within(screen.getByRole('region', { name: 'Учебные данные и заявки' }))
    expect(accountCard.getByRole('button', { name: 'Редактировать ФИО' })).toBeTruthy()
    expect(accountCard.queryByText('Учебное заведение', { exact: true })).toBeNull()
    expect(academicCard.getByText('ПМИ249', { exact: true })).toBeTruthy()
    expect(academicCard.getByText('Студент', { exact: true })).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Сменить группу' })).toBeTruthy()
    expect(account.chooseInstitution).toHaveBeenCalledWith(a.id)
  })
  it('показывает данные и приглашение подать заявку пользователю без учебного заведения', async () => {
    vi.mocked(account.readSession).mockResolvedValue({ ...available, institutions: [],
      user: { ...available.user, firstName: 'Иван', lastName: 'Иванов' } })
    vi.mocked(onboarding.readApplications).mockResolvedValue([])
    render(<App />)
    await screen.findByRole('heading', { name: 'Личный кабинет' })
    expect(screen.getByText('Пока нет учебного заведения')).toBeTruthy()
    expect(screen.getByText('Пока нет учебной группы')).toBeTruthy()
    expect(screen.getByRole('button', { name: 'Подать заявку' })).toBeTruthy()
    expect(location.pathname).toBe('/cabinet')
    expect(screen.queryByRole('link', { name: 'Расписание' })).toBeNull()
  })
  it('сохраняет боковую навигацию при переходах между кабинетом, расписанием и администрированием', async () => {
    vi.mocked(account.readSession).mockResolvedValue({ ...signedIn,
      user: { ...signedIn.user, firstName: 'Иван', lastName: 'Иванов' }, roles: ['Администратор'] })
    vi.stubGlobal('fetch', vi.fn(async (url: string) => new Response(JSON.stringify(
      url.startsWith('/api/schedule/') ? { weekStart: '2026-12-14', timeZone: 'Europe/Moscow', lessons: [] } : [],
    ))))
    render(<App />)
    const navigation = within(await screen.findByRole('navigation', { name: 'Основная навигация' }))
    const profile = navigation.getByRole('link', { name: 'Личный кабинет — Иванов Иван' })
    const schedule = navigation.getByRole('link', { name: 'Расписание' })
    const administration = navigation.getByRole('link', { name: 'Группы и роли' })
    const logout = within(screen.getByRole('complementary')).getByRole('button', { name: 'Выйти' })
    expect(navigation.getByText(a.name)).toBeTruthy()
    expect(screen.getAllByRole('button', { name: 'Выйти' })).toEqual([logout])
    expect(profile.getAttribute('aria-current')).toBe('page')
    fireEvent.click(schedule)
    await screen.findByText('На этой неделе занятий нет.')
    expect(schedule.getAttribute('aria-current')).toBe('page')
    fireEvent.click(administration)
    await screen.findByRole('heading', { name: 'Список групп 0' })
    expect(location.pathname).toBe('/administration')
    expect(administration.getAttribute('aria-current')).toBe('page')
    expect(screen.getByRole('button', { name: 'Выйти' })).toBe(logout)
    fireEvent.click(profile)
    await screen.findByRole('heading', { name: 'Личный кабинет' })
    expect(location.pathname).toBe('/cabinet')
    expect(profile.getAttribute('aria-current')).toBe('page')
    fireEvent.click(schedule)
    await screen.findByText('На этой неделе занятий нет.')
    fireEvent.click(logout)
    await screen.findByRole('button', { name: 'Войти' })
    expect(account.logout).toHaveBeenCalledOnce()
  })
  it.each([
    { roles: ['Администратор'], canReviewApplications: false, section: 'Группы и роли' },
    { roles: ['Преподаватель'], canReviewApplications: true, section: 'Ассистенты дисциплин' },
  ])('открывает отдельный раздел заявок для $section', async ({ roles, canReviewApplications, section }) => {
    window.history.replaceState(null, '', '/applications')
    vi.mocked(account.readSession).mockResolvedValue({
      ...signedIn, institutions: [a], roles, canReviewApplications,
    })
    vi.stubGlobal('fetch', vi.fn(async (url: string) => new Response(JSON.stringify(
      url.includes('/applications?') ? { items: [], pendingCount: 3 } : [],
    ))))
    render(<App />)
    await screen.findByRole('heading', { name: 'Заявки', level: 1 })
    const link = screen.getByRole('link', { name: 'Заявки' })
    await within(link).findByText('3')
    expect(link.getAttribute('aria-current')).toBe('page')
    expect(location.pathname).toBe('/applications')
    fireEvent.click(screen.getByRole('link', { name: section }))
    await screen.findByRole('heading', { name: section, level: 1 })
    expect(screen.queryByRole('button', { name: /^Заявки/ })).toBeNull()
    await act(async () => {
      window.history.replaceState(null, '', '/applications')
      window.dispatchEvent(new PopStateEvent('popstate'))
    })
    await screen.findByRole('heading', { name: 'Заявки', level: 1 })
    expect(link.getAttribute('aria-current')).toBe('page')
  })

  it.each(['Студент', 'Преподаватель'])('закрывает прямой маршрут заявок для роли %s без полномочий', async role => {
    window.history.replaceState(null, '', '/applications')
    vi.mocked(account.readSession).mockResolvedValue({
      ...signedIn, institutions: [a], roles: [role], canReviewApplications: false,
    })
    const fetch = vi.fn()
    vi.stubGlobal('fetch', fetch)
    render(<App />)
    await screen.findByRole('heading', { name: 'Личный кабинет' })
    expect(location.pathname).toBe('/cabinet')
    expect(screen.queryByRole('link', { name: 'Заявки' })).toBeNull()
    expect(fetch).not.toHaveBeenCalled()
  })

  it('закрывает раздел заявок после отзыва полномочий преподавателя', async () => {
    window.history.replaceState(null, '', '/applications')
    const teacher = { ...signedIn, institutions: [a], roles: ['Преподаватель'], canReviewApplications: true }
    vi.mocked(account.readSession).mockResolvedValue(teacher)
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify({ items: [], pendingCount: 0 }))))
    render(<App />)
    await screen.findByRole('heading', { name: 'Заявки', level: 1 })
    vi.mocked(account.readSession).mockResolvedValue({ ...teacher, canReviewApplications: false })
    fireEvent(document, new Event('visibilitychange'))
    await screen.findByRole('heading', { name: 'Личный кабинет' })
    expect(location.pathname).toBe('/cabinet')
    expect(screen.queryByRole('link', { name: 'Заявки' })).toBeNull()
    expect(screen.getByRole('link', { name: 'Ассистенты дисциплин' })).toBeTruthy()
  })

  it('обновляет учебный контекст после одобрения смены заведения', async () => {
    vi.mocked(account.readSession).mockResolvedValue({ ...signedIn, institutions: [a] })
    render(<App />)
    await screen.findByText('Студент')
    expect(screen.queryByRole('button', { name: 'Выбрать доступное заведение' })).toBeNull()
    vi.mocked(account.readSession).mockResolvedValue({ ...available, institutions: [b], currentInstitution: b, roles: ['Преподаватель'] })
    fireEvent(document, new Event('visibilitychange'))
    await screen.findByText('Преподаватель')
    expect(screen.queryByText('Студент')).toBeNull()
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
