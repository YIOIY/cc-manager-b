// Pure account-form logic shared by the completeness hint and the submit
// path, so both agree on what "complete" means. No Vue imports here so the
// file can be unit-tested with node --test.

import { randomId } from '../utils/id'
import { getLocale, t } from '../i18n'
import { registerLocationNeedsCustomProxy } from './register-location'

export interface CredentialPayload {
  id_token: string
  access_token: string
  refresh_token: string
  last_refresh: string
  email: string
  account_uuid: string
  organization_uuid: string
  organization_name: string
  claude_device_ids: string[]
  type: string
  expired: string
  proxy_url: string
  verification_status: string
}

export type CredentialKey =
  | 'access_token'
  | 'refresh_token'
  | 'credential_email'
  | 'account_uuid'
  | 'organization_uuid'
  | 'organization_name'
  | 'credential_type'
  | 'last_refresh'
  | 'expired'
  | 'credential_proxy_url'
  | 'verification_status'
  | 'id_token'
  | 'claude_device_ids_text'

export type AccountDateKey = 'register_time' | 'plan_start_time' | 'plan_end_time'

/** Editable state of the account form; every input binds to a known key. */
export interface AccountForm extends Partial<Record<CredentialKey, string>>, Partial<Record<AccountDateKey, string>> {
  id?: string
  oauth_session_id?: string
  vendor?: 'claude' | 'agy' | 'copilot'
  account?: string
  password?: string
  password_configured?: boolean
  credentials_configured?: boolean
  replace_credentials?: boolean
  plan?: string
  expected_plan?: string
  register_location?: string
  proxy_id?: string
  platform_connection_id?: string
  balance?: number
  tags?: string[]
  payment_method?: string
  register_device?: string
  recharge_time?: string
  warranty_period?: number | string
  remark?: string
  submission_job?: { connection_id?: string }
  [key: string]: unknown
}

export const hasValue = (value: unknown): boolean => value !== '' && value !== null && value !== undefined

export const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/
export const RFC3339_PATTERN = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})$/
export const PROXY_URL_PATTERN = /^(https?|socks5h?):\/\/[^\s]+$/i

export const accountRequiredFields: ReadonlyArray<readonly [string, string]> = [
  ['account', 'account'],
  ['password', 'password'],
  ['plan', 'plan'],
  ['register_location', 'register_location'],
  ['register_time', 'register_time'],
  ['plan_start_time', 'plan_start_time'],
  ['plan_end_time', 'plan_end_time'],
  ['platform_connection_id', 'platform_connection_id'],
]

export function accountFieldLabel(fieldKey: string): string {
  const key = `model.accountForm.fields.${fieldKey}`
  const localized = t(key)
  return localized !== key ? localized : fieldKey
}

/** form key → auth_json field (device ids are handled separately). */
export const credentialFields: ReadonlyArray<readonly [CredentialKey, keyof CredentialPayload]> = [
  ['access_token', 'access_token'],
  ['refresh_token', 'refresh_token'],
  ['credential_email', 'email'],
  ['account_uuid', 'account_uuid'],
  ['organization_uuid', 'organization_uuid'],
  ['organization_name', 'organization_name'],
  ['credential_type', 'type'],
  ['last_refresh', 'last_refresh'],
  ['expired', 'expired'],
  ['credential_proxy_url', 'proxy_url'],
  ['verification_status', 'verification_status'],
]

export function credentialFieldLabel(key: string): string {
  if (key === 'credential_email') return t('model.accountForm.credentialEmail')
  return key
}

export const credentialLabels: Record<string, string> = new Proxy({} as Record<string, string>, {
  get(_target, prop: string) {
    return credentialFieldLabel(prop)
  },
})

export const accountPayloadKeys = [
  'account',
  'password',
  'plan',
  'register_location',
  'register_time',
  'plan_start_time',
  'plan_end_time',
  'proxy_id',
  'balance',
  'tags',
  'payment_method',
  'register_device',
  'recharge_time',
  'warranty_period',
  'remark',
] as const

export function keepsSavedCredential(edit: AccountForm): boolean {
  return !!edit.id && !!edit.credentials_configured && !edit.replace_credentials
}

export function normalizeAccountVendor(vendor?: string): 'claude' | 'agy' | 'copilot' {
  if (vendor === 'agy' || vendor === 'copilot') return vendor
  return 'claude'
}

