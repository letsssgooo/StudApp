import { ApiError } from '../account'

export interface Ref {
  id: number
  name: string
}

export interface Teacher extends Ref {
  email: string
  firstName: string
  lastName: string
  middleName: string
}

export const lessonTypes = {
  lecture: 'Лекция', seminar: 'Семинар', practice: 'Практическое занятие',
  laboratory: 'Лабораторная работа', consultation: 'Консультация', credit: 'Зачет', exam: 'Экзамен',
} as const

export interface LessonInfo {
  type: keyof typeof lessonTypes | 'unspecified'
  format: 'offline' | 'online' | 'unspecified'
  topic: string
  room: string
  address: string
  meetingUrl: string
  description: string
}

export interface Slot {
  number: number
  startsAt: string
  endsAt: string
}

export interface Lesson extends LessonInfo {
  id: number
  discipline: Ref
  teacher: Teacher
  groups: Ref[]
  startsAt: string
  endsAt: string
  cancelled: boolean
  seriesId?: number
  pairNumber: number | null
  movedFrom?: string
  movedUntil?: string
}

export interface LessonDetail extends Lesson {
  materials: Material[]
  assignments: Assignment[]
}

export interface Material {
  id: number
  title: string
  url: string
  description: string
}

export interface Assignment {
  id: number
  title: string
  description: string
  url: string
  dueAt?: string
}

export interface ResourceInput {
  title: string
  description: string
  url: string
  dueAt?: string
}

export interface Week {
  weekStart: string
  timeZone: string
  lessons: Lesson[]
  slots: Slot[]
}

export interface Interval {
  startsAt: string
  endsAt: string
}

interface NewLesson extends Interval, LessonInfo {
  disciplineId: number
  teacherId: number
  groupIds: number[]
  repeatWeekly?: boolean
}

type Change = { action: 'cancel' } | ({ action: 'move' } & Interval) | { action: 'edit'; info: LessonInfo; scope?: 'occurrence' | 'series' }

async function request<T>(path: string, query: URLSearchParams, signal: AbortSignal, method = 'GET', data?: object): Promise<T> {
  const response = await fetch('/api/schedule' + path + '?' + query, {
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

async function remove(path: string, query: URLSearchParams, signal: AbortSignal): Promise<void> {
  const response = await fetch('/api/schedule' + path + '?' + query, {
    method: 'DELETE', signal, credentials: 'same-origin', cache: 'no-store',
  })
  if (!response.ok) throw new ApiError(response.status)
}

export function scheduleApi(institutionId: number) {
  const query = () => new URLSearchParams({ institutionId: String(institutionId) })
  return {
    week: (date: string | null, signal: AbortSignal) => {
      const params = query()
      if (date) params.set('week', date)
      return request<Week>('/lessons', params, signal)
    },
    detail: (id: string, signal: AbortSignal) => request<LessonDetail>('/lessons/' + id, query(), signal),
    create: (data: NewLesson, signal: AbortSignal) => request<Lesson>('/lessons', query(), signal, 'POST', data),
    change: (id: number, data: Change, signal: AbortSignal) => request<Lesson>('/lessons/' + id, query(), signal, 'PATCH', data),
    saveMaterial: (lessonId: number, id: number | null, data: ResourceInput, signal: AbortSignal) =>
      request<Material>('/lessons/' + lessonId + '/materials' + (id === null ? '' : '/' + id), query(), signal, id === null ? 'POST' : 'PUT', data),
    deleteMaterial: (lessonId: number, id: number, signal: AbortSignal) => remove('/lessons/' + lessonId + '/materials/' + id, query(), signal),
    saveAssignment: (lessonId: number, id: number | null, data: ResourceInput, signal: AbortSignal) =>
      request<Assignment>('/lessons/' + lessonId + '/assignments' + (id === null ? '' : '/' + id), query(), signal, id === null ? 'POST' : 'PUT', data),
    deleteAssignment: (lessonId: number, id: number, signal: AbortSignal) => remove('/lessons/' + lessonId + '/assignments/' + id, query(), signal),
    saveSlots: (slots: Slot[], signal: AbortSignal) => request<{ slots: Slot[] }>('/slots', query(), signal, 'PUT', { slots }),
  }
}

export function lessonType(lesson: LessonInfo) {
  return lesson.type && lesson.type !== 'unspecified' ? lessonTypes[lesson.type] : 'Занятие'
}
