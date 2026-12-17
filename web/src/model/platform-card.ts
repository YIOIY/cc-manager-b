// Display helpers for the platform account card and its usage block. Pure
// functions so the thresholds and formats are testable without a component.

import { getLocale, t } from '../i18n'

export type UsageTone = 'ok' | 'warn' | 'danger' | 'none'

export const USAGE_WARN_PERCENT = 80
export const USAGE_DANGER_PERCENT = 95
export const USAGE_STALE_MS = 30 * 60 * 1000

export function usageTone(percent: number | null | undefined): UsageTone {
  if (percent === null || percent === undefined || Number.isNaN(Number(percent))) return 'none'
  const value = Number(percent)
  if (value >= USAGE_DANGER_PERCENT) return 'danger'
  if (value >= USAGE_WARN_PERCENT) return 'warn'
  return 'ok'
}

const pad = (n: number) => String(n).padStart(2, '0')

/** Renders an RFC3339 instant as YYYY-MM-DD HH:mm:ss in the given zone (default: the browser's). */
export function formatResetAt(iso: string | null | undefined, timeZone?: string): string {
  if (!iso) return '—'
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return '—'
  if (!timeZone) {
    return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`
  }
  const parts = new Intl.DateTimeFormat('en-GB', {
    timeZone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false,
  }).formatToParts(date)
  const get = (type: string) => parts.find((p) => p.type === type)?.value ?? '00'
  const hour = get('hour') === '24' ? '00' : get('hour')
  return `${get('year')}-${get('month')}-${get('day')} ${hour}:${get('minute')}:${get('second')}`
}

export function usageStale(observedAt: string | null | undefined, now: Date = new Date()): boolean {
  if (!observedAt) return true
  const observed = new Date(observedAt).getTime()
  if (Number.isNaN(observed)) return true
  return now.getTime() - observed > USAGE_STALE_MS
}

const regionDisplayNames = new Map<string, Intl.DisplayNames | null>()

function regionNameFromIntl(code: string): string {
  const locale = getLocale()
  let dn = regionDisplayNames.get(locale)
  if (dn === undefined) {
    try {
      dn =
        typeof Intl !== 'undefined' && 'DisplayNames' in Intl
          ? new Intl.DisplayNames([locale], { type: 'region' })
          : null
    } catch {
      dn = null
    }
    regionDisplayNames.set(locale, dn)
  }
  try {
    return dn?.of(code) || code
  } catch {
    return code
  }
}

export function locationLabel(code: string | null | undefined): string {
  if (!code) return '—'
  const key = `model.platformCard.locations.${code}`
  const localized = t(key)
  if (localized !== key) return localized
  return regionNameFromIntl(code)
}

const paymentKeys: Record<string, string> = {
  google_pay: 'GooglePay',
  apple_pay: 'ApplePay',
  paypal: 'PayPal',
  credit_card: 'model.platformCard.payments.credit_card',
  alipay: 'model.platformCard.payments.alipay',
  wechat_pay: 'model.platformCard.payments.wechat_pay',
}

export function paymentLabel(value: string | null | undefined): string {
  if (!value) return '—'
  const key = paymentKeys[value]
  if (!key) return value
  return key.includes('.') ? t(key) : key
}

/** Upstream: 速刷/慢蒸. Stored locally as 速刷coding/coding. */
const tagCanonical: Record<string, string> = {
  速刷: '速刷coding',
  慢蒸: 'coding',
  速刷coding: '速刷coding',
  coding: 'coding',
}

const tagLabelKeys: Record<string, string> = {
  速刷coding: 'model.platformCard.tags.fast',
  coding: 'model.platformCard.tags.slow',
}

export function normalizeAccountTag(tag: string): string {
  return tagCanonical[tag] ?? tag
}

export function formatTags(tags: string[] | null | undefined): string {
  if (!tags?.length) return ''
  const sep = getLocale() === 'zh-CN' ? '、' : ', '
  return [...new Set(tags.map(normalizeAccountTag).filter(Boolean))]
    .map((tag) => {
      const key = tagLabelKeys[tag]
      return key ? t(key) : tag
    })
    .join(sep)
}

export function formatTokens(n: number | null | undefined): string {
  if (n === null || n === undefined || Number.isNaN(Number(n))) return '—'
  return Number(n).toLocaleString('en-US')
}

export function formatPercent(value: number | null | undefined): string {
  if (value === null || value === undefined || Number.isNaN(Number(value))) return '—'
  return `${Number(value).toFixed(2)}%`
}

/** Shorten platform aliases like `claude-益充汇-20261113006` to `claude-20261113006`. */
export function shortPlatformAlias(alias: string | null | undefined): string {
  const value = (alias || '').trim()
  if (!value) return ''
  const parts = value.split('-').filter(Boolean)
  if (parts.length < 3) return value
  return `${parts[0]}-${parts[parts.length - 1]}`
}
