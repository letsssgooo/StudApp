import { validWeek } from './dates'

export function schedulePath(week: string | null, lessonId?: string | number) {
  const path = lessonId === undefined ? '/schedule' : '/schedule/lessons/' + lessonId
  return week ? path + '?' + new URLSearchParams({ week }) : path
}

export function readScheduleRoute() {
  const match = /^\/schedule\/lessons\/([1-9][0-9]*)$/.exec(location.pathname)
  return {
    active: location.pathname === '/schedule' || match !== null,
    lessonId: match?.[1] ?? null,
    week: validWeek(new URLSearchParams(location.search).get('week')),
  }
}
