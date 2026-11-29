// What the dashboard says about the platform metrics sync. Pure so it can be
// unit tested; the copy comes from the server (registry) with generated
// fallbacks for older servers or records.
import { t } from '../i18n'
import type { DashboardPlatform } from '../types/api'
import { localizedErrorMessage } from '../errors-i18n'

export interface SyncHealthView {
  tone: 'success' | 'danger' | 'info'
  label: string
  detail?: string
  hint?: string
}

const pad = (n: number) => String(n).padStart(2, '0')

export function describeSyncHealth(p: DashboardPlatform): SyncHealthView {
  const status = p.sync_status ?? (p.last_sync_state ? (p.last_sync_state === 'succeeded' ? 'ok' : 'failing') : 'never')
  if (status === 'never') return { tone: 'info', label: t('dashboard.health.never') }
  if (status === 'ok') return { tone: 'success', label: t('dashboard.health.ok') }
  const message =
    p.error_message ||
    (p.error_code ? localizedErrorMessage(p.error_code) : undefined) ||
    t('dashboard.health.syncFailed')
  const parts = [message]
  if (p.consecutive_failures) parts.push(t('dashboard.health.consecutiveFailures', { n: p.consecutive_failures }))
  if (p.next_attempt_at) {
    const next = new Date(p.next_attempt_at)
    if (!Number.isNaN(next.getTime()))
      parts.push(t('dashboard.health.nextRetry', { time: `${pad(next.getHours())}:${pad(next.getMinutes())}` }))
  }
  const view: SyncHealthView = { tone: 'danger', label: t('dashboard.health.failing'), detail: parts.join(' · ') }
  if (p.error_hint) view.hint = p.error_hint
  return view
}

/**
 * The OpenAPI metrics sync: a platform that denies queries is a known,
 * supplier-side condition, not an alarm for the operator.
 */
export function describeMetricsHealth(p: DashboardPlatform): SyncHealthView {
  if (p.error_code === 'PLATFORM_QUERY_DENIED' && (p.sync_status ?? 'failing') === 'failing') {
    return {
      tone: 'info',
      label: t('dashboard.health.platformNotEnabled'),
      detail: t('dashboard.health.platformNotEnabledDetail'),
    }
  }
  return describeSyncHealth(p)
}
