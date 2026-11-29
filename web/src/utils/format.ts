import { planAliases } from '../list-model.ts'
import { getLocale, t } from '../i18n'

export const hasValue = (value: unknown): boolean => value !== '' && value !== null && value !== undefined

function intlLocale(): string {
  return getLocale()
}

/** Local date-time, 24h clock; falls back to the raw value when unparsable. */
export function formatDateTime(value: unknown, timeZone?: string): string {
  if (!hasValue(value)) return t('format.missing')
  const date = new Date(String(value))
  if (Number.isNaN(date.getTime())) return String(value)
  return date.toLocaleString(intlLocale(), { hour12: false, ...(timeZone ? { timeZone } : {}) })
}

/** Integer counters, BigInt-safe so supplier totals beyond 2^53 stay exact. */
export function formatCount(value: unknown, missing?: string): string {
  const fallback = missing ?? t('format.missing')
  if (!hasValue(value)) return fallback
  try {
    return BigInt(String(value)).toLocaleString(intlLocale())
  } catch {
    const n = Number(value)
    return Number.isFinite(n) ? n.toLocaleString(intlLocale()) : fallback
  }
}

/** Fen (1/100 CNY) to a currency string with two decimals, exact for large values. */
export function formatMoneyFen(value: unknown, missing?: string): string {
  const fallback = missing ?? t('format.missing')
  if (!hasValue(value)) return fallback
  try {
    const amount = BigInt(String(value))
    const n = amount < 0n ? -amount : amount
    const sign = amount < 0n ? '-' : ''
    const body = (n / 100n).toLocaleString(intlLocale()) + '.' + String(n % 100n).padStart(2, '0')
    // Product amounts are CNY fen regardless of UI language.
    return sign + '¥' + body
  } catch {
    return fallback
  }
}

export function formatPercent(value: unknown, missing?: string): string {
  const fallback = missing ?? t('format.missing')
  if (!hasValue(value)) return fallback
  const n = Number(value)
  return Number.isFinite(n) ? n.toFixed(2) + '%' : fallback
}

export function planLabel(value: unknown): string {
  const alias = planAliases.find((p) => p.value === value)
  return alias ? t(alias.label) : String(value ?? '')
}

export function compareLocale(a: string, b: string): number {
  return a.localeCompare(b, intlLocale())
}
