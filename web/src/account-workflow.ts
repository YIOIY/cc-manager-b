import type { ErrorCode } from './generated/error-codes'
import { localizedErrorMessage } from './errors-i18n'
import { t } from './i18n'
export type DeliveryState = 'pending' | 'submitting' | 'linked' | 'failed' | 'unknown'

const deliveryTones: Record<DeliveryState, string> = {
  pending: 'pending',
  submitting: 'progress',
  linked: 'success',
  failed: 'danger',
  unknown: 'warning',
}

export type DeliveryStateMeta = { label: string; tone: string; action: string; description: string }

export function deliveryStateMeta(state: DeliveryState): DeliveryStateMeta {
  return {
    label: t(`list.onboardingState.${state}`),
    tone: deliveryTones[state],
    action: t(`workflow.delivery.actions.${state}`),
    description: t(`workflow.delivery.descriptions.${state}`),
  }
}

/** @deprecated use deliveryStateMeta; kept for typing at call sites */
export const deliveryStates: Record<DeliveryState, DeliveryStateMeta> = new Proxy(
  {} as Record<DeliveryState, DeliveryStateMeta>,
  {
    get(_target, prop: string) {
      if (Object.hasOwn(deliveryTones, prop)) return deliveryStateMeta(prop as DeliveryState)
      return undefined
    },
  },
)

export interface DeliveryInput {
  platform_links?: Array<{ ingestion_state?: string }>
  onboarding_state?: string
}

export function deliveryState(account: DeliveryInput): DeliveryState {
  if (account.platform_links?.some((link) => link.ingestion_state === 'accepted')) return 'linked'
  const state = account.onboarding_state
  if (state && Object.hasOwn(deliveryTones, state)) return state as DeliveryState
  return 'pending'
}

export function runtimeLabel(status: string) {
  const key = `list.platformStatus.${status}`
  const localized = t(key)
  if (localized !== key) return localized
  return status || t('workflow.platformStatusPending')
}

/** Platform statuses where a Claude credential refresh may help recover the account. */
export const reauthStatuses = new Set(['login_failed', 're_login', 're_login_failed', 'sync_failed'])

export function needsReauth(status: string | undefined | null): boolean {
  return !!status && reauthStatuses.has(status)
}

/** Text for a submission outcome: the stored message, else generated copy. */
export function outcomeText(job?: { code?: string; message?: string; hint?: string } | null): string {
  if (job?.message) return job.message
  const code = job?.code as ErrorCode | undefined
  if (code) {
    const localized = localizedErrorMessage(code)
    if (localized) return localized
  }
  return t('workflow.outcomeFallback')
}

/** Card / list copy: prefer the last job's concrete error over the generic state blurb. */
export function deliveryDescription(
  state: DeliveryState,
  job?: { code?: string; message?: string; hint?: string } | null,
): string {
  if ((state === 'failed' || state === 'unknown') && job && (job.message || job.code)) {
    const detail = outcomeText(job)
    if (job.hint && job.message && !job.message.includes(job.hint)) {
      return `${detail}（${job.hint}）`
    }
    return detail
  }
  return deliveryStateMeta(state).description
}

/** @deprecated kept for old call sites; same lookup as outcomeText. */
export function deliveryIssue(code: string) {
  return outcomeText({ code })
}
