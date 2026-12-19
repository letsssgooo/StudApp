import { expect, test, type Page } from '@playwright/test'

const first = '2026-12-07'
const second = '2026-12-14'
const endpoint = '/api/schedule/lessons'
const slots = [
  { number: 1, startsAt: '08:00', endsAt: '09:20' },
  { number: 2, startsAt: '09:30', endsAt: '10:50' },
  { number: 3, startsAt: '11:10', endsAt: '12:30' },
]

async function login(page: Page, email: string) {
  const password = process.env.TEST_USERS_PASSWORD
  if (!password) throw new Error('Укажите пароль тестовых пользователей в TEST_USERS_PASSWORD.')
  await page.getByLabel('Email', { exact: true }).fill(email)
  await page.getByLabel('Пароль', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Войти', exact: true }).click()
}

test('студент открывает расписание по ссылке, меняет неделю и проверяет изоляцию заведений', async ({ page }) => {
  await page.goto('/schedule?week=' + first)
  await login(page, 'student@example.test')
  const math = page.getByRole('link', { name: /Математика.*ПМИ249/ }).first()
  await expect(math).toBeVisible()
  await expect(page.getByRole('navigation', { name: 'Недели расписания' })).toContainText('7–13 декабря 2026')
  await expect(page.getByText('Europe/Moscow', { exact: true })).toHaveCount(0)
  await expect(page.getByRole('link', { name: /ЭАД248/ })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Создать занятие' })).toHaveCount(0)
  await expect(page.locator('.schedule-group-filter')).toHaveCount(0)
  await math.click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByRole('heading', { name: 'Математика' })).toBeVisible()
  await dialog.getByRole('heading', { name: 'Математика' }).click()
  await expect(dialog).toBeVisible()
  const bounds = await dialog.boundingBox()
  if (bounds && bounds.x > 20) {
    await page.mouse.click(bounds.x - 20, bounds.y + 100)
    await expect(dialog).toHaveCount(0)
    await expect(page).toHaveURL(/\/schedule\?week=2026-12-07$/)
    await math.click()
    await expect(dialog).toBeVisible()
  }
  await page.reload()
  await expect(dialog.getByRole('link', { name: 'Смирнов Алексей Николаевич' })).toBeVisible()
  await expect(dialog.getByText('ПМИ249')).toBeVisible()
  await expect(dialog.getByRole('button', { name: 'Перенести' })).toHaveCount(0)
  await dialog.getByRole('link', { name: 'Смирнов Алексей Николаевич' }).click()
  await expect(page).toHaveURL(/\/schedule\/lessons\/\d+\/teacher\?week=2026-12-07$/)
  await expect(page.getByRole('heading', { name: 'Профиль преподавателя' })).toBeVisible()
  await expect(page.getByText('teacher@example.test', { exact: true })).toBeVisible()
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Профиль преподавателя' })).toBeVisible()
  await page.getByRole('link', { name: 'К занятию' }).click()
  await expect(dialog.getByRole('heading', { name: 'Математика' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)
  await page.getByRole('button', { name: 'Следующая неделя', exact: true }).click()
  await expect(page).toHaveURL(new RegExp('week=' + second))
  await expect(math).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)

  await page.getByRole('link', { name: /^Личный кабинет/ }).click()
  await expect(page.getByRole('button',{name:'Выбрать доступное заведение'})).toHaveCount(0)
  await page.getByRole('button',{name:'Выйти'}).click()
  await login(page,'teacher-b@example.test')
  await expect(page.getByRole('link',{name:'Расписание'})).toBeVisible()
  await page.goto('/schedule?week='+first)
  await expect(page.getByRole('link',{name:/Информатика/}).first()).toBeVisible()

})

test('администратор создает, переносит и отменяет занятие в интерфейсе', async ({ page }) => {
  // Чтение справочников использует локальный API. Изменения расписания остаются в тесте.
  const lesson = {
    id: 9201, discipline: { id: 1, name: 'Математика' },
    teacher: { id: 1, name: 'teacher@example.test' }, groups: [{ id: 1, name: 'ПМИ249' }],
    startsAt: '', endsAt: '', cancelled: false, pairNumber: null, seriesId: undefined as number | undefined,
    type: 'unspecified', format: 'unspecified', topic: '', room: '', address: '', meetingUrl: '', description: '',
  }
  const writes: object[] = []
  await page.route('**/api/schedule/lessons**', async route => {
    const request = route.request()
    const url = new URL(request.url())
    if (request.method() === 'GET') {
      if (url.pathname !== endpoint) {
        return route.fulfill({ json: { ...lesson, materials: [], assignments: [] } })
      }
      const weekStart = url.searchParams.get('week') ?? first
      const isInWeek = lesson.startsAt && (lesson.startsAt.slice(0, 10) < second ? first : second) === weekStart
      return route.fulfill({ json: { weekStart, timeZone: 'Europe/Moscow', slots, lessons: isInWeek ? [lesson] : [] } })
    }
    const data = request.postDataJSON()
    writes.push(data)
    if (data.action === 'cancel') lesson.cancelled = true
    else if (data.action === 'edit') Object.assign(lesson, data.info)
    else {
      lesson.startsAt = data.startsAt
      lesson.endsAt = data.endsAt
      if (request.method() === 'POST') Object.assign(lesson, {
        type: data.type, format: data.format, topic: data.topic, room: data.room, address: data.address, description: data.description,
        seriesId: data.repeatWeekly ? 1 : undefined,
      })
    }
    return route.fulfill({ status: request.method() === 'POST' ? 201 : 200, json: lesson })
  })

  await page.goto('/login')
  await login(page, 'admin@example.test')
  await page.getByRole('link', { name: 'Расписание', exact: true }).click()
  await expect(page.getByText('На этой неделе занятий нет.')).toBeVisible()
  const groupsRequest = page.waitForResponse(response => response.url().endsWith('/groups') && response.ok())
  await page.getByRole('button', { name: 'Создать занятие' }).click()
  const groups: { id: number; name: string }[] = await (await groupsRequest).json()
  const groupId = groups.find(group => group.name === 'ПМИ249')?.id
  expect(groupId).toBeDefined()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Дисциплина').selectOption({ label: 'Математика' })
  await dialog.getByRole('searchbox', {name:'Поиск преподавателя'}).fill('Алексей Смирнов')
  const teacherOption = dialog.getByRole('list', {name:'Результаты поиска'}).getByRole('button').filter({hasText:'teacher@example.test'})
  await expect(teacherOption).toContainText('Смирнов Алексей')
  await teacherOption.click()
  const groupSearch = dialog.getByRole('searchbox', { name: 'Поиск группы' })
  await groupSearch.fill('пми24')
  await dialog.getByRole('button', { name: 'Добавить группу ПМИ249', exact: true }).click()
  await groupSearch.fill('248')
  await groupSearch.press('Enter')
  await expect(dialog.getByRole('button', { name: 'Убрать группу ПМИ249', exact: true })).toBeVisible()
  await dialog.getByRole('button', { name: 'Убрать группу ЭАД248', exact: true }).click()
  await groupSearch.fill('249')
  await expect(dialog.getByText('Новых групп по этому запросу нет.')).toBeVisible()
  await expect(dialog.getByRole('button', { name: 'Добавить группу ПМИ249', exact: true })).toHaveCount(0)
  const start = dialog.getByRole('group', { name: 'Начало', exact: true })
  const end = dialog.getByRole('group', { name: 'Окончание', exact: true })
  await expect(dialog.getByText('Часовой пояс заведения', { exact: false })).toHaveCount(0)
  await expect(start.getByLabel('Время')).toHaveValue('09:00')
  await dialog.getByLabel('Номер пары').selectOption('2')
  await expect(start.getByLabel('Время')).toHaveValue('09:30')
  await expect(end.getByLabel('Время')).toHaveValue('10:50')
  await start.getByLabel('Время').fill('24:00')
  expect(await start.getByLabel('Время').evaluate((input: HTMLInputElement) => input.validity.patternMismatch)).toBe(true)
  await start.getByLabel('Дата').fill('2026-12-11')
  await start.getByLabel('Время').fill('1900')
  await expect(start.getByLabel('Время')).toHaveValue('19:00')
  await end.getByLabel('Дата').fill('2026-12-11')
  await end.getByLabel('Время').fill('20:30')
  await dialog.getByLabel('Тип занятия').selectOption('seminar')
  await dialog.getByLabel('Тема занятия').fill('Графы')
  await dialog.getByLabel('Аудитория').fill('305')
  await dialog.getByLabel('Адрес здания').fill('Покровский бульвар, 11')
  await dialog.getByLabel('Дополнительная информация').fill('Взять ноутбук')
  await dialog.getByRole('checkbox', {name:'Повторять каждую неделю'}).check()
  await dialog.getByRole('button', { name: 'Создать занятие' }).click()
  await expect(dialog.getByText(/19:00–20:30/)).toBeVisible()
  await expect(dialog.getByText('Семинар')).toBeVisible()
  await expect(dialog.getByText('Графы')).toBeVisible()
  await expect(dialog.getByText(/Аудитория 305, Покровский бульвар, 11/)).toBeVisible()
  await dialog.getByRole('button', { name: 'Редактировать', exact: true }).click()
  await expect(dialog.getByRole('radio', { name: 'Только это занятие' })).toBeChecked()
  await dialog.getByRole('radio', { name: 'Все занятия серии', exact: true }).check()
  await dialog.getByLabel('Формат занятия').selectOption('online')
  await expect(dialog.getByLabel('Аудитория')).toHaveCount(0)
  await dialog.getByLabel('Ссылка на онлайн-занятие').fill('https://example.test/lesson')
  await dialog.getByRole('button', { name: 'Сохранить', exact: true }).click()
  await expect(dialog.getByRole('link', { name: 'Подключиться к занятию' })).toHaveAttribute('href', 'https://example.test/lesson')
  await dialog.getByRole('button', { name: 'Перенести', exact: true }).click()
  await expect(start.getByLabel('Время')).toHaveValue('19:00')
  await start.getByLabel('Дата').fill('2026-12-14')
  await start.getByLabel('Время').fill('18:00')
  await end.getByLabel('Дата').fill('2026-12-14')
  await end.getByLabel('Время').fill('19:30')
  await dialog.getByRole('button', { name: 'Подтвердить перенос' }).click()
  await expect(page).toHaveURL(/\/schedule\/lessons\/9201\?week=2026-12-14$/)
  await expect(dialog.getByText(/18:00–19:30/)).toBeVisible()
  await dialog.getByRole('button', { name: 'Отменить занятие', exact: true }).click()
  await expect(dialog.getByText(/Понедельник, 14 декабря/)).toBeVisible()
  await dialog.getByRole('button', { name: 'Подтвердить отмену' }).click()
  await expect(dialog.getByText('Занятие отменено', { exact: true })).toBeVisible()
  await dialog.getByRole('button', { name: 'Закрыть' }).click()
  await expect(page.getByRole('link', { name: /Математика.*Отменено/ })).toBeVisible()
  expect(writes).toEqual([
    expect.objectContaining({ repeatWeekly: true, groupIds: [groupId], startsAt: '2026-12-11T16:00:00.000Z', endsAt: '2026-12-11T17:30:00.000Z', type: 'seminar', format: 'offline', topic: 'Графы', room: '305', address: 'Покровский бульвар, 11' }),
    expect.objectContaining({ action: 'edit', scope: 'series', info: expect.objectContaining({ format: 'online', meetingUrl: 'https://example.test/lesson', room: '', address: '' }) }),
    { action: 'move', startsAt: '2026-12-14T15:00:00.000Z', endsAt: '2026-12-14T16:30:00.000Z' },
    { action: 'cancel' },
  ])
})

test('администратор ищет группу и фильтрует расписание на разных неделях', async ({ page }) => {
  const pmi249 = { id: 21, name: 'ПМИ249' }
  const ead248 = { id: 22, name: 'ЭАД248' }
  const baseLesson = { teacher: { id: 1, name: 'teacher@example.test' }, cancelled: false }
  const weekOne = [
    { ...baseLesson, id: 51, discipline: { id: 1, name: 'Математика' }, groups: [pmi249],
      startsAt: '2026-12-07T07:00:00Z', endsAt: '2026-12-07T08:30:00Z' },
    { ...baseLesson, id: 52, discipline: { id: 2, name: 'История' }, groups: [ead248],
      startsAt: '2026-12-08T07:00:00Z', endsAt: '2026-12-08T08:30:00Z' },
    { ...baseLesson, id: 53, discipline: { id: 3, name: 'Информатика' }, groups: [pmi249, ead248],
      startsAt: '2026-12-09T07:00:00Z', endsAt: '2026-12-09T08:30:00Z' },
  ]
  await page.route(/\/api\/administration\/institutions\/\d+\/groups$/, route => route.fulfill({ json: [pmi249, ead248] }))
  await page.route('**/api/schedule/lessons?**', route => {
    const weekStart = new URL(route.request().url()).searchParams.get('week') ?? first
    return route.fulfill({ json: {
      weekStart, timeZone: 'Europe/Moscow',
      lessons: weekStart === first ? weekOne : [{ ...weekOne[1], startsAt: '2026-12-15T07:00:00Z', endsAt: '2026-12-15T08:30:00Z' }],
    } })
  })

  await page.goto('/schedule?week=' + first)
  await login(page, 'admin@example.test')
  const math = page.getByRole('link', { name: /Математика/ })
  const history = page.getByRole('link', { name: /История/ })
  const joint = page.getByRole('link', { name: /Информатика/ })
  await expect(math).toBeVisible()
  await expect(history).toBeVisible()

  const filter = page.locator('.schedule-group-filter')
  const summary = filter.locator('summary')
  const search = filter.getByRole('searchbox', { name: 'Поиск группы' })
  await summary.click()
  await search.fill('пми249')
  await expect(filter.getByRole('button', { name: 'ЭАД248', exact: true })).toHaveCount(0)
  await filter.getByRole('button', { name: 'ПМИ249', exact: true }).click()
  await expect(summary).toContainText('ПМИ249')
  await expect(math).toBeVisible()
  await expect(joint).toBeVisible()
  await expect(history).toHaveCount(0)

  await page.getByRole('button', { name: 'Выбрать неделю в календаре' }).click()
  await page.getByRole('button', { name: '14–20 декабря 2026', exact: true }).click()
  await expect(page).toHaveURL(/week=2026-12-14&group=21$/)
  await expect(page.getByText('На этой неделе у выбранной группы занятий нет.')).toBeVisible()
  await page.reload()
  await expect(summary).toContainText('ПМИ249')
  await expect(history).toHaveCount(0)
  await summary.click()
  await filter.getByRole('button', { name: 'Все группы', exact: true }).click()
  await expect(history).toBeVisible()
  await expect(summary).toContainText('Все группы')
  await expect(page).toHaveURL(/week=2026-12-14$/)
})

test('календарь переключает целые недели и сетка пар сохраняется', async ({ page }) => {
  let saved = slots.map(slot => ({ ...slot }))
  await page.route('**/api/schedule/lessons?**', route => {
    const weekStart = new URL(route.request().url()).searchParams.get('week') ?? '2026-12-28'
    return route.fulfill({ json: { weekStart, timeZone: 'Europe/Moscow', slots: saved, lessons: [] } })
  })
  await page.route('**/api/schedule/slots?**', route => {
    expect(route.request().method()).toBe('PUT')
    saved = route.request().postDataJSON().slots
    return route.fulfill({ json: { slots: saved } })
  })
  await page.goto('/schedule?week=2026-12-28')
  await login(page, 'admin@example.test')
  await expect(page.locator('.schedule-day')).toHaveCount(7)
  await expect(page.getByRole('navigation', { name: 'Недели расписания' })).toContainText('28 декабря 2026 – 3 января 2027')
  await page.getByRole('button', { name: 'Выбрать неделю в календаре' }).click()
  await page.getByRole('button', { name: 'Следующий месяц' }).click()
  await page.getByRole('button', { name: '4–10 января 2027', exact: true }).click()
  await expect(page).toHaveURL(/week=2027-01-04$/)
  await expect(page.locator('.schedule-day').first()).toHaveAttribute('data-day', '2027-01-04')
  await page.getByRole('button', { name: 'Предыдущая неделя' }).click()
  await expect(page).toHaveURL(/week=2026-12-28$/)
  await page.getByRole('button', { name: 'Сетка пар' }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('2 пара, начало').fill('08:00')
  await dialog.getByRole('button', { name: 'Сохранить сетку' }).click()
  await expect(dialog.getByRole('alert')).toContainText('без пересечений')
  await dialog.getByLabel('2 пара, начало').fill('09:40')
  await dialog.getByRole('button', { name: 'Сохранить сетку' }).click()
  await expect(page.getByText('Сетка пар сохранена.')).toBeVisible()
  await page.getByRole('button', { name: 'Сетка пар' }).click()
  await expect(dialog.getByLabel('2 пара, начало')).toHaveValue('09:40')
  await dialog.getByRole('button', { name: 'Закрыть' }).click()
  expect(saved[1].startsAt).toBe('09:40')
})

test('при открытии расписания текущий день расположен под закрепленной панелью', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'no-preference' })
  await page.addInitScript(() => {
    const scrollIntoView = Element.prototype.scrollIntoView
    Element.prototype.scrollIntoView = function (options) {
      if (this.matches('.schedule-day') && typeof options === 'object') {
        document.documentElement.dataset.scheduleScroll = options.behavior
      }
      scrollIntoView.call(this, options)
    }
  })
  await page.goto('/login')
  await login(page, 'admin@example.test')
  await page.getByRole('link', { name: 'Расписание', exact: true }).click()
  await expect(page.locator('.schedule-day')).toHaveCount(7)
  await expect(page.locator('.schedule-today')).toBeVisible()
  async function position() {
    return page.evaluate(() => {
      const toolbar = document.querySelector<HTMLElement>('.schedule-toolbar')!
      const day = document.querySelector<HTMLElement>('.schedule-today')!.closest<HTMLElement>('.schedule-day')!
      return {
        dayTop: day.getBoundingClientRect().top,
        toolbarBottom: toolbar.getBoundingClientRect().bottom,
        toolbarTop: toolbar.getBoundingClientRect().top,
        blur: getComputedStyle(toolbar).backdropFilter,
      }
    })
  }
  await expect(page.locator('html')).toHaveAttribute('data-schedule-scroll', 'smooth')
  await expect.poll(async () => {
    const { dayTop, toolbarBottom } = await position()
    return dayTop >= toolbarBottom && dayTop - toolbarBottom < 80
  }).toBe(true)
  const top = (await position()).toolbarTop
  await page.evaluate(() => window.scrollBy(0, 60))
  expect(Math.abs((await position()).toolbarTop - top)).toBeLessThan(2)
  expect((await position()).blur).toContain('blur')
})

