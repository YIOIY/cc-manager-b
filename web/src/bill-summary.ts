import { t } from './i18n'

export interface SummaryRange {
  start_ds: string
  end_ds: string
}
export interface SummaryAccount {
  id: string
  account: string
  alias: string
  supplier_account_id: string
  linked: boolean
  archived: boolean
}
export interface SummaryRow {
  account_id: string
  account: string
  alias: string
  supplier_account_id: string
  state: 'returned' | 'no_data' | 'invalid'
  error_code?: string
  request_count: string | null
  prompt_tokens: string | null
  completion_tokens: string | null
  cache_read_input_tokens: string | null
  cache_write_input_tokens: string | null
  cost_usd: string | null
  cost_usd_cents: string | null
}
export interface SummaryResult {
  connection_id: string
  timezone: string
  requested_range: SummaryRange
  range: SummaryRange
  range_adjusted: boolean
  queried_at: string
  account_count: number
  returned_count: number
  no_data_count: number
  invalid_count: number
  complete: boolean
  items: SummaryRow[]
  totals: Omit<SummaryRow, 'account_id' | 'account' | 'alias' | 'supplier_account_id' | 'state' | 'error_code'> & {
    is_partial: boolean
  }
}

export function eligibleBillAccount(account: SummaryAccount): boolean {
  return (
    account.linked &&
    /^[1-9]\d*$/.test(account.supplier_account_id) &&
    Number.isSafeInteger(Number(account.supplier_account_id))
  )
}

export function summaryValidation(connectionId: string, ids: string[], dates: string[], today: string): string {
  if (!connectionId) return t('bills.validation.pickConnection')
  if (!ids.length) return t('bills.validation.pickAccounts')
  if (ids.length > 100) return t('bills.validation.maxAccounts')
  if (new Set(ids).size !== ids.length || ids.some((id) => !/^[1-9]\d*$/.test(id) || !Number.isSafeInteger(Number(id))))
    return t('bills.validation.invalidDeliveryIds')
  if (
    dates.length !== 2 ||
    dates.some(
      (d) =>
        !/^\d{4}-\d{2}-\d{2}$/.test(d) ||
        !Number.isFinite(Date.parse(d + 'T12:00:00Z')) ||
        new Date(d + 'T12:00:00Z').toISOString().slice(0, 10) !== d,
    )
  )
    return t('bills.validation.pickValidDates')
  if (dates[0]! > dates[1]!) return t('bills.validation.endBeforeStart')
  const earliest = new Date(today + 'T12:00:00Z')
  earliest.setUTCDate(earliest.getUTCDate() - 90)
  if (dates[0]! < earliest.toISOString().slice(0, 10)) return t('bills.validation.startTooEarly')
  return ''
}

export type SummaryStateKey = 'returned' | 'no_data' | 'invalid'

export function summaryStateMeta(state: SummaryStateKey) {
  return {
    label: t(`bills.states.${state}`),
    tone: (state === 'returned' ? 'success' : state === 'no_data' ? 'info' : 'warning') as
      'success' | 'info' | 'warning',
  }
}

/** @deprecated use summaryStateMeta */
export const summaryStates: Record<SummaryStateKey, { label: string; tone: 'success' | 'info' | 'warning' }> =
  new Proxy({} as Record<SummaryStateKey, { label: string; tone: 'success' | 'info' | 'warning' }>, {
    get(_target, prop: string) {
      if (prop === 'returned' || prop === 'no_data' || prop === 'invalid') return summaryStateMeta(prop)
      return undefined
    },
  })
