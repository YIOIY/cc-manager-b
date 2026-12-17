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

export interface CopilotAuthPayload {
  type: 'github_oauth'
  oauth_token: string
  expected_login: string
  expected_plan: string
  [key: string]: unknown
}

export type AgyAuthPayload =
  | { refresh_token: string; id_token_email?: string }
  | {
      auth_method: string
      id_token_email: string
      token: {
        access_token: string
        token_type?: string
        refresh_token: string
        expiry: string
        [key: string]: unknown
      }
      [key: string]: unknown
    }

export type AccountDateKey = 'register_time' | 'plan_start_time' | 'plan_end_time'

/** Editable state of the account form; every input binds to a known key. */
export interface AccountForm extends Partial<Record<CredentialKey, string>>, Partial<Record<AccountDateKey, string>> {
  id?: string
  oauth_session_id?: string
  vendor?: 'claude' | 'agy' | 'copilot'
  agy_auth_json?: AgyAuthPayload | null
  copilot_auth_json?: CopilotAuthPayload | null
  account?: string
  password?: string
  password_configured?: boolean
  credentials_configured?: boolean
  replace_credentials?: boolean
  plan?: string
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
export const GITHUB_USERNAME_PATTERN = /^[A-Za-z0-9-]{1,39}$/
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

export function hasAgyCredential(edit: AccountForm): boolean {
  return hasValue(edit.oauth_session_id) || !!edit.agy_auth_json || keepsSavedCredential(edit)
}

export function agyAuthModeOf(auth: AgyAuthPayload | null | undefined): 'rt' | 'cli' | '' {
  if (!auth) return ''
  return 'token' in auth && auth.token ? 'cli' : 'rt'
}

// Decode only known wrappers, never search arbitrary fields for credentials.
function credentialObject(text: string, vendor: 'agy' | 'copilot'): Record<string, unknown> {
  const errors = vendor === 'agy' ? 'onboard.agyErrors' : 'onboard.copilotErrors'
  let value: unknown = text
  // Bound decoding even when each wrapper contains another JSON string.
  for (let depth = 0; depth < 8; depth++) {
    if (typeof value === 'string') {
      try {
        value = JSON.parse(value.trim())
      } catch {
        throw new Error(t(`${errors}.invalidJson`))
      }
      continue
    }
    if (Array.isArray(value)) {
      if (value.length !== 1) throw new Error(t('onboard.oneCredential'))
      value = value[0]
      continue
    }
    if (!value || typeof value !== 'object') throw new Error(t(`${errors}.jsonObject`))
    const obj = value as Record<string, unknown>
    const isCredential =
      vendor === 'agy'
        ? 'auth_method' in obj || 'refresh_token' in obj || typeof obj.token === 'object'
        : 'oauth_token' in obj || obj.type === 'github_oauth'
    if (isCredential) return obj
    if ('auth_json' in obj) value = obj.auth_json
    else if ('data' in obj) value = obj.data
    else return obj
  }
  throw new Error(t(`${errors}.unrecognized`))
}

function credentialString(value: unknown): string {
  return typeof value === 'string' ? value.trim() : ''
}

/**
 * Parses and validates an AGY manual auth_json string:
 *   1. RT shorthand: {"refresh_token":"..."}
 *   2. Antigravity CLI full JSON: {"auth_method":"consumer","id_token_email":"...","token":{...}}
 * Never keeps proxy_url inside auth_json.
 */
export function parseAgyAuthJson(text: string): { auth: AgyAuthPayload; mode: 'rt' | 'cli'; email?: string } {
  const obj = credentialObject(text, 'agy')
  const hasToken = obj.token !== undefined && obj.token !== null
  const hasMethod = typeof obj.auth_method === 'string' && obj.auth_method.trim() !== ''
  // RT shorthand: {"refresh_token":"..."}
  if (!hasToken && !hasMethod && 'refresh_token' in obj) {
    const rt = credentialString(obj.refresh_token)
    if (!rt) throw new Error(t('onboard.agyErrors.missingRefreshToken'))
    const email = typeof obj.id_token_email === 'string' ? obj.id_token_email.trim() : ''
    if (email && !EMAIL_PATTERN.test(email)) throw new Error(t('onboard.agyErrors.invalidEmail'))
    const auth: AgyAuthPayload = email ? { refresh_token: rt, id_token_email: email } : { refresh_token: rt }
    return { auth, mode: 'rt', ...(email ? { email } : {}) }
  }
  // Full Antigravity CLI JSON
  const auth_method = credentialString(obj.auth_method)
  const id_token_email = credentialString(obj.id_token_email)
  const tokenRaw = obj.token
  const missing: string[] = []
  if (!auth_method) missing.push('auth_method')
  if (!id_token_email) missing.push('id_token_email')
  if (!tokenRaw || typeof tokenRaw !== 'object' || Array.isArray(tokenRaw)) {
    missing.push('token')
  }
  if (missing.length === 3) throw new Error(t('onboard.agyErrors.unrecognized'))
  if (missing.length) {
    throw new Error(t('onboard.agyErrors.missingFields', { fields: missing.join(', ') }))
  }
  if (!EMAIL_PATTERN.test(id_token_email)) {
    throw new Error(t('onboard.agyErrors.invalidEmail'))
  }
  const tokenObj = tokenRaw as Record<string, unknown>
  const access_token = credentialString(tokenObj.access_token)
  const refresh_token = credentialString(tokenObj.refresh_token)
  const expiry = credentialString(tokenObj.expiry)
  const tokenMissing: string[] = []
  if (!access_token) tokenMissing.push('token.access_token')
  if (!refresh_token) tokenMissing.push('token.refresh_token')
  if (!expiry) tokenMissing.push('token.expiry')
  if (tokenMissing.length) {
    throw new Error(t('onboard.agyErrors.missingFields', { fields: tokenMissing.join(', ') }))
  }
  if (!RFC3339_PATTERN.test(expiry)) {
    throw new Error(t('onboard.agyErrors.invalidExpiry'))
  }
  const clean: Record<string, unknown> = { ...obj }
  delete clean.proxy_url
  clean.auth_method = auth_method
  clean.id_token_email = id_token_email
  clean.token = {
    ...tokenObj,
    access_token,
    refresh_token,
    expiry,
  }
  return { auth: clean as AgyAuthPayload, mode: 'cli', email: id_token_email }
}

export function hasCopilotCredential(edit: AccountForm): boolean {
  return hasValue(edit.oauth_session_id) || !!edit.copilot_auth_json || keepsSavedCredential(edit)
}

export function suggestedCopilotPlan(expectedPlan: string): string {
  const p = String(expectedPlan || '').trim()
  if (!p || p.toLowerCase() === 'free') return ''
  const lower = p.toLowerCase()
  if (lower.startsWith('copilot/')) return p
  if (lower === 'individual' || lower === 'individual_pro' || lower === 'pro') return 'copilot/pro'
  return `copilot/${p}`
}

/**
 * Parses and validates a 4-field GitHub Copilot auth_json string (or an
 * object wrapping { auth_json }). Rejects free plans, omits proxy_url, and
 * preserves any additional keys for downstream passthrough.
 */
export function parseCopilotAuthJson(text: string): CopilotAuthPayload {
  const obj = credentialObject(text, 'copilot')
  const type = credentialString(obj.type)
  const oauth_token = credentialString(obj.oauth_token)
  const expected_login = credentialString(obj.expected_login)
  const expected_plan = credentialString(obj.expected_plan)
  const missing: string[] = []
  if (!type) missing.push('type')
  if (!oauth_token) missing.push('oauth_token')
  if (!expected_login) missing.push('expected_login')
  if (!expected_plan) missing.push('expected_plan')
  if (missing.length === 4) throw new Error(t('onboard.copilotErrors.unrecognized'))
  if (missing.length) {
    throw new Error(t('onboard.copilotErrors.missingFields', { fields: missing.join(', ') }))
  }
  if (type !== 'github_oauth') {
    throw new Error(t('onboard.copilotErrors.invalidType'))
  }
  if (!GITHUB_USERNAME_PATTERN.test(expected_login)) {
    throw new Error(t('onboard.copilotErrors.invalidLogin'))
  }
  if (expected_plan.toLowerCase() === 'free') {
    throw new Error(t('onboard.copilotErrors.freePlan'))
  }
  const clean: Record<string, unknown> = { ...obj }
  delete clean.proxy_url
  return { ...clean, type: 'github_oauth', oauth_token, expected_login, expected_plan }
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
  const missing: string[] = []
  for (const [key] of accountRequiredFields) {
    if (key === 'password' && (edit.password_configured || edit.vendor === 'agy')) continue
    if (accountDateKeys.includes(key as AccountDateKey)) continue
    if (!hasValue(edit[key])) missing.push(accountFieldLabel(key))
  }
  for (const message of Object.values(accountDateErrors(edit))) {
    if (message) missing.push(message)
  }
  if (edit.vendor === 'agy') {
    if (!hasAgyCredential(edit)) missing.push(t('onboard.agyAuthorizationRequired'))
    const agyNeedsProxy = hasValue(edit.oauth_session_id) || registerLocationNeedsCustomProxy(edit.register_location)
    if (agyNeedsProxy && !hasValue(edit.proxy_id)) missing.push(accountFieldLabel('proxy_id'))
  } else if (edit.vendor === 'copilot') {
    if (!hasCopilotCredential(edit)) missing.push(t('onboard.copilotAuthorizationRequired'))
    const copilotNeedsProxy =
      hasValue(edit.oauth_session_id) || registerLocationNeedsCustomProxy(edit.register_location)
    if (copilotNeedsProxy && !hasValue(edit.proxy_id)) missing.push(accountFieldLabel('proxy_id'))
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
  const vendor = edit.vendor === 'agy' ? 'agy' : edit.vendor === 'copilot' ? 'copilot' : 'claude'
  for (const [key] of accountRequiredFields) {
    if (key === 'password' && (edit.password_configured || vendor === 'agy')) continue
    if (accountDateKeys.includes(key as AccountDateKey)) continue
    if (!hasValue(edit[key])) throw new Error(t('model.accountForm.fieldRequired', { field: accountFieldLabel(key) }))
  }
  const dateErrors = accountDateErrors(edit)
  const dateKey = firstAccountDateError(dateErrors)
  if (dateKey) throw new Error(dateErrors[dateKey]!)
  const account = String(edit.account).trim()
  if (/\s/.test(account) || (account.includes('@') && !EMAIL_PATTERN.test(account))) {
    throw new Error(t('model.accountForm.accountEmailInvalid'))
  }
  if (vendor === 'copilot') {
    if (!hasCopilotCredential(edit)) throw new Error(t('onboard.copilotAuthorizationRequired'))
    const copilotNeedsProxy =
      hasValue(edit.oauth_session_id) || registerLocationNeedsCustomProxy(edit.register_location)
    if (copilotNeedsProxy && !hasValue(edit.proxy_id)) {
      throw new Error(t('model.accountForm.fieldRequired', { field: accountFieldLabel('proxy_id') }))
    }
  }
  const credential = vendor === 'claude' ? buildCredential(edit) : null
  if (vendor === 'claude' && !credential && !edit.credentials_configured && !edit.oauth_session_id) {
    throw new Error(t('model.accountForm.credRequired'))
  }
  if (vendor === 'agy') {
    if (!hasAgyCredential(edit)) throw new Error(t('onboard.agyAuthorizationRequired'))
    const agyNeedsProxy = hasValue(edit.oauth_session_id) || registerLocationNeedsCustomProxy(edit.register_location)
    if (agyNeedsProxy && !hasValue(edit.proxy_id)) {
      throw new Error(t('model.accountForm.fieldRequired', { field: accountFieldLabel('proxy_id') }))
    }
    const authEmail =
      edit.agy_auth_json && typeof edit.agy_auth_json.id_token_email === 'string'
        ? edit.agy_auth_json.id_token_email.trim()
        : ''
    if (authEmail && authEmail.toLowerCase() !== account.toLowerCase()) {
      throw new Error(t('onboard.agyErrors.emailMismatch'))
    }
  }
  const payload: Record<string, unknown> = { platform_connection_id: edit.platform_connection_id, vendor }
  if (vendor === 'copilot') {
    if (edit.oauth_session_id) payload.oauth_session_id = edit.oauth_session_id
    else if (edit.copilot_auth_json) payload.auth_json = edit.copilot_auth_json
  } else if (vendor === 'agy') {
    if (edit.oauth_session_id) payload.oauth_session_id = edit.oauth_session_id
    else if (edit.agy_auth_json) payload.auth_json = edit.agy_auth_json
  } else {
    if (credential) payload.auth_json = credential
    if (edit.oauth_session_id) payload.oauth_session_id = edit.oauth_session_id
  }
  // Send proxy_id whenever selected; omit empty proxy_id so US manual AGY/Copilot lets upstream auto-assign.
  if (hasValue(edit.proxy_id)) payload.proxy_id = edit.proxy_id
  for (const key of accountPayloadKeys) {
    if (key === 'password' && vendor === 'agy') continue
    if (key === 'proxy_id') continue
    if (
      (vendor === 'copilot' || vendor === 'agy') &&
      (key === 'balance' ||
        key === 'payment_method' ||
        key === 'register_device' ||
        key === 'recharge_time' ||
        key === 'warranty_period')
    ) {
      continue
    }
    if (vendor === 'copilot' && key === 'tags') continue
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
  edit.agy_auth_json = null
  if (result.account) edit.account = result.account
  edit.replace_credentials = true
}

/** Apply a manually uploaded or pasted AGY auth_json (RT shorthand or CLI full JSON). */
export function applyAgyAuthJson(
  edit: AccountForm,
  text: string,
): { auth: AgyAuthPayload; mode: 'rt' | 'cli'; email?: string } {
  const parsed = parseAgyAuthJson(text)
  if (
    edit.id &&
    edit.account &&
    parsed.email &&
    parsed.email.toLowerCase() !== String(edit.account).trim().toLowerCase()
  ) {
    throw new Error(t('onboard.agyErrors.emailMismatch'))
  }
  edit.vendor = 'agy'
  delete edit.oauth_session_id
  edit.agy_auth_json = parsed.auth
  if (parsed.email) edit.account = parsed.email
  if (edit.id) edit.replace_credentials = true
  return parsed
}

/** Apply Copilot Device Flow OAuth summary (tokens stay on the server). */
export function applyCopilotOAuthSummary(
  edit: AccountForm,
  result: { oauth_session_id: string; account: string; expected_plan?: string; suggested_plan?: string },
): void {
  edit.vendor = 'copilot'
  edit.oauth_session_id = result.oauth_session_id
  edit.copilot_auth_json = null
  if (result.account && (!edit.id || !hasValue(edit.account))) edit.account = result.account
  const plan = result.suggested_plan || suggestedCopilotPlan(result.expected_plan || '')
  if (plan && (!hasValue(edit.plan) || !String(edit.plan).trim().toLowerCase().startsWith('copilot/'))) {
    edit.plan = plan
  }
  edit.replace_credentials = true
}

/** Apply a manually uploaded or pasted Copilot auth_json object. */
export function applyCopilotAuthJson(edit: AccountForm, text: string): CopilotAuthPayload {
  const parsed = parseCopilotAuthJson(text)
  edit.vendor = 'copilot'
  delete edit.oauth_session_id
  edit.copilot_auth_json = parsed
  if (!hasValue(edit.account)) edit.account = parsed.expected_login
  const plan = suggestedCopilotPlan(parsed.expected_plan)
  if (plan && (!hasValue(edit.plan) || !String(edit.plan).trim().toLowerCase().startsWith('copilot/'))) {
    edit.plan = plan
  }
  if (edit.id) edit.replace_credentials = true
  return parsed
}

/**
 * Credential refresh for an already-linked account: proxy_id always, auth_json
 * only when replacing. Omitting auth_json tells the API to reuse the sealed copy.
 * Optional claude_device_ids overlay lets a no-OAuth retry patch device ids onto
 * the sealed credential.
 */
export function buildReauthorizePayload(edit: AccountForm): {
  auth_json?: CredentialPayload | CopilotAuthPayload | AgyAuthPayload
  proxy_id: string
  claude_device_ids?: string[]
  oauth_session_id?: string
} {
  const proxy_id = String(edit.proxy_id ?? '')
  if (keepsSavedCredential(edit)) {
    if (edit.vendor === 'agy' || edit.vendor === 'copilot') return { proxy_id }
    const ids = parseDeviceIds(edit.claude_device_ids_text)
    return ids.length ? { proxy_id, claude_device_ids: ids } : { proxy_id }
  }
  if (edit.vendor === 'agy') {
    if (edit.oauth_session_id) return { proxy_id, oauth_session_id: edit.oauth_session_id }
    if (edit.agy_auth_json) return { proxy_id, auth_json: edit.agy_auth_json }
    throw new Error(t('onboard.agyAuthorizationRequired'))
  }
  if (edit.vendor === 'copilot') {
    if (edit.oauth_session_id) return { proxy_id, oauth_session_id: edit.oauth_session_id }
    if (edit.copilot_auth_json) return { proxy_id, auth_json: edit.copilot_auth_json }
    throw new Error(t('onboard.copilotAuthorizationRequired'))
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
  const isAgy = edit.vendor === 'agy'
  const isCopilot = edit.vendor === 'copilot'
  if (!isAgy) {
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
  if (!isAgy && !isCopilot) {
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
  const agyRequiresProxy =
    isAgy && (hasValue(edit.oauth_session_id) || registerLocationNeedsCustomProxy(edit.register_location))
  const copilotRequiresProxy =
    isCopilot && (hasValue(edit.oauth_session_id) || registerLocationNeedsCustomProxy(edit.register_location))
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
          : !isAgy && !isCopilot && !hasValue(edit.proxy_id) && hasValue(edit.credential_proxy_url)
            ? t('model.accountForm.checklist.proxyUrlFilled')
            : !agyRequiresProxy && !copilotRequiresProxy && !registerLocationNeedsCustomProxy(edit.register_location)
              ? t('model.accountForm.checklist.proxyOptionalUS')
              : t('model.accountForm.checklist.proxyPick'),
      done: isAgy
        ? hasValue(edit.proxy_id) || !agyRequiresProxy
        : isCopilot
          ? hasValue(edit.proxy_id) || !copilotRequiresProxy
          : saved ||
            hasValue(edit.proxy_id) ||
            hasValue(edit.credential_proxy_url) ||
            !registerLocationNeedsCustomProxy(edit.register_location),
      anchor: fieldAnchors.proxy,
    },
  )
  // Credential fields OAuth normally supplies; listed only while some are
  // missing (a thin paste, or a profile call that failed upstream).
  if (isAgy && !hasAgyCredential(edit)) {
    items.push({
      key: 'credentials',
      label: t('model.accountForm.checklist.credentials'),
      hint: t('onboard.agyAuthorizationRequired'),
      done: false,
      anchor: fieldAnchors.credentials,
    })
  } else if (isCopilot && !hasCopilotCredential(edit)) {
    items.push({
      key: 'credentials',
      label: t('model.accountForm.checklist.credentials'),
      hint: t('onboard.copilotAuthorizationRequired'),
      done: false,
      anchor: fieldAnchors.credentials,
    })
  } else if (!saved && !isAgy && !isCopilot) {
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
