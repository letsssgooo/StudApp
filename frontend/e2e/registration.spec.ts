import { expect, test } from '@playwright/test'
import { randomUUID } from 'node:crypto'

test('регистрация, вход и получение членства в открытой сессии', async ({ page, browser, context, playwright, baseURL }) => {
  const adminPassword = process.env.TEST_USERS_PASSWORD
  if (!adminPassword) throw new Error('Укажите TEST_USERS_PASSWORD, использованный при подготовке тестовой базы.')
  const email = 'registered-' + randomUUID() + '@example.test'
  const password = 'Test-Registration-2026!'
  const register = page.getByRole('button', { name: 'Зарегистрироваться' })
  const repeat = page.getByLabel('Повторите пароль')
  await page.goto('/')
  await page.getByRole('link', { name: 'Создать учетную запись' }).click()
  await expect(page).toHaveURL(/\/register$/)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
  await page.getByLabel('Email', { exact: true }).fill('admin@example.test')
  await page.getByLabel('Пароль', { exact: true }).fill(password)
  await repeat.fill(password + '-different')
  await repeat.press('Enter')
  await expect(page.getByRole('alert')).toHaveText('Пароли не совпадают.')

  await repeat.fill(password)
  await register.click()
  await expect(page.getByRole('alert')).toContainText('email уже зарегистрирован')
  await page.getByLabel('Email', { exact: true }).fill(email.toUpperCase())
  await page.route('**/api/account/register', route => route.abort(), { times: 1 })
  await register.click()
  await expect(page.getByRole('alert')).toContainText('Проверьте подключение')
  await register.click()
  await expect(page).toHaveURL(/\/$/)
  await expect(page.getByRole('status')).toContainText('Учетная запись создана')
  await expect(page.getByLabel('Email', { exact: true })).toHaveValue(email)
  expect((await context.request.get('/api/account/session')).status()).toBe(401)
  await page.getByLabel('Пароль', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Войти', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Нет доступных заведений' })).toBeVisible()

  const secondTab = await context.newPage()
  await secondTab.goto('/administration')
  await expect(secondTab).toHaveURL(/\/cabinet$/)
  await expect(secondTab.getByRole('heading', { name: 'Нет доступных заведений' })).toBeVisible()

  const operator = await browser.newContext({ baseURL })
  try {
    const admin = await operator.newPage()
    await admin.goto('/')
    await admin.getByLabel('Email', { exact: true }).fill('admin@example.test')
    await admin.getByLabel('Пароль', { exact: true }).fill(adminPassword)
    await admin.getByRole('button', { name: 'Войти', exact: true }).click()
    await admin.getByRole('button', { name: 'Группы и роли' }).click()
    await admin.getByRole('button', { name: 'Участники', exact: true }).click()
    await admin.getByRole('button', { name: 'Добавить в заведение' }).click()
    const dialog = admin.getByRole('dialog')
    await dialog.getByLabel('Email участника').fill(email)
    await dialog.getByRole('button', { name: 'Добавить в заведение' }).click()
    await expect(admin.getByRole('heading', { name: email })).toBeVisible()
    await admin.getByRole('button', { name: 'Назначить роль' }).click()
    await dialog.getByRole('button', { name: 'Назначить роль' }).click()
    await expect(admin.getByText('Роль назначена.')).toBeVisible()
  } finally {
    await operator.close()
  }

  await secondTab.reload()
  await expect(secondTab.getByText('Заведение А', { exact: true })).toBeVisible()
  await expect(secondTab.getByText('Студент', { exact: true })).toBeVisible()
  const beforeLogout = await context.storageState()
  await secondTab.getByRole('button', { name: 'Выйти' }).click()
  await page.reload()
  await expect(page.getByRole('button', { name: 'Войти', exact: true })).toBeVisible()
  const expired = await playwright.request.newContext({ baseURL, storageState: beforeLogout })
  try {
    expect((await expired.get('/api/account/session')).status()).toBe(401)
  } finally {
    await expired.dispose()
  }
})