export function isServerOAuthVendor(vendor?: string): boolean {
  return vendor === 'agy' || vendor === 'copilot'
}

export function vendorRequiresPassword(vendor?: string): boolean {
  return normalizeAccountVendor(vendor) !== 'agy'
}

export function vendorRequiresDeliveryProxy(vendor?: string): boolean {
  return normalizeAccountVendor(vendor) === 'agy'
}

export function hasServerOAuthCredential(edit: AccountForm): boolean {
  return hasValue(edit.oauth_session_id) || keepsSavedCredential(edit)
}

export function hasAgyCredential(edit: AccountForm): boolean {
  return hasServerOAuthCredential(edit)
}

function credentialMissing(edit: AccountForm, key: CredentialKey): boolean {
  if (key === 'credential_proxy_url') {
    if (hasValue(edit.proxy_id)) return false
    // US may omit custom proxy; platform auto-assigns.
    if (!registerLocationNeedsCustomProxy(edit.register_location)) return false
  }
  return !hasValue(edit[key])
}

export function parseDeviceIds(text: unknown): string[] {
  return String(text ?? '')
    .split(/[\n,，]+/)
    .map((item) => item.trim())
    .filter(Boolean)
}

const DATE_PATTERN = /^\d{4}-\d{2}-\d{2}$/

function accountDateLabel(key: AccountDateKey): string {
  return accountFieldLabel(key)
}

const accountDateKeys: AccountDateKey[] = ['register_time', 'plan_start_time', 'plan_end_time']

/**
 * Per-field date problems for the onboard wizard. Empty values are reported
 * when requirePresent is true (default); format and ordering always apply to
 * whatever is filled. Does not change the YYYY-MM-DD payload format.
 */
export function accountDateErrors(
  edit: Pick<AccountForm, AccountDateKey>,
  options: { requirePresent?: boolean } = {},
): Partial<Record<AccountDateKey, string>> {
  const requirePresent = options.requirePresent !== false
  const errors: Partial<Record<AccountDateKey, string>> = {}
  const values: Partial<Record<AccountDateKey, string>> = {}
  for (const key of accountDateKeys) {
    const value = String(edit[key] ?? '').trim()
    if (!value) {
      if (requirePresent) errors[key] = t('model.accountForm.dateRequired', { field: accountDateLabel(key) })
      continue
    }
    if (!DATE_PATTERN.test(value)) {
      errors[key] = t('model.accountForm.dateInvalid', { field: accountDateLabel(key) })
      continue
    }
    values[key] = value
  }
  if (values.register_time && values.plan_start_time && values.register_time > values.plan_start_time) {
    errors.register_time = t('model.accountForm.registerAfterPlan')
  }
  if (values.plan_start_time && values.plan_end_time && values.plan_start_time >= values.plan_end_time) {
    errors.plan_end_time = t('model.accountForm.planEndAfterStart')
  }
  return errors
}

function firstAccountDateError(errors: Partial<Record<AccountDateKey, string>>): AccountDateKey | null {
  return accountDateKeys.find((key) => errors[key]) || null
}

/** Labels of everything still missing; empty means the form can be submitted. */
export function missingAccountFields(edit: AccountForm): string[] {
  const vendor = normalizeAccountVendor(edit.vendor)
  const serverOAuth = isServerOAuthVendor(vendor)
  const missing: string[] = []
  for (const [key] of accountRequiredFields) {
    if (key === 'password' && (edit.password_configured || !vendorRequiresPassword(vendor))) continue
    if (accountDateKeys.includes(key as AccountDateKey)) continue
    if (!hasValue(edit[key])) missing.push(accountFieldLabel(key))
  }
  for (const message of Object.values(accountDateErrors(edit))) {
    if (message) missing.push(message)
  }
  if (serverOAuth) {
    if (!hasServerOAuthCredential(edit))
      missing.push(
        t(vendor === 'copilot' ? 'onboard.copilotAuthorizationRequired' : 'onboard.agyAuthorizationRequired'),
      )
    if (vendorRequiresDeliveryProxy(vendor) && !hasValue(edit.proxy_id)) missing.push(accountFieldLabel('proxy_id'))
  } else if (!keepsSavedCredential(edit)) {
    for (const [key] of credentialFields) if (credentialMissing(edit, key)) missing.push(credentialLabels[key]!)
  }
  return missing
}

