import { describe, expect, it } from 'vitest'
import { addDays, formatInterval, instantFromLocal, localDateTime, validWeek, weekOf } from './dates'

describe('Календарные даты расписания', () => {
  it('считает недели по локальной дате и переходит через границу года', () => {
    const localDate = localDateTime('2026-12-13T23:30:00Z', 'Europe/Moscow').slice(0, 10)
    expect(weekOf(localDate)).toBe('2026-12-14')
    expect(addDays('2026-12-28', 7)).toBe('2027-01-04')
    expect(validWeek('2026-02-30')).toBeNull()
    expect(validWeek('2026-12-08')).toBeNull()
    expect(validWeek('2026-12-07')).toBe('2026-12-07')
  })

  it('сохраняет время в часовом поясе заведения', () => {
    expect(instantFromLocal('2026-12-11T10:00', 'Europe/Moscow')).toBe('2026-12-11T07:00:00.000Z')
    expect(formatInterval('2026-12-11T07:00:00Z', '2026-12-11T08:30:00Z', 'Europe/Moscow')).toBe('10:00–11:30')
  })

  it('отклоняет пропущенное и неоднозначное время при переводе часов', () => {
    expect(instantFromLocal('2026-03-08T02:30', 'America/New_York')).toBeNull()
    expect(instantFromLocal('2026-11-01T01:30', 'America/New_York')).toBeNull()
    expect(instantFromLocal('2026-11-01T02:30', 'America/New_York')).toBe('2026-11-01T07:30:00.000Z')
  })
})
