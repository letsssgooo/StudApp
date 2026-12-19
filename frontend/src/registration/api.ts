import { ApiError, type Institution } from '../account'

export type PrimaryRole = 'student' | 'teacher' | 'admin'

export type ApplicationKind = 'join' | 'group_change' | 'institution_change'
export type ApplicationStatus = 'pending' | 'approved' | 'rejected' | 'withdrawn'
export interface Reviewer { id: number; name: string; email?: string }
export interface ApplicationInput {
  kind?: ApplicationKind
  sourceGroupId?: number
  version?: number
  institutionId: number
  role: PrimaryRole
  groupId?: number
  disciplineIds?: number[]
  position?: string
  comment?: string
}

export interface Application {
  id: number
  institution: Institution
  role: PrimaryRole
  group?: Institution
  disciplines: Institution[]
  position?: string
  status: ApplicationStatus
  kind: ApplicationKind
  createdAt: string
  updatedAt: string
  version: number
  applicant: { id: number; email: string; firstName: string; lastName: string; middleName?: string; nameVersion: number }
  sourceInstitution?: Institution
  sourceGroup?: Institution
  assignedReviewer?: Reviewer
  reviewedBy?: Reviewer
  reviewedAt?: string
  reviewComment?: string
  comment?: string
  groupRouted: boolean
}

export const primaryRoleNames: Record<PrimaryRole, string> = {
  student: 'Студент', teacher: 'Преподаватель', admin: 'Администратор',
}

async function request(path: string, method: 'GET' | 'POST' | 'PUT', data?: object, signal?: AbortSignal) {
  const response = await fetch('/api/administration/' + path, {
    method, signal, credentials: 'same-origin', cache: 'no-store',
    headers: data ? { 'Content-Type': 'application/json' } : undefined,
    body: data ? JSON.stringify(data) : undefined,
  })
  if (!response.ok) {
    const body = await response.json().catch(() => null)
    throw new ApiError(response.status, typeof body?.error === 'string' ? body.error : undefined)
  }
  return response
}

export async function readCatalog(path: string, query: string, signal: AbortSignal): Promise<Institution[]> {
  return (await request('catalog/' + path + '?' + new URLSearchParams({ q: query }), 'GET', undefined, signal)).json()
}

export async function readApplications(signal?: AbortSignal): Promise<Application[]> {
  return (await request('applications', 'GET', undefined, signal)).json()
}

export async function submitApplication(input: ApplicationInput) {
  await request('applications', 'POST', input)
}

export const statusNames: Record<ApplicationStatus, string> = {
  pending: 'На рассмотрении', approved: 'Одобрена', rejected: 'Отклонена', withdrawn: 'Отозвана',
}
export const kindNames: Record<ApplicationKind, string> = {
  join: 'Вступление в заведение', group_change: 'Изменение группы', institution_change: 'Смена учебного заведения',
}
export async function updateApplication(id: number, input: ApplicationInput) {
  await request('applications/' + id, 'PUT', input)
}
export async function withdrawApplication(id: number, version: number) {
  await request('applications/' + id + '/withdraw', 'POST', { version })
}
