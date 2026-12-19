import { expect, test, type Page } from '@playwright/test'
import { randomUUID } from 'node:crypto'

const sessionPath = '/api/account/session'
const studentEmail = 'student@example.test'

async function login(page: Page, email: string, password: string) {
  await page.goto('/cabinet')
  await page.getByLabel('Email', { exact: true }).fill(email)
  await page.getByLabel('Пароль', { exact: true }).fill(password)
  await page.getByLabel('Пароль', { exact: true }).press('Enter')
}

function testUsersPassword() {
  const password = process.env.TEST_USERS_PASSWORD
  if (!password) throw new Error('Укажите TEST_USERS_PASSWORD, использованный при подготовке тестовых пользователей.')
  return password
}

test('единственное заведение, сохранение сессии и выход из кабинета', async ({
  page, context, playwright, baseURL,
}) => {
  await login(page, studentEmail, testUsersPassword())
  await expect(page.getByText('Студент', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Выбрать доступное заведение' })).toHaveCount(0)
  await page.reload()
  await expect(page.getByText('Студент', { exact: true })).toBeVisible()
  const fitsViewport = await page.evaluate(() => (
    document.documentElement.scrollWidth <= document.documentElement.clientWidth
  ))
  expect(fitsViewport).toBe(true)

  const foreign = await context.request.put(sessionPath + '/institution', {
    headers: { Origin: new URL(page.url()).origin },
    data: { institutionId: 3 },
  })
  expect(foreign.status()).toBe(403)
  const session = await context.request.get(sessionPath)
  expect(await session.json()).toMatchObject({
    user: { email: studentEmail }, currentInstitution: { name: 'Заведение А' }, roles: ['Студент'],
  })

  const secondTab = await context.newPage()
  await secondTab.goto('/cabinet?from=bookmark')
  await expect(secondTab.getByText('Студент', { exact: true })).toBeVisible()
  await secondTab.goto('/cabinet')
  await expect(secondTab.getByText('Студент', { exact: true })).toBeVisible()
  const beforeLogout = await context.storageState()
  await page.getByRole('button', { name: 'Выйти' }).click()
  await expect(page.getByRole('button', { name: 'Войти' })).toBeVisible()
  await secondTab.goBack()
  await expect(secondTab.getByRole('button', { name: 'Войти' })).toBeVisible()
  await secondTab.goto('/cabinet')
  await expect(secondTab.getByRole('button', { name: 'Войти' })).toBeVisible()

  const oldSession = await playwright.request.newContext({ baseURL, storageState: beforeLogout })
  try {
    expect((await oldSession.get(sessionPath)).status()).toBe(401)
  } finally {
    await oldSession.dispose()
  }
})

test('ошибочный вход не открывает сессию', async ({ page, context }) => {
  for (const email of [studentEmail, 'unknown@example.test']) {
    await login(page, email, testUsersPassword() + '-invalid')
    await expect(page.getByRole('alert')).toHaveText('Неверный email или пароль.')
    expect((await context.request.get(sessionPath)).status()).toBe(401)
  }
})

test('пользователь без членства может подать и отозвать заявку', async ({ page }) => {
  const email = 'cabinet-' + randomUUID() + '@example.test'
  const password = testUsersPassword()
  await page.goto('/login')
  const origin = new URL(page.url()).origin
  expect((await page.request.post('/api/account/register',{headers:{Origin:origin},data:{email,password,firstName:'Иван',lastName:'Тестов'}})).status()).toBe(201)
  await login(page,email,password)
  await expect(page.getByRole('heading',{name:'Личный кабинет'})).toBeVisible()
  await page.getByRole('button',{name:'Подать заявку'}).click()
  const dialog=page.getByRole('dialog')
  await dialog.getByRole('button',{name:'Заведение А',exact:true}).click()
  await dialog.getByLabel('Роль',{exact:true}).selectOption('student')
  await dialog.getByRole('button',{name:'ПМИ249',exact:true}).click()
  await dialog.getByRole('button',{name:'Отправить заявку'}).click()
  await expect(page.getByRole('heading',{name:'Заявка отправлена'})).toBeVisible()
  await page.getByRole('button',{name:'Отозвать заявку',exact:true}).click()
  await dialog.getByRole('button',{name:'Подтвердить отзыв заявки'}).click()
  await expect(page.getByText('Отозвана',{exact:true})).toBeVisible()
})
test('пользователь с одним заведением сразу попадает в кабинет', async ({ page }) => {
  await login(page, 'single@example.test', testUsersPassword())
  await expect(page.getByText('Студент', { exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Личный кабинет — Кузнецова Анна' })).toBeVisible()
  await expect(page.getByRole('navigation', { name: 'Основная навигация' }).getByText('Заведение А', { exact: true })).toBeVisible()
  const personal = page.getByRole('region', { name: 'Данные учетной записи' })
  const academic = page.getByRole('region', { name: 'Учебные данные и заявки' })
  await expect(personal.getByText('Учебное заведение', { exact: true })).toHaveCount(0)
  await expect(academic.getByText('Заведение А', { exact: true })).toBeVisible()
  const mutations: string[] = []
  page.on('request', request => {
    if (new URL(request.url()).pathname.startsWith('/api/account/') && request.method() !== 'GET') mutations.push(request.url())
  })
  await personal.getByRole('button', { name: 'Редактировать ФИО' }).click()
  const dialog = page.getByRole('dialog', { name: 'Редактирование ФИО' })
  await expect(dialog.getByLabel('Фамилия')).toHaveValue('Кузнецова')
  await expect(dialog.getByLabel('Имя', { exact: true })).toHaveValue('Анна')
  await expect(dialog.getByLabel('Отчество')).toHaveValue('Сергеевна')
  await expect(dialog.getByLabel('Email')).toHaveCount(0)
  await dialog.getByRole('button', { name: 'Сохранить' }).click()
  await expect(dialog).toHaveCount(0)
  expect(mutations.some(url => url.endsWith('/profile'))).toBe(true)
  await expect(personal.getByText('Кузнецова', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Выйти' }).click()
})