test('преподаватель редактирует детали и отменяет свое предстоящее занятие', async ({ page }) => {
  await page.goto('/login')
  await login(page, 'teacher@example.test')
  await page.getByRole('link', { name: 'Расписание' }).waitFor()
  const session = await (await page.request.get('/api/account/session')).json()
  const start = new Date(Date.now() + 7 * 86_400_000)
  const end = new Date(+start + 80 * 60_000)
  const monday = new Date(start)
  monday.setUTCDate(monday.getUTCDate() - (monday.getUTCDay() + 6) % 7)
  const weekStart = monday.toISOString().slice(0, 10)
  let lesson = {
    id: 9183, discipline: { id: 1, name: 'Проверка занятия' },
    teacher: { id: session.user.id, name: 'Алексей Смирнов' }, groups: [],
    startsAt: start.toISOString(), endsAt: end.toISOString(), cancelled: false, pairNumber: 1, seriesId: 2,
    type: 'lecture', format: 'online', topic: '', description: '', room: '', address: '',
    meetingUrl: '', materials: [], assignments: [],
  }
  await page.route('**/api/schedule/lessons**', async route => {
    const request = route.request()
    if (request.method() === 'PATCH') {
      const body = request.postDataJSON()
      if (body.action === 'edit') {
        expect(body.scope).toBe('occurrence')
        expect(body.info).toMatchObject({ format: 'offline', topic: 'Новая тема', room: '305', address: 'Покровский бульвар, 11', meetingUrl: '' })
        lesson = { ...lesson, ...body.info }
      } else {
        expect(body).toEqual({ action: 'cancel' })
        lesson = { ...lesson, cancelled: true }
      }
      return route.fulfill({ json: lesson })
    }
    const detail = new URL(request.url()).pathname.endsWith('/9183')
    return route.fulfill({ json: detail ? lesson : { weekStart, timeZone: 'Europe/Moscow', lessons: [lesson], slots: [] } })
  })
  await page.goto('/schedule/lessons/9183?week=' + weekStart)
  await expect(page.getByRole('button', { name: 'Перенести' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Редактировать детали' }).click()
  await page.getByLabel('Формат занятия').selectOption('offline')
  await expect(page.getByRole('radio', { name: 'Только это занятие' })).toBeChecked()
  await expect(page.getByRole('radio', { name: 'Все предстоящие занятия серии' })).toBeVisible()
  await page.getByLabel('Тема занятия').fill('Новая тема')
  await expect(page.getByLabel('Ссылка на онлайн-занятие')).toHaveCount(0)
  await page.getByLabel('Аудитория').fill('305')
  await page.getByLabel('Адрес здания').fill('Покровский бульвар, 11')
  await page.getByRole('button', { name: 'Сохранить', exact: true }).click()
  await expect(page.getByRole('dialog')).toContainText('Новая тема')
  await expect(page.getByRole('dialog')).toContainText('Покровский бульвар, 11')
  await page.getByRole('button', { name: 'Отменить занятие', exact: true }).click()
  await page.getByRole('button', { name: 'Подтвердить отмену' }).click()
  await expect(page.getByRole('dialog')).toContainText('Занятие отменено')
  await expect(page.getByRole('button', { name: 'Редактировать детали' })).toHaveCount(0)
})