/**
 * Builds auth_json from the per-field inputs. Returns null when the saved
 * credential is kept or nothing was entered; throws with a user-facing
 * message when the entered credential is incomplete or malformed.
 */
export function buildCredential(
  edit: AccountForm,
  options: { reuseSavedFields?: boolean } = {},
): CredentialPayload | null {
  if (keepsSavedCredential(edit)) return null
  const reusableFields = new Set<CredentialKey>(
    options.reuseSavedFields ? ['account_uuid', 'organization_name', 'credential_proxy_url'] : [],
  )
  const entered =
    credentialFields.some(([key]) => hasValue(edit[key])) ||
    hasValue(edit.id_token) ||
    hasValue(edit.claude_device_ids_text)
  if (!entered) return null
  const missing = credentialFields
    .filter(([key]) => !reusableFields.has(key) && credentialMissing(edit, key))
    .map(([, field]) => field as string)
  const listSep = getLocale() === 'zh-CN' ? '、' : ', '
  if (missing.length) throw new Error(t('model.accountForm.credMissing', { fields: missing.join(listSep) }))
  const email = String(edit.credential_email).trim()
  if (!EMAIL_PATTERN.test(email)) throw new Error(t('model.accountForm.emailInvalid'))
  if (edit.account && email.toLowerCase() !== String(edit.account).trim().toLowerCase())
    throw new Error(t('model.accountForm.emailMismatch'))
  for (const key of ['last_refresh', 'expired'] as const) {
    if (!RFC3339_PATTERN.test(String(edit[key]))) throw new Error(t('model.accountForm.rfc3339', { field: key }))
  }
  const proxy = edit.proxy_id ? '' : String(edit.credential_proxy_url ?? '').trim()
  if (!edit.proxy_id && proxy && !PROXY_URL_PATTERN.test(proxy)) throw new Error(t('model.accountForm.proxyUrl'))
  if (
    !edit.proxy_id &&
    !proxy &&
    !options.reuseSavedFields &&
    registerLocationNeedsCustomProxy(edit.register_location)
  ) {
    throw new Error(t('model.accountForm.proxyUrl'))
  }
  // Leave empty when reusing sealed fields so the API can inherit; otherwise
  // mint once and write back so retries keep a stable idempotent payload.
  const parsed = parseDeviceIds(edit.claude_device_ids_text)
  let deviceIds = parsed
  if (!deviceIds.length && !options.reuseSavedFields) {
    const minted = randomId()
    edit.claude_device_ids_text = minted
    deviceIds = [minted]
  }
  return {
    id_token: String(edit.id_token ?? ''),
    access_token: String(edit.access_token),
    refresh_token: String(edit.refresh_token),
    last_refresh: String(edit.last_refresh),
    email,
    account_uuid: String(edit.account_uuid ?? ''),
    organization_uuid: String(edit.organization_uuid),
    organization_name: String(edit.organization_name ?? ''),
    claude_device_ids: deviceIds,
    type: String(edit.credential_type),
    expired: String(edit.expired),
    proxy_url: proxy,
    verification_status: String(edit.verification_status),
  }
}

