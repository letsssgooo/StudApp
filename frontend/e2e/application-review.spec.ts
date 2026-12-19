import { expect, test, type Page } from '@playwright/test'
import { randomUUID } from 'node:crypto'

async function login(page: Page, email: string, password: string) {
  await page.goto('/login')
  await page.getByLabel('Email', { exact: true }).fill(email)
  await page.getByLabel('Пароль', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Войти', exact: true }).click()
}

test('назначение ответственного и рассмотрение заявки преподавателем', async ({ page, browser, baseURL }, info) => {
  const password = process.env.TEST_USERS_PASSWORD!
  const email = 'review-' + randomUUID() + '@example.test'
  const surname = 'Заявитель-' + info.project.name
  await page.goto('/login')
  const origin = new URL(page.url()).origin
  expect((await page.request.post('/api/account/register', { headers: { Origin: origin }, data: { email, password, firstName: 'Иван', lastName: surname } })).status()).toBe(201)
  await login(page, email, password)
  await page.getByRole('button', { name: 'Подать заявку' }).click()
  const form = page.getByRole('dialog')
  await form.getByRole('button', { name: 'Заведение А', exact: true }).click()
  await form.getByLabel('Роль', { exact: true }).selectOption('student')
  await form.getByRole('button', { name: 'ПМИ249', exact: true }).click()
  await form.getByRole('button', { name: 'Отправить заявку' }).click()
  await expect(page.getByRole('heading', { name: 'Заявка отправлена' })).toBeVisible()
  await page.getByRole('button', { name: 'Редактировать ФИО' }).click()
  await form.getByLabel('Имя', { exact: true }).fill('Александр')
  await form.getByRole('button', { name: 'Сохранить', exact: true }).click()
  await expect(page.getByRole('link', { name: 'Личный кабинет — ' + surname + ' Александр' })).toBeVisible()
  await page.getByRole('button', { name: 'Изменить заявку' }).click()
  await expect(form).toContainText('ПМИ249')
  await form.getByRole('button', { name: 'Сохранить заявку' }).click()
  await expect(form).toHaveCount(0)

  const operator = await browser.newContext({ baseURL, viewport: info.project.name === 'mobile' ? {width:360,height:800} : {width:1280,height:800} })
  try {
    const admin = await operator.newPage()
    await login(admin, 'admin@example.test', password)
    await admin.getByRole('link', { name: 'Группы и роли' }).click()
    await admin.getByRole('button', { name: 'ПМИ249', exact: true }).click()
    await expect(admin.getByRole('heading', { name: 'Ответственные за заявки' })).toBeVisible()
    await admin.getByRole('link', { name: 'Заявки', exact: true }).click()
    await admin.getByRole('searchbox', { name: 'Поиск', exact: true }).fill(email)
    await admin.locator('.application-queue-row').filter({ hasText: surname }).click()
    const detail = admin.getByRole('dialog')
    await expect(detail).toContainText('Александр')
    await detail.getByRole('button', { name: 'Назначить ответственного' }).click()
    await detail.getByLabel('Поиск по ФИО или email').fill('teacher@example.test')
    await detail.getByRole('button', { name: /Смирнов Алексей/ }).click()
    await detail.getByRole('button', { name: 'Сохранить' }).click()
    await expect(detail).toContainText('Смирнов Алексей')
    await detail.getByRole('button', { name: 'Закрыть' }).click()

    const teacherContext = await browser.newContext({ baseURL, viewport: info.project.name === 'mobile' ? {width:360,height:800} : {width:1280,height:800} })
    try {
      const teacher = await teacherContext.newPage()
      await login(teacher, 'teacher@example.test', password)
      await teacher.getByRole('link', { name: 'Ассистенты дисциплин' }).click()
      await teacher.getByRole('link', { name: 'Заявки', exact: true }).click()
      await teacher.getByRole('searchbox', { name: 'Поиск', exact: true }).fill(email)
      await teacher.locator('.application-queue-row').filter({ hasText: surname }).click()
      const review = teacher.getByRole('dialog')
      await expect(review).toContainText(email)
      await expect(review.getByRole('button', { name: 'Назначить ответственного' })).toHaveCount(0)
      await review.getByRole('button', { name: 'Одобрить', exact: true }).click()
      await expect(review).toHaveCount(0)
    } finally { await teacherContext.close() }
  } finally { await operator.close() }
  await page.reload()
  await expect(page.getByText('Одобрена', { exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Расписание' })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
})
