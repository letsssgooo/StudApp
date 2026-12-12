import { expect, test, type APIRequestContext } from '@playwright/test'

test('расписание: создание, перенос и отмена в двух сессиях API', async ({ playwright, baseURL }) => {
  const password = process.env.TEST_USERS_PASSWORD
  if (!baseURL || !password) throw new Error('Задайте TEST_USERS_PASSWORD для базы, подготовленной через make test-data')
  const options = { baseURL, extraHTTPHeaders: { Origin: process.env.APP_ORIGIN || new URL(baseURL).origin } }
  const admin = await playwright.request.newContext(options)
  const student = await playwright.request.newContext(options)
  const path = '/api/schedule/lessons'
  async function login(client: APIRequestContext, email: string) {
    expect((await client.post('/api/account/login', { data: { email, password } })).status()).toBe(204)
    const session = await (await client.get('/api/account/session')).json()
    const institution = session.institutions.find((item: { name: string }) => item.name === 'Заведение А')
    expect((await client.put('/api/account/session/institution', { data: { institutionId: institution.id } })).ok()).toBe(true)
  }
  try {
    await login(admin, 'admin@example.test')
    await login(student, 'student@example.test')
    const week = async (date: string) => {
      const response = await student.get(path, { params: { week: date } })
      expect(response.ok()).toBe(true)
      return (await response.json()).lessons
    }
    const [example] = await week('2026-12-14')
    const created = await admin.post(path, { data: {
      disciplineId: example.discipline.id, teacherId: example.teacher.id, groupIds: example.groups.map((g: {id: number}) => g.id),
      startsAt: '2026-12-11T15:00:00+03:00', endsAt: '2026-12-11T16:00:00+03:00',
    } })
    expect(created.status()).toBe(201)
    const { id } = await created.json()
    const link = path + '/' + id
    expect(await week('2026-12-07')).toEqual(expect.arrayContaining([expect.objectContaining({ id })]))
    const move = {action:'move', startsAt:'2026-12-14T00:00:00+03:00', endsAt:'2026-12-14T01:00:00+03:00'}
    expect((await student.patch(link, {data:move})).status()).toBe(403)
    expect((await admin.patch(link, {data:move})).ok()).toBe(true)
    expect(await week('2026-12-07')).not.toEqual(expect.arrayContaining([expect.objectContaining({ id })]))
    expect(await week('2026-12-14')).toEqual(expect.arrayContaining([expect.objectContaining({ id })]))
    expect((await admin.patch(link, { data: { action: 'cancel' } })).ok()).toBe(true)
    expect(await (await student.get(link)).json()).toMatchObject({id, cancelled:true})
    expect((await student.post('/api/account/logout')).status()).toBe(204)
    expect((await student.get(link)).status()).toBe(401)
  } finally {
    await admin.dispose()
    await student.dispose()
  }
})
