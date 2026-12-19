import { expect, test, type Page } from '@playwright/test'

async function login(page: Page, email: string) {
  const password = process.env.TEST_USERS_PASSWORD
  if (!password) throw new Error('Укажите пароль тестовых пользователей в TEST_USERS_PASSWORD.')
  await page.goto('/login')
  await page.getByLabel('Email', { exact: true }).fill(email)
  await page.getByLabel('Пароль', { exact: true }).fill(password)
  await page.getByRole('button', { name: 'Войти' }).click()
}

async function checkWidth(page: Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
}

test('администратор ведет состав группы и меняет роль в этой группе', async ({ page }, info) => {
  const admin = info.project.name === 'desktop' ? 'admin@example.test' : 'admin-b@example.test'
  const email = admin
  const group = 'Практикум ' + Date.now()
  const dialog = page.getByRole('dialog')
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  const confirm = (name: string) => dialog.getByRole('button', { name, exact: true }).click()

  await login(page, admin)
  await page.getByRole('link', { name: 'Группы и роли', exact: true }).click()
  const navigation = page.getByRole('navigation', { name: 'Администрирование' })
  await expect(navigation.getByRole('button')).toHaveCount(2)
  await expect(navigation.getByRole('button', { name: 'Группы', exact: true })).toBeVisible()
  await expect(navigation.getByRole('button', { name: 'Участники', exact: true })).toBeVisible()
  await button('Создать группу').click()
  await dialog.getByLabel('Название группы').fill(group)
  await confirm('Создать группу')
  await expect(page.getByRole('heading', { name: group })).toBeVisible()
  await expect(page.getByText('В этой группе пока нет участников.')).toBeVisible()

  for (let attempt = 0; attempt < 2; attempt++) {
    await button('Добавить в группу').click()
    await dialog.getByRole('searchbox', { name: 'Поиск участника' }).fill(attempt === 0 ? (info.project.name === 'desktop' ? 'Андрей Волков' : 'Елена Морозова') : email)
    const candidate = dialog.getByRole('list', { name: 'Результаты поиска' }).getByRole('button').filter({ has: page.getByText(email, { exact: true }) })
    await expect(candidate).toContainText(info.project.name === 'desktop' ? 'Волков Андрей' : 'Морозова Елена')
    await candidate.click()
    await confirm('Добавить в группу')
    await expect(dialog).toHaveCount(0)
  }
  await expect(page.getByRole('heading', { name: 'Состав группы 1' })).toBeVisible()
  await page.locator('.adm-person').filter({ hasText: email }).click()
  await button('Назначить роль').click()
  await dialog.getByLabel('Область действия').selectOption({ label: 'Группа ' + group })
  await confirm('Назначить роль')
  const assignment = page.locator('.adm-row').filter({ has: page.getByText(group, { exact: true }) })
  await expect(assignment).toContainText('Студент')
  await assignment.getByRole('button', { name: 'Снять роль' }).click()
  await dialog.press('Escape')
  await expect(assignment).toBeVisible()
  await assignment.getByRole('button', { name: 'Снять роль' }).click()
  await confirm('Снять роль')
  await expect(assignment).toHaveCount(0)

  await navigation.getByRole('button', { name: 'Группы', exact: true }).click()
  await page.getByRole('searchbox').fill(group)
  await button(group).click()
  await button('Исключить из группы ' + email).click()
  await confirm('Исключить из группы')
  await expect(page.getByText('В этой группе пока нет участников.')).toBeVisible()
  await checkWidth(page)
})

