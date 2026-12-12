import { ApiError } from '../account'

export interface Entry { id: number; name: string }
export interface MemberSummary { id: number; email: string }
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
    if (!response.ok) throw new ApiError(response.status)
    return response
  }
  async function json<T>(path: string, method = 'GET', data?: object): Promise<T> {
    return (await request(path, method, data)).json()
  }
  return {
    groups: () => json<Entry[]>('/groups'),
    create: (name: string) => json<Entry>('/groups', 'POST', { name }),
    disciplines: () => json<Entry[]>('/disciplines'),
    roster: (group: number) => json<Member[]>('/groups/' + group + '/members'),
    members: (after: string | null) => json<MemberPage>(after === null ? '/members' : '/members?' + new URLSearchParams({ after })),
    add: (email: string, group?: number) => json<Member>(group ? '/groups/' + group + '/members' : '/members', 'POST', { email }),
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
  return member.email || 'Участник №' + member.id
}

export function scopeName(role: Role, groups: Entry[], disciplines: Entry[], institution: string) {
  if (role.groupId) return groups.find(g => g.id === role.groupId)?.name ?? 'Группа №' + role.groupId
  if (role.disciplineId) return disciplines.find(d => d.id === role.disciplineId)?.name ?? 'Дисциплина №' + role.disciplineId
  return institution
}