/** Validates the whole form and returns the onboarding request body. */
export function buildOnboardPayload(edit: AccountForm): Record<string, unknown> {
  const vendor = normalizeAccountVendor(edit.vendor)
  const serverOAuth = isServerOAuthVendor(vendor)
  const needsPassword = vendorRequiresPassword(vendor)
  for (const [key] of accountRequiredFields) {
    if (key === 'password' && (edit.password_configured || !needsPassword)) continue
    if (accountDateKeys.includes(key as AccountDateKey)) continue
    if (!hasValue(edit[key])) throw new Error(t('model.accountForm.fieldRequired', { field: accountFieldLabel(key) }))
  }
  const dateErrors = accountDateErrors(edit)
  const dateKey = firstAccountDateError(dateErrors)
  if (dateKey) throw new Error(dateErrors[dateKey]!)
  const account = String(edit.account)
  if (account.includes('@') && !EMAIL_PATTERN.test(account)) throw new Error(t('model.accountForm.accountEmailInvalid'))
  const credential = serverOAuth ? null : buildCredential(edit)
  if (!serverOAuth && !credential && !edit.credentials_configured && !edit.oauth_session_id) {
    throw new Error(t('model.accountForm.credRequired'))
  }
  if (serverOAuth && !hasServerOAuthCredential(edit)) {
    throw new Error(
      t(vendor === 'copilot' ? 'onboard.copilotAuthorizationRequired' : 'onboard.agyAuthorizationRequired'),
    )
  }
  if (vendorRequiresDeliveryProxy(vendor) && !edit.proxy_id)
    throw new Error(t('model.accountForm.fieldRequired', { field: accountFieldLabel('proxy_id') }))
  const payload: Record<string, unknown> = { platform_connection_id: edit.platform_connection_id, vendor }
  if (credential) payload.auth_json = credential
  if (edit.oauth_session_id) payload.oauth_session_id = edit.oauth_session_id
  if (vendor === 'copilot' && hasValue(edit.expected_plan)) {
    payload.expected_plan = String(edit.expected_plan).trim()
  }
  // An empty proxy_id explicitly clears a saved Copilot delivery proxy.
  if (vendorRequiresDeliveryProxy(vendor) || (vendor === 'copilot' && edit.id && edit.proxy_id === ''))
    payload.proxy_id = edit.proxy_id || ''
  else if (hasValue(edit.proxy_id)) payload.proxy_id = edit.proxy_id
  const claudeOnlyKeys = new Set(['balance', 'payment_method', 'register_device', 'recharge_time', 'warranty_period'])
  for (const key of accountPayloadKeys) {
    if (key === 'password' && !needsPassword) continue
    if (key === 'tags' && vendor === 'copilot') continue
    if (serverOAuth && claudeOnlyKeys.has(key)) continue
    if (key === 'proxy_id') continue
    if (hasValue(edit[key])) payload[key] = edit[key]
  }
  return payload
}

/** Apply AGY OAuth summary (no tokens in the browser). */
export function applyAgyOAuthSummary(
  edit: AccountForm,
  result: { oauth_session_id: string; account: string; expires_at?: string },
): void {
  edit.vendor = 'agy'
  edit.oauth_session_id = result.oauth_session_id
  if (result.account) edit.account = result.account
  edit.replace_credentials = true
}

/** Apply Copilot OAuth Device Flow summary (no tokens in the browser). */
export function applyCopilotOAuthSummary(
  edit: AccountForm,
  result: { oauth_session_id: string; account?: string; login?: string; plan?: string },
): void {
  edit.vendor = 'copilot'
  edit.oauth_session_id = result.oauth_session_id
  const identity = result.account || result.login || ''
  if (identity && !edit.id) edit.account = identity
  // Keep outer supplier plan independent from GitHub's detected expected_plan,
  // and always reset stale expected_plan when the new auth did not report one.
  const detectedPlan = result.plan?.trim() || ''
  if (detectedPlan) edit.expected_plan = detectedPlan
  else delete edit.expected_plan
  edit.replace_credentials = true
}

/**
 * Credential refresh for an already-linked account: proxy_id always, auth_json
 * only when replacing. Omitting auth_json tells the API to reuse the sealed copy.
 * Optional claude_device_ids overlay lets a no-OAuth retry patch device ids onto
 * the sealed credential.
 */
export function buildReauthorizePayload(edit: AccountForm): {
  auth_json?: CredentialPayload
  proxy_id: string
  claude_device_ids?: string[]
  oauth_session_id?: string
  expected_plan?: string
} {
  const vendor = normalizeAccountVendor(edit.vendor)
  const serverOAuth = isServerOAuthVendor(vendor)
  const proxy_id = String(edit.proxy_id ?? '')
  const expectedPlan =
    vendor === 'copilot' && hasValue(edit.expected_plan) ? { expected_plan: String(edit.expected_plan).trim() } : {}
  if (keepsSavedCredential(edit)) {
    if (serverOAuth) return { proxy_id, ...expectedPlan }
    const ids = parseDeviceIds(edit.claude_device_ids_text)
    return ids.length ? { proxy_id, claude_device_ids: ids } : { proxy_id }
  }
  if (serverOAuth) {
    if (!edit.oauth_session_id)
      throw new Error(
        t(vendor === 'copilot' ? 'onboard.copilotAuthorizationRequired' : 'onboard.agyAuthorizationRequired'),
      )
    return { proxy_id, oauth_session_id: edit.oauth_session_id, ...expectedPlan }
  }
  const credential = buildCredential(edit, { reuseSavedFields: !!edit.id && !!edit.credentials_configured })
  if (!credential) throw new Error(t('model.accountForm.finishOAuth'))
  return {
    auth_json: credential,
    proxy_id,
    ...(edit.oauth_session_id ? { oauth_session_id: edit.oauth_session_id } : {}),
  }
}

