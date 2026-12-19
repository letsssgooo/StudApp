import { validWeek } from './dates'

export function schedulePath(week: string | null, lessonId?: string | number, groupId: number | null = null, teacher = false) {
  const path = lessonId === undefined ? '/schedule' : '/schedule/lessons/' + lessonId + (teacher ? '/teacher' : '')
  const query = new URLSearchParams()
  if (week) query.set('week', week)
  if (groupId !== null) query.set('group', String(groupId))
  const search = query.toString()
  return search ? path + '?' + search : path
}

export function readScheduleRoute() {
  const match = /^\/schedule\/lessons\/([1-9][0-9]*)(\/teacher)?$/.exec(location.pathname)
  const query = new URLSearchParams(location.search)
  const group = query.get('group') ?? ''
  const groupId = Number(group)
  return {
    active: location.pathname === '/schedule' || match !== null,
    lessonId: match?.[1] ?? null,
    teacher: Boolean(match?.[2]),
    week: validWeek(query.get('week')),
    groupId: /^[1-9][0-9]*$/.test(group) && Number.isSafeInteger(groupId) ? groupId : null,
  }
}
