const numberFormat = new Intl.NumberFormat('ru-RU')
const compactFormat = new Intl.NumberFormat('ru-RU', { notation: 'compact', maximumFractionDigits: 1 })

export function num(value: number | null | undefined): string {
  if (value === null || value === undefined || Number.isNaN(value)) return '—'
  return numberFormat.format(value)
}

export function compact(value: number | null | undefined): string {
  if (value === null || value === undefined || Number.isNaN(value)) return '—'
  if (Math.abs(value) < 10000) return numberFormat.format(value)
  return compactFormat.format(value)
}

export function pct(value: number | null | undefined, digits = 1): string {
  if (value === null || value === undefined || Number.isNaN(value)) return '—'
  return `${value.toFixed(digits).replace('.', ',')}%`
}

export function money(value: number | null | undefined): string {
  if (value === null || value === undefined) return '—'
  return new Intl.NumberFormat('ru-RU', { style: 'currency', currency: 'USD', maximumFractionDigits: 4 }).format(value)
}

export function parseDate(value: string | null | undefined): Date | null {
  if (!value) return null
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? null : date
}

export function formatDateTime(value: string | null | undefined, timeZone?: string): string {
  const date = parseDate(value)
  if (!date) return '—'
  try {
    return new Intl.DateTimeFormat('ru-RU', {
      day: '2-digit',
      month: 'short',
      year: date.getFullYear() === new Date().getFullYear() ? undefined : 'numeric',
      hour: '2-digit',
      minute: '2-digit',
      timeZone,
    }).format(date)
  } catch {
    return date.toLocaleString('ru-RU')
  }
}

export function formatDate(value: string | null | undefined, timeZone?: string): string {
  const date = parseDate(value)
  if (!date) return '—'
  try {
    return new Intl.DateTimeFormat('ru-RU', {
      day: '2-digit',
      month: 'short',
      year: 'numeric',
      timeZone,
    }).format(date)
  } catch {
    return date.toLocaleDateString('ru-RU')
  }
}

export function formatTime(value: string | null | undefined, timeZone?: string): string {
  const date = parseDate(value)
  if (!date) return '—'
  try {
    return new Intl.DateTimeFormat('ru-RU', { hour: '2-digit', minute: '2-digit', timeZone }).format(date)
  } catch {
    return date.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' })
  }
}

export function relativeTime(value: string | null | undefined): string {
  const date = parseDate(value)
  if (!date) return '—'
  const delta = date.getTime() - Date.now()
  const abs = Math.abs(delta)
  const formatter = new Intl.RelativeTimeFormat('ru-RU', { numeric: 'auto' })
  const units: [Intl.RelativeTimeFormatUnit, number][] = [
    ['year', 365 * 24 * 3600_000],
    ['month', 30 * 24 * 3600_000],
    ['day', 24 * 3600_000],
    ['hour', 3600_000],
    ['minute', 60_000],
  ]
  for (const [unit, ms] of units) {
    if (abs >= ms) return formatter.format(Math.round(delta / ms), unit)
  }
  return 'только что'
}

export function initials(name: string | null | undefined, email?: string): string {
  const source = (name || email || '?').trim()
  const parts = source.split(/\s+/).filter(Boolean)
  if (parts.length >= 2) return `${parts[0]![0] ?? ''}${parts[1]![0] ?? ''}`.toUpperCase()
  return source.slice(0, 2).toUpperCase()
}

export function firstName(fullName: string | null | undefined, fallback = 'коллега'): string {
  const parts = (fullName ?? '').trim().split(/\s+/).filter(Boolean)
  return parts[0] || fallback
}

export function humanSize(bytes: number | null | undefined): string {
  if (!bytes) return '—'
  const units = ['Б', 'КБ', 'МБ', 'ГБ']
  let value = bytes
  let index = 0
  while (value >= 1024 && index < units.length - 1) {
    value /= 1024
    index++
  }
  return `${value.toFixed(value < 10 && index > 0 ? 1 : 0)} ${units[index]}`
}

export const permissionLabels: Record<string, string> = {
  granted: 'Разрешение есть',
  unknown: 'Не подтверждено',
  withdrawn: 'Отозвано',
  expired: 'Истекло',
}

export const statusTone: Record<string, string> = {
  positive: 'text-success bg-success/10 border-success/20',
  negative: 'text-danger bg-danger/10 border-danger/20',
  progress: 'text-info bg-info/10 border-info/20',
  neutral: 'text-muted bg-faint/10 border-line',
}

export const categoryLabels: Record<string, string> = {
  interested: 'Заинтересован',
  question: 'Вопрос',
  request_for_proposal: 'Запрос КП',
  need_more_information: 'Нужна информация',
  meeting_request: 'Встреча',
  not_interested: 'Не интересно',
  unsubscribe: 'Отписка',
  automatic_reply: 'Автоответ',
  out_of_office: 'Не в офисе',
  bounce: 'Возврат',
  complaint: 'Жалоба',
  unknown: 'Не классифицировано',
}

export function slugify(value: string): string {
  return value
    .toLowerCase()
    .replace(/[^a-z0-9\u0400-\u04FF]+/g, '-')
    .replace(/^-|-$/g, '')
}

export function safeCSVLike(value: string): string {
  if (!value) return value
  return /^[=+\-@\t\r]/.test(value) ? `'${value}` : value
}