/** Default dates for a brand-new account: registered today, plan starts today and runs one month. */
export function defaultAccountDates(today = new Date()): Record<AccountDateKey, string> {
  const iso = (d: Date) => d.toISOString().slice(0, 10)
  // Same day next month, clamped to that month's last day (Jan 31 → Feb 28).
  const y = today.getUTCFullYear()
  const m = today.getUTCMonth() + 1
  const lastDay = new Date(Date.UTC(y, m + 1, 0)).getUTCDate()
  const end = new Date(Date.UTC(y, m, Math.min(today.getUTCDate(), lastDay)))
  return { register_time: iso(today), plan_start_time: iso(today), plan_end_time: iso(end) }
}

export interface CredentialFillResult {
  /** labels of fields that received a value */
  filled: string[]
  /** labels of required credential fields still empty afterwards */
  missing: string[]
  /** account / password were also taken from an import-style object */
  accountFilled: boolean
}

/**
 * Fills the credential inputs from a pasted JSON object. Accepts the bare
 * auth_json object or an import-style record ({account, password, auth_json}).
 * Fields the supplier treats as constants get defaults when absent so a
 * minimal export (tokens + ids) is enough. Throws on malformed JSON.
 */
export function applyCredentialJson(edit: AccountForm, text: string, now = new Date()): CredentialFillResult {
  let value: unknown
  try {
    value = JSON.parse(text)
  } catch {
    throw new Error(t('model.accountForm.jsonInvalid'))
  }
  if (Array.isArray(value)) value = value[0]
  if (!value || typeof value !== 'object') throw new Error(t('model.accountForm.jsonObject'))
  const record = value as Record<string, unknown>
  let auth = record
  let accountFilled = false
  if (record.auth_json && typeof record.auth_json === 'object') {
    auth = record.auth_json as Record<string, unknown>
    if (typeof record.account === 'string' && !hasValue(edit.account)) {
      edit.account = record.account
      accountFilled = true
    }
    if (typeof record.password === 'string' && !hasValue(edit.password)) {
      edit.password = record.password
      accountFilled = true
    }
  } else if (typeof auth.auth_json === 'string') {
    return applyCredentialJson(edit, auth.auth_json, now)
  }
  const filled: string[] = []
  const set = (key: CredentialKey, raw: unknown) => {
    if (raw === undefined || raw === null || raw === '') return
    edit[key] = String(raw)
    filled.push(credentialLabels[key]!)
  }
  for (const [key, field] of credentialFields) set(key, auth[field])
  set('id_token', auth.id_token)
  if (Array.isArray(auth.claude_device_ids)) {
    const ids = auth.claude_device_ids.map((id) => String(id).trim()).filter(Boolean)
    if (ids.length) {
      edit.claude_device_ids_text = ids.join('\n')
      filled.push(credentialLabels.claude_device_ids_text!)
    }
  } else if (typeof auth.claude_device_ids === 'string') {
    set('claude_device_ids_text', auth.claude_device_ids)
  }
  // Constants and derivable values: only when the export left them out.
  if (!hasValue(edit.credential_type)) edit.credential_type = 'claude'
  if (!hasValue(edit.verification_status)) edit.verification_status = 'not_required'
  if (!hasValue(edit.last_refresh)) edit.last_refresh = now.toISOString().replace(/\.\d{3}Z$/, 'Z')
  if (!hasValue(edit.credential_email) && hasValue(edit.account) && EMAIL_PATTERN.test(String(edit.account)))
    edit.credential_email = String(edit.account).trim()
  const missing = credentialFields
    .filter(([key]) => credentialMissing(edit, key))
    .map(([key]) => credentialLabels[key]!)
  return { filled, missing, accountFilled }
}

/** Compact description of a completed authorization, shown by ClaudeOAuthPanel. */
export interface OAuthSummary {
  email: string
  organization?: string
  plan?: string
  expiry?: string
}

export interface OAuthResult {
  oauth_session_id?: string
  auth_json: Partial<CredentialPayload>
  plan?: string
  register_time?: string
  warnings: string[]
}

