import { ApiError } from '../account'

export interface Ref {
  id: number
  name: string
}

export interface Lesson {
  id: number
  discipline: Ref
  teacher: Ref
  groups: Ref[]
  startsAt: string
  endsAt: string
  cancelled: boolean
}

export interface LessonDetail extends Lesson {
  materials: Ref[]
  assignments: Ref[]
}

export interface Week {
  weekStart: string
  timeZone: string
  lessons: Lesson[]
}

export interface Interval {
  startsAt: string
  endsAt: string
}

interface NewLesson extends Interval {
  disciplineId: number
  teacherId: number
  groupIds: number[]
}

type Change = { action: 'cancel' } | ({ action: 'move' } & Interval)

async function request<T>(path: string, query: URLSearchParams, signal: AbortSignal, method = 'GET', data?: object): Promise<T> {
  const response = await fetch('/api/schedule/lessons' + path + '?' + query, {
    method,
    signal,
    credentials: 'same-origin',
    cache: 'no-store',
    headers: data ? { 'Content-Type': 'application/json' } : undefined,
    body: data ? JSON.stringify(data) : undefined,
  })
  if (!response.ok) throw new ApiError(response.status)
  return response.json()
}

export function scheduleApi(institutionId: number) {
  const query = () => new URLSearchParams({ institutionId: String(institutionId) })
  return {
    week: (date: string | null, signal: AbortSignal) => {
      const params = query()
      if (date) params.set('week', date)
      return request<Week>('', params, signal)
    },
    detail: (id: string, signal: AbortSignal) => request<LessonDetail>('/' + id, query(), signal),
    create: (data: NewLesson, signal: AbortSignal) => request<Lesson>('', query(), signal, 'POST', data),
    change: (id: number, data: Change, signal: AbortSignal) => request<Lesson>('/' + id, query(), signal, 'PATCH', data),
  }
}
