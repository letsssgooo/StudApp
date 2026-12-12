import { expect, test, type Page } from '@playwright/test'

const first = '2026-12-07'
const second = '2026-12-14'
const endpoint = '/api/schedule/lessons'

async function login(page: Page, email: string) {
  const password = process.env.TEST_USERS_PASSWORD
  if (!password) throw new Error('Укажите пароль тестовых пользователей в TEST_USERS_PASSWORD.')
  await page.getByLabel('Email', { exact: true }).fill(email)
  await page.getByLabel('Пароль', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Войти', exact: true }).click()
}

test('студент открывает расписание по ссылке, меняет неделю и заведение', async ({ page }) => {
  await page.goto('/schedule?week=' + first)
  await login(page, 'student@example.test')
  await page.getByRole('button', { name: 'Заведение А' }).click()
  const math = page.getByRole('link', { name: /Математика.*А-101/ }).first()
  await expect(math).toBeVisible()
  await expect(page.getByRole('navigation', { name: 'Недели расписания' })).toContainText('7–13 декабря 2026')
  await expect(page.getByText('Europe/Moscow', { exact: true })).toHaveCount(0)
  await expect(page.getByRole('link', { name: /А-102/ })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Создать занятие' })).toHaveCount(0)
  await math.click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByRole('heading', { name: 'Математика' })).toBeVisible()
  await page.reload()
  await expect(dialog.getByText('teacher@example.test')).toBeVisible()
  await expect(dialog.getByText('А-101')).toBeVisible()
  await expect(dialog.getByRole('button', { name: 'Перенести' })).toHaveCount(0)
  await page.keyboard.press('Escape')
  await expect(dialog).toHaveCount(0)
  await page.getByRole('button', { name: 'Следующая', exact: true }).click()
  await expect(page).toHaveURL(new RegExp('week=' + second))
  await expect(math).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)

  await page.getByRole('button', { name: 'Личный кабинет' }).click()
  await page.getByRole('button', { name: 'Сменить заведение' }).click()
  await page.getByRole('button', { name: 'Заведение Б' }).click()
  await page.getByRole('button', { name: 'Расписание', exact: true }).click()
  await expect(page.getByText('Заведение Б', { exact: true })).toBeVisible()
  await page.goto('/schedule?week=' + first)
  await expect(page.getByRole('link', { name: /Информатика.*Б-101/ })).toBeVisible()
  await expect(math).toHaveCount(0)
})

test('администратор создает, переносит и отменяет занятие в интерфейсе', async ({ page }) => {
  // Чтение справочников использует локальный API. Изменения расписания остаются в тесте.
  const lesson = {
    id: 9201, discipline: { id: 1, name: 'Математика' },
    teacher: { id: 1, name: 'teacher@example.test' }, groups: [{ id: 1, name: 'А-101' }],
    startsAt: '', endsAt: '', cancelled: false,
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
      return route.fulfill({ json: { weekStart, timeZone: 'Europe/Moscow', lessons: isInWeek ? [lesson] : [] } })
    }
    const data = request.postDataJSON()
    writes.push(data)
    if (data.action === 'cancel') lesson.cancelled = true
    else {
      lesson.startsAt = data.startsAt
      lesson.endsAt = data.endsAt
    }
    return route.fulfill({ status: request.method() === 'POST' ? 201 : 200, json: lesson })
  })

  await page.goto('/')
  await login(page, 'admin@example.test')
  await page.getByRole('button', { name: 'Расписание', exact: true }).click()
  await expect(page.getByText('На этой неделе занятий нет.')).toBeVisible()
  const groupsRequest = page.waitForResponse(response => response.url().endsWith('/groups') && response.ok())
  await page.getByRole('button', { name: 'Создать занятие' }).click()
  const groups: { id: number; name: string }[] = await (await groupsRequest).json()
  const groupId = groups.find(group => group.name === 'А-101')?.id
  expect(groupId).toBeDefined()
  const dialog = page.getByRole('dialog')
  await dialog.getByLabel('Дисциплина').selectOption({ label: 'Математика' })
  await dialog.getByLabel('Email преподавателя').fill('teacher@example.test')
  const groupSearch = dialog.getByRole('searchbox', { name: 'Поиск группы' })
  await groupSearch.fill('а-10')
  await dialog.getByRole('button', { name: 'Добавить группу А-101', exact: true }).click()
  await groupSearch.fill('102')
  await groupSearch.press('Enter')
  await expect(dialog.getByRole('button', { name: 'Убрать группу А-101', exact: true })).toBeVisible()
  await dialog.getByRole('button', { name: 'Убрать группу А-102', exact: true }).click()
  await groupSearch.fill('101')
  await expect(dialog.getByText('Новых групп по этому запросу нет.')).toBeVisible()
  await expect(dialog.getByRole('button', { name: 'Добавить группу А-101', exact: true })).toHaveCount(0)
  const start = dialog.getByRole('group', { name: 'Начало', exact: true })
  const end = dialog.getByRole('group', { name: 'Окончание', exact: true })
  await expect(dialog.getByText('Часовой пояс заведения', { exact: false })).toHaveCount(0)
  await expect(start.getByLabel('Время')).toHaveValue('09:00')
  await start.getByLabel('Время').fill('24:00')
  expect(await start.getByLabel('Время').evaluate((input: HTMLInputElement) => input.validity.patternMismatch)).toBe(true)
  await start.getByLabel('Дата').fill('2026-12-11')
  await start.getByLabel('Время').fill('1900')
  await expect(start.getByLabel('Время')).toHaveValue('19:00')
  await end.getByLabel('Дата').fill('2026-12-11')
  await end.getByLabel('Время').fill('20:30')
  await dialog.getByRole('button', { name: 'Создать занятие' }).click()
  await expect(dialog.getByText(/19:00–20:30/)).toBeVisible()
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
    expect.objectContaining({ groupIds: [groupId], startsAt: '2026-12-11T16:00:00.000Z', endsAt: '2026-12-11T17:30:00.000Z' }),
    { action: 'move', startsAt: '2026-12-14T15:00:00.000Z', endsAt: '2026-12-14T16:30:00.000Z' },
    { action: 'cancel' },
  ])
})