/** A fresh authorization replaces credentials atomically, never mixing tokens
 * or device identities from different accounts. Unknown fields stay blank.
 * The inferred rate-limit tier only fills an empty delivery plan. */
export function applyOAuthResult(edit: AccountForm, result: OAuthResult): CredentialFillResult {
  const email = result.auth_json.email?.trim()
  if (email && edit.account && email.toLowerCase() !== edit.account.trim().toLowerCase())
    throw new Error(t('model.accountForm.oauthEmailMismatch'))
  const next: AccountForm = { ...edit, oauth_session_id: result.oauth_session_id }
  for (const [key] of credentialFields) next[key] = ''
  next.id_token = ''
  next.claude_device_ids_text = ''
  if (email) next.account = email
  const filled = applyCredentialJson(next, JSON.stringify(result.auth_json))
  if (result.plan && !hasValue(next.plan)) next.plan = result.plan
  if (result.register_time) next.register_time = result.register_time
  Object.assign(edit, next)
  return filled
}

// ---------------------------------------------------------------------------
// Completion checklist: what OAuth cannot provide and the user must add.
// Anchors are DOM ids the dialog puts on its form items so a checklist entry
// can scroll to the field.

export const fieldAnchors = {
  account: 'field-account',
  password: 'field-password',
  plan: 'field-plan',
  registerTime: 'field-register-time',
  planStart: 'field-plan-start',
  planEnd: 'field-plan-end',
  connection: 'field-connection',
  registerLocation: 'field-register-location',
  proxy: 'field-proxy',
  deviceIds: 'field-device-ids',
  credentials: 'field-credentials',
} as const

export interface ChecklistItem {
  key: string
  label: string
  hint: string
  done: boolean
  anchor: string
}

/**
 * Ordered checklist of the fields a Claude authorization never fills.
 * Fixed items are always present with a done flag; identity items (account,
 * plan, register_time) are only listed while they are still missing, since
 * OAuth normally provides them.
 */
