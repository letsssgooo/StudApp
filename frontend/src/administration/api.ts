import type { Application, Reviewer } from '../registration/api'
import { ApiError } from '../account'

export interface Entry { id: number; name: string }
export interface MemberSummary { id: number; email: string; name?: string }
export type MemberSearchScope = "members" | "invite" | "teachers"
export interface Member extends MemberSummary { roles: Role[] }
export interface MemberPage { items: MemberSummary[]; nextAfter?: string }
export interface Role {
  name: 'student' | 'teacher' | 'assistant' | 'admin'
  groupId?: number
  disciplineId?: number
}
export const roleNames = { student: 'Студент', teacher: 'Преподаватель', assistant: 'Ассистент', admin: 'Администратор' }

export function adminApi(id: number, signal: AbortSignal) {
  async function request(path: string, method = 'GET', data?: object): Promise<Response> {
    const response = await fetch('/api/administration/institutions/' + id + path, {
      method, signal, cache: 'no-store', credentials: 'same-origin',
      headers: data ? { 'Content-Type': 'application/json' } : undefined,
      body: data ? JSON.stringify(data) : undefined,
    })
    if (!response.ok) {
      const body = await response.json().catch(() => null)
      throw new ApiError(response.status, typeof body?.error === 'string' ? body.error : undefined)
    }
    return response
  }
  async function json<T>(path: string, method = 'GET', data?: object): Promise<T> {
    return (await request(path, method, data)).json()
  }
  return {
    reviewerCandidates: (q: string) => json<Reviewer[]>("/application-reviewers?" + new URLSearchParams({q})),
    applications: (filters: URLSearchParams) => json<{items: Application[]; pendingCount: number; nextAfter?: number}>('/applications?' + filters),
    application: (applicationId: number) => json<Application>('/applications/' + applicationId),
    decide: (a: Application, status: 'approved' | 'rejected', comment: string) => request('/applications/' + a.id + '/decision', 'POST', {status, comment, version: a.version, nameVersion: a.applicant.nameVersion}),
    applicationReviewers: (applicationId: number, q: string) => json<Reviewer[]>('/applications/' + applicationId + '/reviewers?' + new URLSearchParams({q})),
    assign: (a: Application, reviewerId: number | null) => request('/applications/' + a.id + '/reviewer', 'PUT', {reviewerId, version: a.version}),
    groupReviewers: (groupId: number, q: string) => json<{selected: Reviewer[]; items: Reviewer[]}>('/groups/' + groupId + '/application-reviewers?' + new URLSearchParams({q})),
    setGroupReviewers: (groupId: number, userIds: number[]) => request('/groups/' + groupId + '/application-reviewers', 'PUT', {userIds}),
    groups: () => json<Entry[]>('/groups'),
    create: (name: string) => json<Entry>('/groups', 'POST', { name }),
    disciplines: () => json<Entry[]>('/disciplines'),
    assistants: (disciplineId: number) => json<MemberSummary[]>('/disciplines/' + disciplineId + '/assistants'),
    roster: (group: number) => json<Member[]>('/groups/' + group + '/members'),
    members: (after: string | null) => json<MemberPage>(after === null ? '/members' : '/members?' + new URLSearchParams({ after })),
    add: (email: string, group?: number) => json<Member>(group ? '/groups/' + group + '/members' : '/members', 'POST', { email }),
    searchMembers: (q: string, scope: MemberSearchScope, disciplineId?: number) => {
      const params = new URLSearchParams({ q, scope })
      if (disciplineId) params.set('disciplineId', String(disciplineId))
      return json<MemberSummary[]>('/members/search?' + params)
    },
    lookup: (email: string) => json<Member>('/members/lookup', 'POST', { email }),
    remove: (user: number, group?: number) => request((group ? '/groups/' + group : '') + '/members/' + user, 'DELETE'),
    roles: (user: number) => json<Role[]>('/members/' + user + '/roles'),
    grant: (user: number, role: Role) => request('/members/' + user + '/roles', 'PUT', role),
    revoke: (user: number, role: Role) => {
      const query = new URLSearchParams({ name: role.name })
      if (role.groupId) query.set('groupId', String(role.groupId))
      if (role.disciplineId) query.set('disciplineId', String(role.disciplineId))
      return request('/members/' + user + '/roles?' + query, 'DELETE')
    },
  }
}

export function memberName(member: MemberSummary) {
  return member.name ? [member.name, member.email].filter(Boolean).join(' · ') : member.email || 'Участник №' + member.id
}

export function scopeName(role: Role, groups: Entry[], disciplines: Entry[], institution: string) {
  if (role.groupId) return groups.find(g => g.id === role.groupId)?.name ?? 'Группа №' + role.groupId
  if (role.disciplineId) return disciplines.find(d => d.id === role.disciplineId)?.name ?? 'Дисциплина №' + role.disciplineId
  return institution
}
