import { api } from './api'
import { t } from './i18n'

export interface BillConnection {
  id: string
  name: string
  base_url: string
  timezone: string
  enabled: boolean
}
export interface BillAccount {
  id: string
  account: string
  alias: string
  supplier_account_id: string
  archived: boolean
  linked: boolean
}
export interface BillRun {
  run_id: string
  state: string
  connection_id: string
  from: string
  to: string
  timezone: string
  total_items: number
  completed: number
  account_count: number
  created_at: string
  counts: Record<string, number>
  http_requests: number
  http_retries: number
}
export interface BillSelection {
  connection_id: string
  account_ids: string[]
  from: string
  to: string
  include_archived: boolean
}
export const billPost = async <T = any>(path: string, body: unknown, key?: string) =>
  (
    await api<T>('/platform-usage' + path, {
      method: 'POST',
      headers: key ? { 'Idempotency-Key': key } : {},
      body: JSON.stringify(body),
    })
  ).data
export const billGet = async <T = any>(path: string) => (await api<T>('/platform-usage' + path)).data

export { formatBillCount, formatBillMoney, businessDay, shiftBillDay } from './bills-format'
const billStateKeys = [
  'queued',
  'running',
  'succeeded',
  'partial',
  'failed',
  'interrupted',
  'updated',
  'unchanged',
  'no_data',
  'superseded',
  'verified',
  'legacy_unverified',
  'stale',
  'timezone_changed',
] as const

export function billStateLabel(state: string): string {
  const key = `bills.states.${state}`
  const localized = t(key)
  return localized !== key ? localized : state
}

/** @deprecated use billStateLabel */
export const billStateLabels: Record<string, string> = new Proxy({} as Record<string, string>, {
  get(_target, prop: string) {
    if (typeof prop === 'string' && billStateKeys.includes(prop as (typeof billStateKeys)[number])) {
      return billStateLabel(prop)
    }
    return undefined
  },
})
export function billTone(state: string): 'success' | 'warning' | 'danger' | 'info' {
  return ['verified', 'succeeded', 'updated', 'unchanged'].includes(state)
    ? 'success'
    : ['failed', 'interrupted'].includes(state)
      ? 'danger'
      : ['partial', 'no_data', 'stale', 'legacy_unverified', 'timezone_changed'].includes(state)
        ? 'warning'
        : 'info'
}
