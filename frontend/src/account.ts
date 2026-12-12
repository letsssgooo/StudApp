export interface Institution {
  id: number
  name: string
}

export interface Session {
  user: { id: number; email: string }
  institutions: Institution[]
  currentInstitution: Institution | null
  roles: string[]
}

export class ApiError extends Error {
  constructor(readonly status: number, readonly detail?: string) {
    super('HTTP ' + status)
  }
}

async function request(path: string, method: string, data?: object) {
  const response = await fetch('/api/account/' + path, {
    method,
    credentials: 'same-origin',
    cache: 'no-store',
    headers: data ? { 'Content-Type': 'application/json' } : undefined,
    body: data ? JSON.stringify(data) : undefined,
  })
  if (!response.ok) {
    const body = await response.json().catch(() => null)
    throw new ApiError(response.status, typeof body?.error === 'string' ? body.error : undefined)
  }
  return response
}

export async function readSession(): Promise<Session> {
  return (await request('session', 'GET')).json()
}

export async function login(email: string, password: string) {
  await request('login', 'POST', { email, password })
}

export async function register(email: string, password: string) {
  await request('register', 'POST', { email, password })
}

export async function chooseInstitution(institutionId: number): Promise<Session> {
  return (await request('session/institution', 'PUT', { institutionId })).json()
}

export async function logout() {
  await request('logout', 'POST')
}
