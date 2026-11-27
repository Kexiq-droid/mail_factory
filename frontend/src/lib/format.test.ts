import { describe, expect, it } from 'vitest'
import { formatDate, initials, pct, relativeTime, safeCSVLike } from '@/lib/format'
import { cn } from '@/lib/cn'

describe('format helpers', () => {
  it('formats percentages and missing values', () => {
    expect(pct(12.345)).toBe('12,3%')
    expect(pct(null)).toBe('—')
  })

  it('builds initials from names', () => {
    expect(initials('Иван Петров')).toBe('ИП')
    expect(initials('', 'client@example.ru')).toBe('CL')
  })

  it('formats dates consistently for valid input', () => {
    expect(formatDate('')).toBe('—')
    expect(formatDate('2026-11-27T12:00:00Z')).not.toBe('—')
  })

  it('handles relative timestamps without crashing', () => {
    expect(relativeTime('')).toBe('—')
    expect(relativeTime(new Date().toISOString())).toBeTruthy()
  })

  it('merges tailwind classes', () => {
    expect(cn('px-2', false && 'hidden', 'px-4')).toBe('px-4')
  })

  it('protects spreadsheet cells from formula injection', () => {
    expect(safeCSVLike('=1+1')).toBe("'=1+1")
    expect(safeCSVLike('Иван')).toBe('Иван')
  })
})