test('преподаватель меняет назначение ассистента в своей дисциплине', async ({ page, browser }, info) => {
  const email = info.project.name === 'desktop' ? 'single@example.test' : 'student@example.test'
  await login(page, 'teacher@example.test')
  await page.getByRole('link', { name: 'Ассистенты дисциплин' }).click()
  await expect(page.getByRole('combobox', { name: 'Дисциплина' }).getByRole('option')).toHaveText(['Математика'])
  await page.getByRole('searchbox', { name: 'Поиск участника' }).fill(info.project.name === 'desktop' ? 'кузнецова анна' : 'Максим Соколов')
  const candidate = page.getByRole('list', { name: 'Результаты поиска' }).getByRole('button').filter({ has: page.getByText(email, { exact: true }) })
  await expect(candidate).toContainText(info.project.name === 'desktop' ? 'Кузнецова Анна' : 'Соколов Максим')
  await candidate.click()
  await page.getByRole('button', { name: 'Назначить ассистентом' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toContainText('Математика')
  await dialog.getByRole('button', { name: 'Назначить роль' }).click()
  await expect(page.getByText('Роль назначена.')).toBeVisible()
  const roster = page.getByRole('region', { name: 'Текущие ассистенты' })
  const card = roster.getByRole('listitem').filter({ hasText: email })
  const remove = card.getByRole('button', { name: 'Снять роль ассистента ' + email, exact: true })
  await expect(card).toBeVisible()
  await page.reload()
  await expect(card).toBeVisible()

  const context = await browser.newContext({ baseURL: new URL(page.url()).origin })
  try {
    const cabinet = await context.newPage()
    await login(cabinet, email)
    await expect(cabinet.getByText('Ассистент', { exact: true })).toBeVisible()
    await remove.click()
    await expect(dialog).toContainText(email)
    await expect(dialog).toContainText('Математика')
    await dialog.getByRole('button', { name: 'Отмена' }).click()
    await expect(card).toBeVisible()
    await remove.click()
    await dialog.getByRole('button', { name: 'Снять роль' }).click()
    await expect(page.getByText('Роль снята.')).toBeVisible()
    await expect(card).toHaveCount(0)
    await expect(roster.getByText('Загружаем ассистентов…')).toHaveCount(0)
    await cabinet.reload()
    await expect(cabinet.getByText('Студент', { exact: true })).toBeVisible()
    await expect(cabinet.getByText('Ассистент', { exact: true })).toHaveCount(0)
    await checkWidth(page)
  } finally {
    await context.close()
  }
})

test('студент не может выбрать чужое заведение или открыть администрирование', async ({ page }) => {
  await login(page,'student@example.test')
  await expect(page.getByText('Студент',{exact:true})).toBeVisible()
  const switched=await page.request.put('/api/account/session/institution',{headers:{Origin:new URL(page.url()).origin},data:{institutionId:2}})
  expect(switched.status()).toBe(403)
  await page.goto('/administration')
  await expect(page).toHaveURL(/\/cabinet$/)
  await expect(page.getByRole('navigation',{name:'Администрирование'})).toHaveCount(0)
})
test('показывает 15 участников и добавляет следующие порции', async ({ page }) => {
  const members = Array.from({ length: 31 }, (_, index) => ({
    id: index + 1,
    email: 'participant-' + (index + 1) + '@example.test',
  }))
  const requested: number[] = []
  await page.route(/\/api\/administration\/institutions\/\d+\/members(?:\?.*)?$/, async route => {
    const after = Number(new URL(route.request().url()).searchParams.get('after') ?? 0)
    requested.push(after)
    if (after === 15 && requested.filter(cursor => cursor === 15).length === 1) {
      return route.fulfill({ status: 503 })
    }
    const items = members.slice(after, after + 15)
    return route.fulfill({ json: {
      items,
      ...(after + items.length < members.length ? { nextAfter: String(after + items.length) } : {}),
    } })
  })
  await page.route(/\/api\/administration\/institutions\/\d+\/members\/31\/roles$/, route => route.fulfill({ json: [] }))

  await login(page, 'admin@example.test')
  await page.getByRole('link', { name: 'Группы и роли', exact: true }).click()
  await page.getByRole('button', { name: 'Участники', exact: true }).click()
  await expect(page.getByRole('searchbox', { name: 'Поиск участника' })).toBeVisible()
  const list = page.getByRole('region', { name: 'Список участников' })
  const rows = list.getByRole('listitem')
  const more = list.getByRole('button', { name: 'Показать больше', exact: true })

  await expect(rows).toHaveCount(15)
  await more.click()
  await expect(list.getByRole('alert')).toBeVisible()
  await expect(rows).toHaveCount(15)
  await list.getByRole('button', { name: 'Повторить', exact: true }).click()
  await expect(rows).toHaveCount(30)
  await more.click()
  await expect(rows).toHaveCount(31)
  await expect(more).toHaveCount(0)
  await expect(rows).toHaveText(members.map(member => member.email))
  expect(requested).toEqual([0, 15, 15, 30])

  await list.getByRole('button', { name: 'participant-31@example.test', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'participant-31@example.test' })).toBeVisible()
  await expect(rows).toHaveCount(31)
})