export function completionChecklist(
  edit: AccountForm,
  names: { connection?: string; proxy?: string } = {},
): ChecklistItem[] {
  const saved = keepsSavedCredential(edit)
  const items: ChecklistItem[] = []
  if (!hasValue(edit.account))
    items.push({
      key: 'account',
      label: t('model.accountForm.checklist.account'),
      hint: t('model.accountForm.checklist.accountHint'),
      done: false,
      anchor: fieldAnchors.account,
    })
  if (!hasValue(edit.plan))
    items.push({
      key: 'plan',
      label: t('model.accountForm.checklist.plan'),
      hint: t('model.accountForm.checklist.planHint'),
      done: false,
      anchor: fieldAnchors.plan,
    })
  if (!hasValue(edit.register_time))
    items.push({
      key: 'register_time',
      label: t('model.accountForm.checklist.register_time'),
      hint: t('model.accountForm.checklist.registerHint'),
      done: false,
      anchor: fieldAnchors.registerTime,
    })
  const deviceCount = parseDeviceIds(edit.claude_device_ids_text).length
  const vendor = normalizeAccountVendor(edit.vendor)
  const serverOAuth = isServerOAuthVendor(vendor)
  if (vendorRequiresPassword(vendor)) {
    items.push({
      key: 'password',
      label: t('model.accountForm.checklist.password'),
      hint: t('model.accountForm.checklist.passwordHint'),
      done: hasValue(edit.password) || !!edit.password_configured,
      anchor: fieldAnchors.password,
    })
  }
  items.push({
    key: 'plan_dates',
    label: t('model.accountForm.checklist.plan_dates'),
    hint: t('model.accountForm.checklist.planDatesHint'),
    done: hasValue(edit.plan_start_time) && hasValue(edit.plan_end_time),
    anchor: fieldAnchors.planStart,
  })
  if (!serverOAuth) {
    items.push({
      key: 'device_ids',
      label: t('model.accountForm.checklist.device_ids'),
      hint: saved
        ? t('model.accountForm.checklist.deviceReuse')
        : deviceCount
          ? t('model.accountForm.checklist.deviceFilled', { n: deviceCount })
          : t('model.accountForm.checklist.deviceOptional'),
      done: true,
      anchor: fieldAnchors.deviceIds,
    })
  }
  items.push(
    {
      key: 'connection',
      label: t('model.accountForm.checklist.connection'),
      hint:
        hasValue(edit.platform_connection_id) && names.connection
          ? t('model.accountForm.checklist.connectionPicked', { name: names.connection })
          : t('model.accountForm.checklist.connectionPick'),
      done: hasValue(edit.platform_connection_id),
      anchor: fieldAnchors.connection,
    },
    {
      key: 'register_location',
      label: t('model.accountForm.checklist.register_location'),
      hint: hasValue(edit.register_location)
        ? t('model.accountForm.checklist.regionPicked', { code: edit.register_location })
        : t('model.accountForm.checklist.regionPick'),
      done: hasValue(edit.register_location),
      anchor: fieldAnchors.registerLocation,
    },
    {
      key: 'proxy',
      label: t('model.accountForm.checklist.proxy'),
      hint:
        hasValue(edit.proxy_id) && names.proxy
          ? t('model.accountForm.checklist.proxyPicked', { name: names.proxy })
          : !hasValue(edit.proxy_id) && hasValue(edit.credential_proxy_url)
            ? t('model.accountForm.checklist.proxyUrlFilled')
            : vendor === 'copilot'
              ? t('model.accountForm.checklist.proxyOptionalCopilot')
              : !serverOAuth && !registerLocationNeedsCustomProxy(edit.register_location)
                ? t('model.accountForm.checklist.proxyOptionalUS')
                : t('model.accountForm.checklist.proxyPick'),
      done:
        vendor === 'agy'
          ? hasValue(edit.proxy_id)
          : vendor === 'copilot'
            ? true
            : saved ||
              hasValue(edit.proxy_id) ||
              hasValue(edit.credential_proxy_url) ||
              !registerLocationNeedsCustomProxy(edit.register_location),
      anchor: fieldAnchors.proxy,
    },
  )
  // Credential fields OAuth normally supplies; listed only while some are
  // missing (a thin paste, or a profile call that failed upstream).
  if (serverOAuth && !hasServerOAuthCredential(edit)) {
    items.push({
      key: 'credentials',
      label: t('model.accountForm.checklist.credentials'),
      hint: t(vendor === 'copilot' ? 'onboard.copilotAuthorizationRequired' : 'onboard.agyAuthorizationRequired'),
      done: false,
      anchor: fieldAnchors.credentials,
    })
  } else if (!saved && !serverOAuth) {
    const gaps = credentialFields
      .filter(([key]) => key !== 'credential_proxy_url' && credentialMissing(edit, key))
      .map(([, field]) => field as string)
    if (gaps.length)
      items.push({
        key: 'credentials',
        label: t('model.accountForm.checklist.credentials'),
        hint: t('model.accountForm.checklist.credGaps', { fields: gaps.join(getLocale() === 'zh-CN' ? '、' : ', ') }),
        done: false,
        anchor: fieldAnchors.credentials,
      })
  }
  return items
}

const accountDateAnchors: Record<AccountDateKey, string> = {
  register_time: fieldAnchors.registerTime,
  plan_start_time: fieldAnchors.planStart,
  plan_end_time: fieldAnchors.planEnd,
}

/** Anchor of the first thing still missing, or null when the form is complete. */
export function firstMissingAnchor(edit: AccountForm): string | null {
  const pending = completionChecklist(edit).find((item) => !item.done)
  if (pending) return pending.anchor
  // Everything is present; what remains can only be a date format/ordering problem.
  const dateKey = firstAccountDateError(accountDateErrors(edit, { requirePresent: false }))
  if (dateKey) return accountDateAnchors[dateKey]
  const rest = missingAccountFields(edit)
  if (!rest.length) return null
  return fieldAnchors.credentials
}

/** Human-readable remaining lifetime of the access token; empty when unknown. */
export function describeTokenExpiry(expired: unknown, now = new Date()): string {
  if (typeof expired !== 'string' || !expired) return ''
  const at = Date.parse(expired)
  if (Number.isNaN(at)) return ''
  const minutes = Math.round((at - now.getTime()) / 60000)
  if (minutes <= 0) return t('model.accountForm.tokenExpired')
  if (minutes < 60) return t('model.accountForm.tokenMinutes', { n: minutes })
  const hours = Math.round(minutes / 60)
  if (hours < 48) return t('model.accountForm.tokenHours', { n: hours })
  return t('model.accountForm.tokenDays', { n: Math.round(hours / 24) })
}
