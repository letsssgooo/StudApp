const dayLabel = new Intl.DateTimeFormat('ru-RU', {
  weekday: 'long', day: 'numeric', month: 'long', timeZone: 'UTC',
})
const shortDate = new Intl.DateTimeFormat('ru-RU', {
  day: 'numeric', month: 'long', timeZone: 'UTC',
})

function dateAtUTC(date: string) {
  return new Date(date + 'T00:00:00Z')
}

export function addDays(date: string, days: number) {
  const result = dateAtUTC(date)
  result.setUTCDate(result.getUTCDate() + days)
  return result.toISOString().slice(0, 10)
}

export function weekOf(date: string) {
  return addDays(date, -((dateAtUTC(date).getUTCDay() + 6) % 7))
}

export function validWeek(date: string | null) {
  if (!date || !/^\d{4}-\d{2}-\d{2}$/.test(date)) return null
  const parsed = dateAtUTC(date)
  return Number.isNaN(parsed.getTime()) || parsed.getUTCFullYear() < 1 || weekOf(date) !== date ? null : date
}

export function formatDay(date: string) {
  const label = dayLabel.format(dateAtUTC(date))
  return label[0].toUpperCase() + label.slice(1)
}

export function formatWeek(week: string) {
  const first = dateAtUTC(week)
  const last = dateAtUTC(addDays(week, 6))
  const start = first.getUTCMonth() === last.getUTCMonth() ? first.getUTCDate() : shortDate.format(first)
  const range = start + '–' + shortDate.format(last)
  return first.getUTCFullYear() === last.getUTCFullYear()
    ? range + ' ' + last.getUTCFullYear()
    : shortDate.format(first) + ' ' + first.getUTCFullYear() + ' – ' + shortDate.format(last) + ' ' + last.getUTCFullYear()
}

export function localDateTime(instant: string | number, timeZone: string) {
  const parts = new Intl.DateTimeFormat('en-GB', {
    timeZone, year: 'numeric', month: '2-digit', day: '2-digit',
    hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  }).formatToParts(new Date(instant))
  const values = Object.fromEntries(parts.map(part => [part.type, part.value]))
  return values.year.padStart(4, '0') + '-' + values.month + '-' + values.day + 'T' + values.hour + ':' + values.minute
}

export function formatInterval(startsAt: string, endsAt: string, timeZone: string) {
  const start = localDateTime(startsAt, timeZone)
  const end = localDateTime(endsAt, timeZone)
  const lastDay = end.slice(0, 10)
  const endLabel = start.slice(0, 10) === lastDay ? end.slice(11) : shortDate.format(dateAtUTC(lastDay)) + ', ' + end.slice(11)
  return start.slice(11) + '–' + endLabel
}

export function instantFromLocal(value: string, timeZone: string) {
  if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(value)) return null
  const reference = Date.parse(value + 'Z')
  if (!Number.isFinite(reference)) return null

  // Проверяем смещения по обе стороны от даты, чтобы выявить пропуск или повтор времени.
  const day = 24 * 60 * 60 * 1000
  const offsets = new Set([-day, 0, day].map(diff => {
    const sample = reference + diff
    return Date.parse(localDateTime(sample, timeZone) + 'Z') - sample
  }))
  const matches = [...offsets].map(offset => reference - offset).filter(time => localDateTime(time, timeZone) === value)
  return matches.length === 1 ? new Date(matches[0]).toISOString() : null
}
