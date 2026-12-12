import { expect, test, type Page } from '@playwright/test'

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

test('выбор заведения, сохранение выбора и выход из кабинета', async ({
  page, context, playwright, baseURL,
}) => {
  await login(page, studentEmail, testUsersPassword())
  await page.getByRole('button', { name: 'Заведение А' }).click()
  await expect(page.getByText('Студент', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Сменить заведение' }).click()
  await page.getByRole('button', { name: 'Заведение Б' }).click()
  await expect(page.getByText('Преподаватель', { exact: true })).toBeVisible()
  await expect(page.getByText('Студент', { exact: true })).toHaveCount(0)
  await page.reload()
  await expect(page.getByText('Преподаватель', { exact: true })).toBeVisible()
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
    user: { email: studentEmail }, currentInstitution: { id: 2 }, roles: ['Преподаватель'],
  })

  const secondTab = await context.newPage()
  await secondTab.goto('/cabinet?from=bookmark')
  await expect(secondTab.getByText('Преподаватель', { exact: true })).toBeVisible()
  await secondTab.goto('/cabinet')
  await expect(secondTab.getByText('Преподаватель', { exact: true })).toBeVisible()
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

test('пользователь без членства видит пояснение и может выйти', async ({ page }) => {
  await login(page, 'empty@example.test', testUsersPassword())
  await expect(page.getByRole('heading', { name: 'Нет доступных заведений' })).toBeVisible()
  await expect(page.getByText(/обратитесь к администрации/i)).toBeVisible()
  await page.getByRole('button', { name: 'Выйти' }).click()
  await expect(page.getByRole('button', { name: 'Войти' })).toBeVisible()
})

test('пользователь с одним заведением сразу попадает в кабинет', async ({ page }) => {
  await login(page, 'single@example.test', testUsersPassword())
  await expect(page.getByText('Студент', { exact: true })).toBeVisible()
  await expect(page.getByText('Заведение А', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Выйти' }).click()
})
