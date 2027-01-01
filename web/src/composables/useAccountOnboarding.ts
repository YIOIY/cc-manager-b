import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { ElMessageBox } from 'element-plus'
import { api, ApiError, errorMessage } from '../api'
import { t } from '../i18n'
import { findPlanAlias, matchCatalogPlan, type Choice } from '../list-model'
import {
  buildOnboardPayload,
  buildReauthorizePayload,
  missingAccountFields,
  keepsSavedCredential,
  hasAgyCredential,
  hasCopilotCredential,
  suggestedCopilotPlan,
  type AccountForm,
  type AccountDateKey,
  type AgyAuthPayload,
  type CopilotAuthPayload,
  applyCredentialJson,
  applyOAuthResult,
  applyAgyOAuthSummary,
  applyCopilotOAuthSummary,
  credentialFields,
  type OAuthResult,
  type OAuthSummary,
  hasValue,
  completionChecklist,
  firstMissingAnchor,
  describeTokenExpiry,
  fieldAnchors,
  accountRequiredFields,
  accountDateErrors,
  parseDeviceIds,
} from '../model/account-form'
import { getCredentialInputs } from '../model/credential-inputs'
import { applyFieldErrors } from '../errors'
import { localizedFieldLabel } from '../errors-i18n'
import { randomId } from '../utils/id'
import type { Account, OnboardResult, ReauthorizeResult, ConnectionOption, ProxyOption } from '../types/api'
import { deliveryState } from '../account-workflow'
import { normalizeAccountTag } from '../model/platform-card'
import { registerLocationNeedsCustomProxy } from '../model/register-location'
import { useSession } from './useSession'

export interface AccountOnboardingProps {
  modelValue: boolean
  account: Account | null
  connectionId?: string
  /** Open credential synchronization for an already-linked account. */
  forceReauth?: boolean
  proxies: ProxyOption[]
  connections: ConnectionOption[]
}
export type AccountOnboardingEmit = {
  (event: 'update:modelValue', value: boolean): void
  (event: 'saved', result: OnboardResult): void
  /** A first-time onboarding was accepted; the dialog stays open for the next account. */
  (event: 'submitted', result: OnboardResult): void
  (event: 'reauthorized', result: ReauthorizeResult): void
  (event: 'proxy-created'): void
}

export function useAccountOnboarding(props: AccountOnboardingProps, emit: AccountOnboardingEmit) {
  const { check, onboardAllowed, onboardBlockedMessage } = useSession()
  const step = ref(1)
  const edit = ref<AccountForm>({})
  const source = ref<'oauth' | 'import' | 'manual' | 'saved' | ''>('')
  const agyMode = ref<'oauth' | 'manual'>('manual')
  const agyGuideOpen = ref(false)
  const copilotMode = ref<'oauth' | 'manual'>('manual')
  const copilotGuideOpen = ref(false)
  const claudeMode = ref<'oauth' | 'manual'>('manual')
  const proxySource = ref<'system' | 'existing' | 'new'>('system')
  // The dedicated reauth flow keeps its one-click default and saved-proxy reuse.
  const systemProxy = computed(() => !props.forceReauth && proxySource.value === 'system')
  function resetCredentialModes() {
    const mode = props.forceReauth ? 'oauth' : 'manual'
    agyMode.value = mode
    copilotMode.value = mode
    claudeMode.value = mode
  }
  const claudeGuideOpen = ref(false)
  const credentialPaste = ref('')
  const notice = ref<unknown>(null)
  const fieldErrors = ref<Record<string, string>>({})
  const oauthBusy = ref(false)
  const proxyBusy = ref(false)
  const proxyDirty = ref(false)
  const proxyPending = ref(false)
  const saving = ref(false)
  const busy = computed(() => saving.value || oauthBusy.value || proxyBusy.value)
  const authorizationStarted = ref(false)
  const oauthGeneration = ref(0)
  // The wizard owns the server lease; moving between panels never releases it.
  const oauthSessionId = ref('')
  function setOAuthSession(id: string) {
    oauthSessionId.value = id
    if (!id && edit.value.vendor === 'copilot' && edit.value.oauth_session_id) {
      delete edit.value.oauth_session_id
      oauthIdentity.value = null
      oauthWarnings.value = []
      source.value = ''
      rotateIdempotencyKey()
    }
  }
  async function releaseOAuthSession() {
    const id = oauthSessionId.value || edit.value.oauth_session_id
    const endpoint =
      edit.value.vendor === 'agy'
        ? '/agy-oauth/sessions/'
        : edit.value.vendor === 'copilot'
          ? '/copilot-oauth/sessions/'
          : '/claude-oauth/sessions/'
    oauthSessionId.value = ''
    delete edit.value.oauth_session_id
    if (id) await api(endpoint + id, { method: 'DELETE' }).catch(() => {})
  }
  function committedOAuthSession() {
    oauthSessionId.value = ''
    delete edit.value.oauth_session_id
  }
  const proxyChanged = ref(false)
  /** Set after a retryable platform push failure while credentials stay in the form. */
  const pushFailed = ref(false)
  const pushBlocked = ref(false)
  const submitRetryAfter = ref(0)
  let submitRetryDeadline = 0
  let submitRetryTimer: ReturnType<typeof setInterval> | undefined
  function clearSubmitWait() {
    if (submitRetryTimer) clearInterval(submitRetryTimer)
    submitRetryTimer = undefined
    submitRetryDeadline = 0
    submitRetryAfter.value = 0
  }
  function updateSubmitWait() {
    submitRetryAfter.value = Math.max(0, Math.ceil((submitRetryDeadline - Date.now()) / 1000))
    if (!submitRetryAfter.value) clearSubmitWait()
  }
  function waitToSubmit(seconds: unknown) {
    const value = Math.ceil(Number(seconds))
    clearSubmitWait()
    submitRetryDeadline = Date.now() + (Number.isFinite(value) && value > 0 ? value : 30) * 1000
    updateSubmitWait()
    submitRetryTimer = setInterval(updateSubmitWait, 1000)
  }
  /** The accepted first-time submission while the success page is shown. */
  const submitted = ref<OnboardResult | null>(null)
  const addedProxies = ref<ProxyOption[]>([])
  // A successful submit occupies its proxy immediately, even before the
  // parent finishes refreshing the lookup list.
  const submittedProxyUses = ref<Record<string, { exclusive: boolean; shared: number }>>({})
  const proxyOptions = computed(() =>
    [...props.proxies, ...addedProxies.value.filter((p) => !props.proxies.some((item) => item.id === p.id))]
      .filter((p) => !submittedProxyUses.value[p.id]?.exclusive)
      .map((p) => ({
        ...p,
        copilot_shared_count: Math.max(p.copilot_shared_count || 0, submittedProxyUses.value[p.id]?.shared || 0),
      })),
  )
  function proxiesForVendor(vendor: string | undefined) {
    return proxyOptions.value.filter((p) => vendor === 'copilot' || !p.copilot_shared_count)
  }
  const availableProxies = computed(() => proxiesForVendor(edit.value.vendor))
  watch(
    () => props.proxies,
    (proxies) => {
      // Once the server has listed a newly created proxy, only its current
      // lookup entry determines availability.
      addedProxies.value = addedProxies.value.filter((p) => !proxies.some((item) => item.id === p.id))
      for (const [id, use] of Object.entries(submittedProxyUses.value)) {
        const current = proxies.find((p) => p.id === id)
        if (!current || (!use.exclusive && (current.copilot_shared_count || 0) >= use.shared)) {
          delete submittedProxyUses.value[id]
          addedProxies.value = addedProxies.value.filter((p) => p.id !== id)
        }
      }
    },
  )
  const savedCredentials = computed(() => keepsSavedCredential(edit.value))
  const connected = computed(() => {
    if (edit.value.vendor === 'agy') {
      // Only edit.oauth_session_id is set after a successful exchange summary.
      // oauthSessionId alone is set when the auth link is created — not enough.
      return hasAgyCredential(edit.value)
    }
    if (edit.value.vendor === 'copilot') {
      return hasCopilotCredential(edit.value)
    }
    if (savedCredentials.value || source.value === 'manual') return true
    return !!(edit.value.access_token && edit.value.refresh_token)
  })
  const connectionReady = computed(() =>
    props.connections.some((c) => c.id === edit.value.platform_connection_id && c.enabled),
  )
  const poolProxyReady = computed(() => availableProxies.value.some((p) => p.id === edit.value.proxy_id && p.enabled))
  const locationNeedsCustomProxy = computed(() => registerLocationNeedsCustomProxy(edit.value.register_location))
  const proxyRequired = computed(() => {
    if (edit.value.vendor === 'agy') {
      if (hasValue(edit.value.oauth_session_id)) return true
      if (agyMode.value === 'oauth' && !edit.value.agy_auth_json && !savedCredentials.value) return true
      return locationNeedsCustomProxy.value
    }
    if (edit.value.vendor === 'copilot') {
      // One-click proxy auth always requires a pool proxy (even for US).
      // Manual auth_json only requires a proxy for non-US regions.
      if (hasValue(edit.value.oauth_session_id)) return true
      if (copilotMode.value === 'oauth' && !edit.value.copilot_auth_json && !savedCredentials.value) return true
      return locationNeedsCustomProxy.value
    }
    // Claude one-click authorization runs through the chosen exit in every region, US included.
    if (claudeMode.value === 'oauth' && !savedCredentials.value) return true
    return locationNeedsCustomProxy.value
  })
  const canReuseCredentialFields = computed(() => linkedReauth.value && !!edit.value.credentials_configured)
  const savedProxyAccountId = computed(() =>
    canReuseCredentialFields.value && !edit.value.proxy_id ? edit.value.id : undefined,
  )
  const proxyReady = computed(() => {
    if (proxyPending.value) return false
    if (poolProxyReady.value) return true
    if (edit.value.vendor === 'agy' || edit.value.vendor === 'copilot') {
      if (proxyRequired.value) return false
      return !edit.value.proxy_id
    }
    if (
      !edit.value.proxy_id &&
      (savedCredentials.value || canReuseCredentialFields.value || !!edit.value.credential_proxy_url)
    ) {
      return true
    }
    // Manual auth.json in the US: custom proxy optional; platform auto-assigns when empty.
    return !proxyRequired.value && !edit.value.proxy_id
  })
  const selectedConnectionName = computed(
    () =>
      props.connections.find((c) => c.id === edit.value.platform_connection_id)?.name ||
      props.connections.find((c) => c.id === edit.value.platform_connection_id)?.base_url ||
      t('onboard.notSelected'),
  )
  const selectedProxyName = computed(() => {
    const p = availableProxies.value.find((p) => p.id === edit.value.proxy_id)
    return p
      ? `${p.name || p.host} · ${p.scheme.toUpperCase()} · ${p.host}:${p.port}`
      : edit.value.proxy_id
        ? t('onboard.proxyUnavailable')
        : edit.value.credential_proxy_url
          ? t('onboard.proxyFromCredential')
          : savedCredentials.value || canReuseCredentialFields.value
            ? t('onboard.proxyFromSaved')
            : systemProxy.value
              ? t('onboard.systemProxy')
              : t('onboard.notSelected')
  })
  const catalogPlans = ref<Choice[]>([])
  const plansLoading = ref(false)
  const plansNotice = ref<unknown>(null)
  let plansRequest = 0
  function currentVendor(): 'claude' | 'agy' | 'copilot' {
    return edit.value.vendor === 'agy' ? 'agy' : edit.value.vendor === 'copilot' ? 'copilot' : 'claude'
  }
  function planMatchesVendor(plan: string, vendor: 'claude' | 'agy' | 'copilot'): boolean {
    const p = plan.trim().toLowerCase()
    if (!p) return false
    if (vendor === 'copilot') return p.startsWith('copilot/')
    if (vendor === 'agy') return p.startsWith('agy/')
    return !p.startsWith('agy/') && !p.startsWith('copilot/')
  }
  async function loadPlans(connectionId: string, clearUnknown = false) {
    const req = ++plansRequest
    plansNotice.value = null
    catalogPlans.value = []
    if (!connectionId) {
      plansLoading.value = false
      return
    }
    plansLoading.value = true
    try {
      const vendor = currentVendor()
      const res = await api<Choice[]>(
        '/platform-connections/' + encodeURIComponent(connectionId) + '/models?vendor=' + vendor,
      )
      if (req !== plansRequest) return
      catalogPlans.value = (Array.isArray(res.data) ? res.data : []).filter((p) => planMatchesVendor(p.value, vendor))
      const current = String(edit.value.plan || '')
      if (current && !planMatchesVendor(current, vendor)) {
        edit.value.plan = ''
      } else if (current && !catalogPlans.value.some((p) => p.value === current)) {
        const matched = matchCatalogPlan(current, catalogPlans.value)
        if (matched) edit.value.plan = matched
        else if (clearUnknown) edit.value.plan = ''
      }
    } catch (err) {
      if (req !== plansRequest) return
      catalogPlans.value = []
      plansNotice.value = err
    } finally {
      if (req === plansRequest) plansLoading.value = false
    }
  }
  // Keep an already-chosen / OAuth plan visible even when the catalog omits it,
  // but never leak a plan belonging to another vendor into this vendor's list.
  const plans = computed(() => {
    const vendor = currentVendor()
    const current = String(edit.value.plan || '')
    const catalog = catalogPlans.value
      .filter((p) => planMatchesVendor(p.value, vendor))
      .map((p) => ({ ...p, label: p.label.includes('.') ? t(p.label) : p.label }))
    if (!current || !planMatchesVendor(current, vendor) || catalog.some((p) => p.value === current)) return catalog
    const alias = findPlanAlias(current)
    return [{ label: alias ? t(alias.label) : current, value: current }, ...catalog]
  })
  const planLabel = computed(() => {
    const raw =
      plans.value.find((p) => p.value === edit.value.plan)?.label ||
      findPlanAlias(String(edit.value.plan || ''))?.label ||
      edit.value.plan ||
      ''
    return raw.includes('.') ? t(raw) : raw
  })
  const sourceLabel = computed(() => {
    const key = source.value || 'pending'
    return t(`onboard.source.${key}`)
  })
  const oauthIdentity = ref<(Omit<OAuthSummary, 'expiry' | 'plan'> & { expired?: string }) | null>(null)
  const now = ref(Date.now())
  const oauthSummary = computed<OAuthSummary | null>(() =>
    oauthIdentity.value
      ? {
          ...oauthIdentity.value,
          plan: planLabel.value || undefined,
          expiry: describeTokenExpiry(oauthIdentity.value.expired, new Date(now.value)),
        }
      : null,
  )
  const oauthWarnings = ref<string[]>([])
  const knownKeys = ref(new Set<string>())
  const knownValues = ref<Record<string, unknown>>({})
  const editKnownFields = ref(false)
  const credentialDetailsOpen = ref(false)
  const deviceImportOpen = ref(false)
  const devicePaste = ref('')
  const flashAnchor = ref('')
  const linkedReauth = computed(
    () => !!props.forceReauth && !!edit.value.id && deliveryState(props.account || {}) === 'linked',
  )
  const linkedConnectionId = computed(
    () =>
      props.account?.platform_links?.find((l) => l.ingestion_state === 'accepted')?.connection_id ||
      props.connectionId ||
      '',
  )
  const linkedConnectionName = computed(() => {
    const id = linkedConnectionId.value
    const row = props.connections.find((c) => c.id === id)
    return (
      row?.name ||
      row?.base_url ||
      props.account?.platform_links?.find((l) => l.connection_id === id)?.connection_name ||
      t('onboard.linkedPlatform')
    )
  })
  const missingFields = computed(() => {
    if (!linkedReauth.value) return missingAccountFields(edit.value)
    // Reauth only needs a fresh credential; profile gaps are irrelevant.
    try {
      buildReauthorizePayload(edit.value)
      return [] as string[]
    } catch (e) {
      return [errorMessage(e, t('onboard.credentialPending'))]
    }
  })
  const checklist = computed(() => {
    const items = completionChecklist(edit.value, {
      connection: selectedConnectionName.value,
      proxy: selectedProxyName.value,
    })
    if (!linkedReauth.value) return items
    return items.filter(
      (i) => i.key === 'connection' || i.key === 'proxy' || i.key === 'device_ids' || i.key === 'credentials',
    )
  })
  const pendingAnchors = computed(() => new Set(checklist.value.filter((i) => !i.done).map((i) => i.anchor)))
  const gapCount = computed(() => pendingAnchors.value.size)
  const visibleCredentialInputs = computed(() =>
    getCredentialInputs().filter(
      (f) => f.key !== 'claude_device_ids_text' && !(f.key === 'credential_proxy_url' && edit.value.proxy_id),
    ),
  )
  const subscriptionDates = [
    { key: 'plan_start_time', label: t('onboard.subscriptionStart'), anchor: fieldAnchors.planStart },
    { key: 'plan_end_time', label: t('onboard.subscriptionEnd'), anchor: fieldAnchors.planEnd },
  ] as const
  const LAST_CONNECTION_KEY = 'cc-manager:last-connection'
  const enabledConnections = computed(() => props.connections.filter((c) => c.enabled))
  let initialForm = ''
  let idempotencyKey = ''

  let clock: ReturnType<typeof setInterval> | undefined
  let flashTimer: ReturnType<typeof setTimeout> | undefined
  let retainedDevices: { email: string; ids: string } | null = null

  /** Rotate the idempotency key when the submission lifecycle definitively
   * changes (new auth round, proxy swap, paste import). Retries within the
   * same epoch reuse the key; payload comparison is intentionally not used
   * because identical edits across epochs must stay distinct attempts. */
  function rotateIdempotencyKey() {
    idempotencyKey = randomId()
  }
  function defaultConnection() {
    if (enabledConnections.value.length === 1) return enabledConnections.value[0]!.id
    let last = ''
    try {
      last = localStorage.getItem(LAST_CONNECTION_KEY) || ''
    } catch {
      /* optional preference */
    }
    return enabledConnections.value.some((c) => c.id === last) ? last : ''
  }
  function remember(key: string, value: string) {
    try {
      localStorage.setItem(key, value)
    } catch {
      /* optional preference */
    }
  }
  function blank(vendor: AccountForm['vendor'] = 'claude'): AccountForm {
    return {
      vendor,
      plan: '',
      register_location: 'US',
      register_time: '',
      plan_start_time: '',
      plan_end_time: '',
      tags: [],
      credential_type: 'claude',
      verification_status: 'not_required',
      platform_connection_id: defaultConnection(),
      proxy_id: '',
    }
  }
  function clearCredential(target: AccountForm) {
    for (const [key] of credentialFields) target[key] = ''
    target.id_token = ''
    target.claude_device_ids_text = ''
    target.agy_auth_json = null
    target.copilot_auth_json = null
    delete target.oauth_session_id
  }
  function showProfile(key: string) {
    return editKnownFields.value || !knownKeys.value.has(key) || !!fieldErrors.value[key]
  }
  function knownSource(key: string) {
    return knownKeys.value.has(key) && knownValues.value[key] === edit.value[key]
      ? sourceLabel.value
      : t('onboard.manualFill')
  }
  function fieldClass(anchor: string) {
    return { 'is-flash': flashAnchor.value === anchor }
  }
  function captureKnown(keys = ['account', 'plan', 'register_time']) {
    knownKeys.value = new Set(keys.filter((k) => hasValue(edit.value[k])))
    knownValues.value = Object.fromEntries([...knownKeys.value].map((key) => [key, edit.value[key]]))
    editKnownFields.value = false
  }
  function resetNotices() {
    notice.value = null
    fieldErrors.value = {}
  }
  function fillFromAgyOAuth(result: {
    oauth_session_id: string
    account: string
    expires_at?: string
    warnings?: string[]
  }) {
    applyAgyOAuthSummary(edit.value, result)
    if (result.oauth_session_id) oauthSessionId.value = result.oauth_session_id
    pushBlocked.value = false
    oauthIdentity.value = { email: result.account || '', expired: result.expires_at }
    now.value = Date.now()
    oauthWarnings.value = [...(result.warnings || [])]
    source.value = 'oauth'
    proxyChanged.value = false
    credentialPaste.value = ''
    captureKnown(result.account ? ['account'] : [])
    resetNotices()
  }
  function fillFromAgyManual(result: { auth: AgyAuthPayload; mode: 'rt' | 'cli'; email?: string }) {
    void releaseOAuthSession()
    rotateIdempotencyKey()
    edit.value.vendor = 'agy'
    edit.value.agy_auth_json = result.auth
    if (result.email) edit.value.account = result.email
    if (edit.value.id) edit.value.replace_credentials = true
    pushBlocked.value = false
    oauthIdentity.value = null
    oauthWarnings.value = []
    source.value = 'import'
    proxyChanged.value = false
    captureKnown(result.email ? ['account'] : [])
    resetNotices()
  }
  function clearAgyManual() {
    edit.value.agy_auth_json = null
    if (source.value === 'import') source.value = ''
    resetNotices()
  }
  function setAgyMode(mode: 'oauth' | 'manual') {
    if (mode === 'oauth' && systemProxy.value) return
    agyMode.value = mode
    delete fieldErrors.value.proxy_id
    resetNotices()
  }
  function fillFromCopilotOAuth(result: {
    oauth_session_id: string
    account: string
    expected_plan: string
    suggested_plan?: string
    warnings?: string[]
  }) {
    applyCopilotOAuthSummary(edit.value, result)
    if (result.oauth_session_id) oauthSessionId.value = result.oauth_session_id
    pushBlocked.value = false
    oauthIdentity.value = { email: result.account || '' }
    now.value = Date.now()
    oauthWarnings.value = [...(result.warnings || [])]
    source.value = 'oauth'
    proxyChanged.value = false
    credentialPaste.value = ''
    captureKnown([])
    resetNotices()
  }
  function fillFromCopilotManual(payload: CopilotAuthPayload) {
    void releaseOAuthSession()
    rotateIdempotencyKey()
    edit.value.vendor = 'copilot'
    edit.value.copilot_auth_json = payload
    if (!hasValue(edit.value.account)) edit.value.account = payload.expected_login
    const suggested = suggestedCopilotPlan(payload.expected_plan)
    if (
      suggested &&
      (!hasValue(edit.value.plan) || !String(edit.value.plan).trim().toLowerCase().startsWith('copilot/'))
    ) {
      edit.value.plan = suggested
    }
    if (edit.value.id) edit.value.replace_credentials = true
    pushBlocked.value = false
    oauthIdentity.value = null
    oauthWarnings.value = []
    source.value = 'import'
    proxyChanged.value = false
    captureKnown([])
    resetNotices()
  }
  function clearCopilotManual() {
    edit.value.copilot_auth_json = null
    if (source.value === 'import') source.value = ''
    resetNotices()
  }
  function setCopilotMode(mode: 'oauth' | 'manual') {
    if (mode === 'oauth' && systemProxy.value) return
    copilotMode.value = mode
    delete fieldErrors.value.proxy_id
    resetNotices()
  }
  function fillFromOAuth(result: OAuthResult) {
    try {
      const fillsPlan = !hasValue(edit.value.plan) && !!result.plan
      applyOAuthResult(edit.value, result)
      const aligned = matchCatalogPlan(String(edit.value.plan || ''), catalogPlans.value)
      if (aligned) edit.value.plan = aligned
      edit.value.vendor = 'claude'
      if (result.oauth_session_id) oauthSessionId.value = result.oauth_session_id
      pushBlocked.value = false
      if (
        retainedDevices &&
        !parseDeviceIds(edit.value.claude_device_ids_text).length &&
        result.auth_json.email?.trim().toLowerCase() === retainedDevices.email
      )
        edit.value.claude_device_ids_text = retainedDevices.ids
      retainedDevices = null
      oauthIdentity.value = {
        email: result.auth_json.email?.trim() || '',
        organization: result.auth_json.organization_name,
        expired: result.auth_json.expired,
      }
      now.value = Date.now()
      oauthWarnings.value = [...result.warnings]
      source.value = 'oauth'
      proxyChanged.value = false
      credentialPaste.value = ''
      captureKnown([
        ...(result.auth_json.email ? ['account'] : []),
        ...(fillsPlan ? ['plan'] : []),
        ...(result.register_time ? ['register_time'] : []),
      ])
      resetNotices()
    } catch (e) {
      // Failed fills keep the pending OAuth session so the user can retry
      // submission or inspect the result without re-authorizing (P0: fail-open).
      notice.value = e
      if (result.oauth_session_id) oauthSessionId.value = result.oauth_session_id
    }
  }
  function onAuthorizationStarted() {
    authorizationStarted.value = true
    rotateIdempotencyKey()
    if (source.value === 'oauth') {
      if (edit.value.claude_device_ids_text)
        retainedDevices = {
          email: String(edit.value.account || '')
            .trim()
            .toLowerCase(),
          ids: edit.value.claude_device_ids_text,
        }
      clearCredential(edit.value)
      oauthIdentity.value = null
      source.value = ''
    }
  }
  function proxyCreated(proxy: ProxyOption) {
    addedProxies.value.push(proxy)
    emit('proxy-created')
  }
  /** A PATCH rebind is in flight; a second selection must wait for it. Kept
   * apart from proxyBusy, which the picker also raises while it saves a new
   * pool entry — right before it reports that entry as the selection. */
  let rebinding = false
  async function changeProxy(id: string) {
    if (id === (edit.value.proxy_id || '') || rebinding) return
    if (edit.value.id) {
      // An existing account is bound to its exit on the server: the OAuth
      // start refuses any other proxy (PROXY_BINDING_CHANGED) and the worker
      // refuses a credential whose proxy differs from the binding. The bound
      // exit changes only through the explicit PATCH, which in turn requires
      // the account to be free of a pending authorization, so release the
      // session first. The picker is controlled by edit.proxy_id, so a failed
      // rebind simply leaves the previous selection in place.
      rebinding = true
      proxyBusy.value = true
      try {
        await releaseOAuthSession()
        const { data } = await api<{ version: number }>('/accounts/' + edit.value.id, {
          method: 'PATCH',
          body: JSON.stringify({ proxy_id: id, expected_version: edit.value.version }),
        })
        edit.value.version = data.version
        fieldErrors.value = { ...fieldErrors.value }
        delete fieldErrors.value.proxy_id
      } catch (e) {
        notice.value = e
        fieldErrors.value.proxy_id = errorMessage(e, t('onboard.proxyRebindFailed'))
        return
      } finally {
        rebinding = false
        proxyBusy.value = false
      }
    }
    const keepSaved = linkedReauth.value && keepsSavedCredential(edit.value)
    const wasConnected = connected.value
    if (edit.value.claude_device_ids_text)
      retainedDevices = {
        email: String(edit.value.account || '')
          .trim()
          .toLowerCase(),
        ids: edit.value.claude_device_ids_text,
      }
    rotateIdempotencyKey()
    edit.value.proxy_id = id
    if (id) proxySource.value = 'existing'
    if (keepSaved) {
      // Changing the exit requires a fresh authorization, including saved-token sync.
      replaceSavedCredential()
      proxyChanged.value = true
      resetNotices()
      return
    }
    const hasManualVendorAuth =
      (edit.value.vendor === 'copilot' && !!edit.value.copilot_auth_json) ||
      (edit.value.vendor === 'agy' && !!edit.value.agy_auth_json)
    if (wasConnected && source.value !== 'manual' && !hasManualVendorAuth) {
      clearCredential(edit.value)
      if (edit.value.id) edit.value.replace_credentials = true
      source.value = ''
      oauthIdentity.value = null
      proxyChanged.value = true
    } else if (authorizationStarted.value && !hasManualVendorAuth) {
      proxyChanged.value = true
    }
    // Keep the mounted panel and pending link until explicit replacement.
    oauthBusy.value = false
    resetNotices()
  }
  async function changeProxySource(next: 'system' | 'existing' | 'new') {
    if (next === proxySource.value || rebinding) return
    if (next === 'system' && locationNeedsCustomProxy.value) return
    if (edit.value.proxy_id) {
      await changeProxy('')
      if (edit.value.proxy_id) return
    }
    proxySource.value = next
    if (!systemProxy.value) return
    const wasOAuth = agyMode.value === 'oauth' || copilotMode.value === 'oauth' || claudeMode.value === 'oauth'
    if (!wasOAuth) return
    if (oauthSessionId.value || edit.value.oauth_session_id || source.value === 'oauth') {
      await releaseOAuthSession()
      rotateIdempotencyKey()
      if (source.value === 'oauth') {
        clearCredential(edit.value)
        source.value = ''
        oauthIdentity.value = null
        oauthWarnings.value = []
      }
    }
    resetCredentialModes()
    authorizationStarted.value = false
    proxyChanged.value = false
    oauthGeneration.value++
    resetNotices()
  }
  function replaceSavedCredential() {
    edit.value.replace_credentials = true
    source.value = ''
    oauthIdentity.value = null
    clearCredential(edit.value)
  }
  /** User-initiated reauth: clear saved/form credentials and return to step 1. */
  async function startReauthorize() {
    await releaseOAuthSession()
    rotateIdempotencyKey()
    pushBlocked.value = false
    if (linkedReauth.value && edit.value.claude_device_ids_text) {
      retainedDevices = {
        email: String(edit.value.account || '')
          .trim()
          .toLowerCase(),
        ids: edit.value.claude_device_ids_text,
      }
    }
    replaceSavedCredential()
    pushFailed.value = false
    step.value = 1
    oauthGeneration.value++
    authorizationStarted.value = false
    proxyChanged.value = false
    credentialPaste.value = ''
    oauthWarnings.value = []
    resetNotices()
    scrollTop()
  }
  async function changeAccount() {
    if (busy.value || edit.value.id) return
    try {
      await ElMessageBox.confirm(t('onboard.confirmChangeAccount.message'), t('onboard.confirmChangeAccount.title'), {
        confirmButtonText: t('onboard.confirmChangeAccount.confirm'),
        cancelButtonText: t('onboard.confirmChangeAccount.cancel'),
        type: 'warning',
      })
    } catch {
      return
    }
    await releaseOAuthSession()
    const { proxy_id, platform_connection_id } = edit.value
    edit.value = { ...blank(), proxy_id, platform_connection_id }
    source.value = ''
    oauthIdentity.value = null
    oauthWarnings.value = []
    knownKeys.value = new Set()
    retainedDevices = null
    credentialPaste.value = ''
    oauthGeneration.value++
    authorizationStarted.value = false
    resetNotices()
  }
  async function fillFromPaste() {
    if (edit.value.vendor === 'agy' || edit.value.vendor === 'copilot') return
    try {
      let value: unknown = JSON.parse(credentialPaste.value)
      if (Array.isArray(value)) value = value[0]
      if (!value || typeof value !== 'object') throw new Error(t('onboard.errors.pasteJsonObject'))
      const record = value as Record<string, unknown>
      const auth =
        typeof record.auth_json === 'string'
          ? (JSON.parse(record.auth_json) as Record<string, unknown>)
          : ((record.auth_json || record) as Record<string, unknown>)
      if (!auth || typeof auth !== 'object' || Array.isArray(auth))
        throw new Error(t('onboard.errors.credMustBeObject'))
      const authEmail = String(auth.email || '').trim()
      const recordEmail = String(record.account || '').trim()
      if (authEmail && recordEmail && authEmail.toLowerCase() !== recordEmail.toLowerCase())
        throw new Error(t('onboard.errors.emailMismatch'))
      const email = authEmail || recordEmail
      if (!email && edit.value.account) throw new Error(t('onboard.errors.importMissingEmail'))
      if (edit.value.id && email && email.toLowerCase() !== edit.value.account?.toLowerCase())
        throw new Error(t('onboard.errors.importWrongAccount'))
      const different = email && edit.value.account && email.toLowerCase() !== edit.value.account.toLowerCase()
      const next: AccountForm = different
        ? { ...blank(), proxy_id: edit.value.proxy_id, platform_connection_id: edit.value.platform_connection_id }
        : { ...edit.value }
      clearCredential(next)
      if (email) next.account = email
      applyCredentialJson(next, JSON.stringify({ ...record, auth_json: auth }))
      for (const key of ['plan', 'register_time', 'plan_start_time', 'plan_end_time', 'password'] as const)
        if (typeof record[key] === 'string') next[key] = record[key]
      if (next.id) next.replace_credentials = true
      await releaseOAuthSession()
      rotateIdempotencyKey()
      edit.value = next
      source.value = 'import'
      oauthIdentity.value = null
      oauthWarnings.value = []
      credentialPaste.value = ''
      retainedDevices = null
      proxyChanged.value = false
      oauthGeneration.value++
      captureKnown([...(email ? ['account'] : []), ...['plan', 'register_time'].filter((key) => hasValue(record[key]))])
      resetNotices()
    } catch (e) {
      notice.value = e instanceof SyntaxError ? new Error(t('onboard.errors.invalidJson')) : e
    }
  }
  function importDevices() {
    try {
      const data = JSON.parse(devicePaste.value)
      const raw = (data.auth_json || data).claude_device_ids
      const ids = Array.isArray(raw)
        ? raw
            .map(String)
            .map((v) => v.trim())
            .filter(Boolean)
        : parseDeviceIds(raw)
      if (!ids.length) throw new Error(t('onboard.errors.noDeviceIds'))
      edit.value.claude_device_ids_text = ids.join('\n')
      devicePaste.value = ''
      deviceImportOpen.value = false
    } catch (e) {
      notice.value = e instanceof SyntaxError ? new Error(t('onboard.errors.invalidDeviceJson')) : e
    }
  }
  /** Claude credentials share one set of fields, so switching tabs drops the other tab's result. */
  async function setClaudeMode(mode: 'oauth' | 'manual') {
    if (claudeMode.value === mode || busy.value) return
    if (mode === 'oauth' && systemProxy.value) return
    if (source.value === 'oauth' || source.value === 'import' || oauthSessionId.value) {
      await releaseOAuthSession()
      rotateIdempotencyKey()
      clearCredential(edit.value)
      source.value = ''
      oauthIdentity.value = null
      oauthWarnings.value = []
    }
    claudeMode.value = mode
    credentialPaste.value = ''
    authorizationStarted.value = false
    proxyChanged.value = false
    oauthGeneration.value++
    delete fieldErrors.value.proxy_id
    resetNotices()
  }
  function clearClaudeManual() {
    rotateIdempotencyKey()
    clearCredential(edit.value)
    if (source.value === 'import') source.value = ''
    oauthIdentity.value = null
    credentialPaste.value = ''
    resetNotices()
  }
  function isReauthCredentialAnchor(anchor: string) {
    return (
      anchor === fieldAnchors.deviceIds || anchor === fieldAnchors.credentials || anchor.startsWith('credential-field-')
    )
  }
  async function jumpTo(anchor: string) {
    if (
      [fieldAnchors.proxy, fieldAnchors.connection].includes(anchor as typeof fieldAnchors.proxy) ||
      ((edit.value.vendor === 'agy' || edit.value.vendor === 'copilot') && isReauthCredentialAnchor(anchor))
    ) {
      step.value = 1
    } else if (linkedReauth.value) {
      // Saved-credential retry keeps devices on step 1; replace-credential path uses step 2.
      step.value = savedCredentials.value ? 1 : isReauthCredentialAnchor(anchor) ? 2 : 1
      if (anchor === fieldAnchors.credentials || anchor.startsWith('credential-field-'))
        credentialDetailsOpen.value = true
    } else {
      step.value = 2
      if (anchor === fieldAnchors.credentials || anchor.startsWith('credential-field-'))
        credentialDetailsOpen.value = true
      if (
        [fieldAnchors.account, fieldAnchors.plan, fieldAnchors.registerTime].includes(
          anchor as typeof fieldAnchors.account,
        )
      )
        editKnownFields.value = true
    }
    await nextTick()
    const el = document.getElementById(anchor)
    el?.scrollIntoView?.({ behavior: 'smooth', block: 'center' })
    el?.querySelector<HTMLElement>('input,textarea')?.focus({ preventScroll: true })
    flashAnchor.value = anchor
    if (flashTimer) clearTimeout(flashTimer)
    flashTimer = setTimeout(() => (flashAnchor.value = ''), 1200)
  }
  function scrollTop() {
    void nextTick(() => document.querySelector('.account-wizard .el-dialog__body')?.scrollTo?.({ top: 0 }))
  }
  function goBack() {
    if (busy.value) return
    // Replacing credentials: review → step 2 so device/credential fields stay editable.
    // Saved-credential sync has no step-2 form; review → step 1.
    if (linkedReauth.value && step.value === 3) {
      step.value = savedCredentials.value || edit.value.vendor === 'agy' || edit.value.vendor === 'copilot' ? 1 : 2
    } else step.value = Math.max(1, step.value - 1)
    notice.value = null
    scrollTop()
  }
  function backToConnection() {
    step.value = 1
    scrollTop()
  }
  function checkConnectionAndProxy() {
    if (!connectionReady.value) {
      fieldErrors.value.platform_connection_id = t('onboard.errors.selectPlatform')
      void jumpTo(fieldAnchors.connection)
      return false
    }
    // Reauth only refreshes credentials; region is not editable or required there.
    if (!linkedReauth.value && !edit.value.register_location) {
      fieldErrors.value.register_location = t('onboard.errors.selectRegion')
      void jumpTo(fieldAnchors.registerLocation)
      return false
    }
    if (!proxyReady.value) {
      fieldErrors.value.proxy_id = proxyRequired.value
        ? t('onboard.oauthBlocker.selectProxy')
        : t('onboard.errors.selectProxy')
      void jumpTo(fieldAnchors.proxy)
      return false
    }
    return true
  }
  async function validateReauth() {
    try {
      buildReauthorizePayload(edit.value)
      return true
    } catch (e) {
      notice.value = e
      const message = errorMessage(e)
      if (message.includes('claude_device') || message.includes(localizedFieldLabel('claude_device_ids'))) {
        fieldErrors.value.claude_device_ids_text = message
        await jumpTo(fieldAnchors.deviceIds)
      } else {
        credentialDetailsOpen.value = true
        await jumpTo(fieldAnchors.credentials)
      }
      return false
    }
  }
  const dateFieldAnchors: Record<AccountDateKey, string> = {
    register_time: fieldAnchors.registerTime,
    plan_start_time: fieldAnchors.planStart,
    plan_end_time: fieldAnchors.planEnd,
  }

  async function validateDetails() {
    if (linkedReauth.value) return validateReauth()
    const dateErrors = accountDateErrors(edit.value)
    for (const [key, label] of accountRequiredFields) {
      if (key === 'register_time' || key === 'plan_start_time' || key === 'plan_end_time') continue
      if (
        !hasValue(edit.value[key]) &&
        !(key === 'password' && (edit.value.password_configured || edit.value.vendor === 'agy'))
      )
        fieldErrors.value[key] = t('onboard.errors.fillField', { label })
    }
    Object.assign(fieldErrors.value, dateErrors)
    if (gapCount.value || Object.keys(dateErrors).length) {
      const firstDate = (['register_time', 'plan_start_time', 'plan_end_time'] as const).find((key) => dateErrors[key])
      notice.value = new Error(
        gapCount.value ? t('onboard.errors.gapsRemaining', { n: gapCount.value }) : dateErrors[firstDate!]!,
      )
      await jumpTo(
        (firstDate && dateFieldAnchors[firstDate]) || firstMissingAnchor(edit.value) || fieldAnchors.credentials,
      )
      return false
    }
    try {
      buildOnboardPayload(edit.value)
      return true
    } catch (e) {
      notice.value = e
      const message = errorMessage(e)
      const orderErrors = accountDateErrors(edit.value, { requirePresent: false })
      const orderKey = (['register_time', 'plan_start_time', 'plan_end_time'] as const).find((key) => orderErrors[key])
      if (orderKey) {
        Object.assign(fieldErrors.value, orderErrors)
        await jumpTo(dateFieldAnchors[orderKey])
      } else if (message.includes('claude_device') || message.includes(localizedFieldLabel('claude_device_ids'))) {
        fieldErrors.value.claude_device_ids_text = message
        await jumpTo(fieldAnchors.deviceIds)
      } else {
        credentialDetailsOpen.value = true
        await jumpTo(fieldAnchors.credentials)
      }
      return false
    }
  }
  async function advance() {
    if (busy.value) return
    resetNotices()
    if (!checkConnectionAndProxy()) return
    if (step.value === 1) {
      if (!connected.value) {
        notice.value = new Error(
          t(
            edit.value.vendor === 'agy'
              ? 'onboard.agyAuthorizationRequired'
              : edit.value.vendor === 'copilot'
                ? 'onboard.copilotAuthorizationRequired'
                : 'onboard.errors.authorizeFirst',
          ),
        )
        return
      }
      if (linkedReauth.value) {
        // Profile fields are not part of reauth; credentials live on step 1,
        // device ids on step 2. Skip straight to review only when both are ready.
        if (await validateReauth()) step.value = 3
        else if (
          edit.value.vendor !== 'agy' &&
          edit.value.vendor !== 'copilot' &&
          connected.value &&
          !parseDeviceIds(edit.value.claude_device_ids_text).length
        )
          step.value = 2
      } else {
        step.value = 2
        if (
          edit.value.vendor !== 'agy' &&
          edit.value.vendor !== 'copilot' &&
          !missingFields.value.length &&
          (await validateDetails())
        )
          step.value = 3
      }
    } else if (await validateDetails()) step.value = 3
    scrollTop()
  }
  const accountFieldMap: Record<string, string> = Object.fromEntries([
    ...credentialFields.map(([key, field]) => ['auth_json.' + field, key]),
    ['auth_json.id_token', 'id_token'],
    ['auth_json.claude_device_ids', 'claude_device_ids_text'],
    ['auth_json', 'credentialPaste'],
  ])
  function anchorForKey(key: string) {
    const map: Record<string, string> = {
      account: fieldAnchors.account,
      password: fieldAnchors.password,
      plan: fieldAnchors.plan,
      register_time: fieldAnchors.registerTime,
      plan_start_time: fieldAnchors.planStart,
      plan_end_time: fieldAnchors.planEnd,
      platform_connection_id: fieldAnchors.connection,
      proxy_id: fieldAnchors.proxy,
      claude_device_ids_text: fieldAnchors.deviceIds,
    }
    return map[key] || fieldAnchors.credentials
  }
  async function save() {
    updateSubmitWait()
    if (busy.value || step.value !== 3 || pushBlocked.value || submitRetryAfter.value > 0) return
    saving.value = true
    try {
      resetNotices()
      if (!checkConnectionAndProxy() || !(await validateDetails())) return
      if (linkedReauth.value) {
        const payload = buildReauthorizePayload(edit.value)
        const body: Record<string, unknown> = {
          proxy_id: payload.proxy_id,
          // A proxy rebind in this dialog already bumped the version; use the
          // one the form tracks rather than the snapshot the dialog opened with.
          expected_version: edit.value.version ?? props.account?.version,
        }
        if (payload.auth_json) body.auth_json = payload.auth_json
        if (payload.oauth_session_id) body.oauth_session_id = payload.oauth_session_id
        if (payload.claude_device_ids?.length) body.claude_device_ids = payload.claude_device_ids
        const result = await api<ReauthorizeResult>('/accounts/' + edit.value.id + '/reauthorize', {
          method: 'POST',
          body: JSON.stringify(body),
        })
        pushFailed.value = false
        committedOAuthSession()
        edit.value = {}
        credentialPaste.value = ''
        emit('update:modelValue', false)
        emit('reauthorized', result.data)
        return
      }
      try {
        await check()
      } catch {
        /* API still enforces */
      }
      if (!onboardAllowed()) {
        notice.value = new Error(onboardBlockedMessage())
        return
      }
      const payload = buildOnboardPayload(edit.value)
      const serialized = JSON.stringify(payload)
      const sharedBeforeSubmit = proxyOptions.value.find((p) => p.id === edit.value.proxy_id)?.copilot_shared_count || 0
      const result = await api<OnboardResult>(
        edit.value.id ? '/accounts/' + edit.value.id + '/onboard' : '/accounts/onboard',
        { method: 'POST', headers: { 'Idempotency-Key': idempotencyKey }, body: serialized },
      )
      committedOAuthSession()
      remember(LAST_CONNECTION_KEY, String(edit.value.platform_connection_id || ''))
      credentialPaste.value = ''
      if (edit.value.id) {
        edit.value = {}
        emit('update:modelValue', false)
        emit('saved', result.data)
        return
      }
      // First-time onboarding usually comes in batches: stay open, keep the
      // platform and offer the next account. Only Copilot can reuse the exit.
      const proxyID = edit.value.proxy_id
      if (proxyID) {
        submittedProxyUses.value[proxyID] = {
          exclusive: edit.value.vendor !== 'copilot',
          shared: edit.value.vendor === 'copilot' ? sharedBeforeSubmit + 1 : 0,
        }
      }
      submitted.value = result.data
      authorizationStarted.value = false
      proxyDirty.value = false
      initialForm = JSON.stringify(edit.value)
      emit('submitted', result.data)
    } catch (e) {
      notice.value = e
      if (
        (edit.value.vendor === 'agy' || edit.value.vendor === 'copilot') &&
        e instanceof ApiError &&
        e.code === 'OAUTH_SESSION_EXPIRED'
      ) {
        await startReauthorize()
        notice.value = e
        return
      }
      if (e instanceof ApiError && e.action === 'wait') {
        waitToSubmit(e.details.retry_after_seconds)
        pushFailed.value = false
        return
      }
      if (e instanceof ApiError && (e.action === 'check_platform' || e.code === 'SUBMIT_OUTCOME_UNKNOWN')) {
        pushBlocked.value = true
        pushFailed.value = false
        return
      }
      if (e instanceof ApiError && e.fields.length) {
        fieldErrors.value = applyFieldErrors(e.fields, accountFieldMap)
        const keys = Object.keys(fieldErrors.value)
        // Onboarding may force re-entry of a rejected saved credential; linked
        // reauth keeps the saved marker so re-authorization stays optional.
        if (
          !linkedReauth.value &&
          savedCredentials.value &&
          e.fields.some((field) => field.field === 'auth_json' || field.field.startsWith('auth_json.'))
        ) {
          replaceSavedCredential()
          oauthGeneration.value++
          step.value = 1
          scrollTop()
          return
        }
        pushFailed.value = false
        // Saved-credential retry: device gaps overlay without Claude OAuth.
        // Other sealed-field errors keep the marker; user may retry or re-auth.
        if (
          linkedReauth.value &&
          savedCredentials.value &&
          e.fields.some((field) => field.field === 'auth_json' || field.field.startsWith('auth_json.'))
        ) {
          const deviceError = e.fields.some(
            (field) => field.field === 'auth_json.claude_device_ids' || field.field.includes('claude_device_ids'),
          )
          if (deviceError) {
            fieldErrors.value.claude_device_ids_text =
              e.fields.find((field) => field.field.includes('claude_device_ids'))?.message ||
              t('onboard.errors.fillDevices')
            step.value = 1
            await jumpTo(fieldAnchors.deviceIds)
            return
          }
          const expiredError = e.fields.find((field) => field.field === 'auth_json.expired')
          if (expiredError) {
            fieldErrors.value.expired = expiredError.message || t('onboard.errors.tokenExpired')
            step.value = 1
            scrollTop()
            return
          }
          scrollTop()
          return
        }
        if (keys.some((k) => getCredentialInputs().some((f) => f.key === k))) credentialDetailsOpen.value = true
        await jumpTo(anchorForKey(keys[0]!))
        return
      }
      if (
        e instanceof ApiError &&
        (e.details?.platform_updated === true || e.code === 'STORAGE_UNAVAILABLE') &&
        linkedReauth.value
      ) {
        // Platform accepted the push but local persist failed — require
        // reconciliation. Checked before the generic 409 branch because a
        // local version conflict after the push also arrives as 409.
        pushBlocked.value = true
        pushFailed.value = false
        return
      }
      if (e instanceof ApiError && e.status === 409) {
        pushFailed.value = false
        return
      }
      if (
        e instanceof ApiError &&
        (e.action === 'retry' ||
          ((e.code === 'NETWORK' || e.code === 'TIMEOUT') && (!!edit.value.oauth_session_id || !linkedReauth.value)))
      ) {
        pushFailed.value = true
        step.value = 3
        return
      }
      // Tiered triage: transport/outcome-unknown needs reconciliation;
      // known HTTP errors (including unclassified 4xx) retry the same payload.
      // Unknown 4xx is intentionally optimistic here: the next attempt re-runs
      // server-side validation and gives a concrete code instead of dead-ending.
      pushFailed.value = false
      const tierBlocked =
        !(e instanceof ApiError) || e.status === 0 || e.code === 'SUBMIT_OUTCOME_UNKNOWN' || e.status >= 500
      if (tierBlocked) pushBlocked.value = true
    } finally {
      saving.value = false
    }
  }
  async function confirmDiscard() {
    if (busy.value) return false
    if (
      JSON.stringify(edit.value) === initialForm &&
      !credentialPaste.value &&
      !proxyDirty.value &&
      !authorizationStarted.value
    )
      return true
    try {
      await ElMessageBox.confirm(
        linkedReauth.value ? t('onboard.confirmExit.reauthMessage') : t('onboard.confirmExit.draftMessage'),
        linkedReauth.value ? t('onboard.confirmExit.reauthTitle') : t('onboard.confirmExit.draftTitle'),
        {
          confirmButtonText: t('onboard.confirmExit.confirm'),
          cancelButtonText: t('onboard.confirmExit.cancel'),
          type: 'warning',
        },
      )
      await releaseOAuthSession()
      return true
    } catch {
      return false
    }
  }
  function finish() {
    const result = submitted.value
    submitted.value = null
    edit.value = {}
    emit('update:modelValue', false)
    if (result) emit('saved', result)
  }
  function addAnother() {
    const { proxy_id, platform_connection_id, vendor } = edit.value
    const keepProxy = proxiesForVendor(vendor).some((p) => p.id === proxy_id && p.enabled)
    edit.value = { ...blank(vendor), proxy_id: keepProxy ? proxy_id : '', platform_connection_id }
    submitted.value = null
    source.value = ''
    oauthIdentity.value = null
    oauthWarnings.value = []
    knownKeys.value = new Set()
    retainedDevices = null
    credentialPaste.value = ''
    credentialDetailsOpen.value = false
    editKnownFields.value = false
    oauthGeneration.value++
    authorizationStarted.value = false
    proxyChanged.value = false
    pushFailed.value = false
    step.value = 1
    resetNotices()
    initialForm = JSON.stringify(edit.value)
    idempotencyKey = randomId()
    scrollTop()
  }
  async function requestClose() {
    if (submitted.value) return finish()
    if (await confirmDiscard()) emit('update:modelValue', false)
  }
  async function beforeClose(done: () => void) {
    if (submitted.value) {
      finish()
      return
    }
    if (await confirmDiscard()) done()
  }
  /** Why 「登录 Claude」 is disabled right now, with the field that fixes it. */
  const oauthBlocker = computed(() => {
    if (
      savedCredentials.value ||
      (edit.value.vendor !== 'agy' &&
        edit.value.vendor !== 'copilot' &&
        (claudeMode.value === 'manual' || source.value === 'import' || source.value === 'manual'))
    )
      return null
    if (!connectionReady.value)
      return { text: t('onboard.oauthBlocker.selectPlatform'), anchor: fieldAnchors.connection }
    // Onboard only: reauth keeps the existing region and does not require it here.
    if (!linkedReauth.value && !edit.value.register_location)
      return { text: t('onboard.oauthBlocker.selectRegion'), anchor: fieldAnchors.registerLocation }
    if (proxyPending.value) return { text: t('onboard.oauthBlocker.proxyPending'), anchor: fieldAnchors.proxy }
    if (edit.value.vendor === 'agy' || edit.value.vendor === 'copilot') {
      if (proxyRequired.value && !poolProxyReady.value) {
        return {
          text: t('onboard.oauthBlocker.selectProxy'),
          anchor: fieldAnchors.proxy,
        }
      }
      return null
    }
    // US may proceed without a pool proxy; non-US must pick one (or reuse saved binding).
    if (proxyRequired.value && !poolProxyReady.value && !savedProxyAccountId.value)
      return {
        text: t('onboard.oauthBlocker.selectProxy'),
        anchor: fieldAnchors.proxy,
      }
    return null
  })
  function stopTimers() {
    clearSubmitWait()
    if (clock) clearInterval(clock)
    if (flashTimer) clearTimeout(flashTimer)
    clock = undefined
    flashTimer = undefined
  }
  watch(
    () => props.modelValue,
    (open) => {
      if (!open) void releaseOAuthSession()
      stopTimers()
      step.value = 1
      oauthIdentity.value = null
      oauthWarnings.value = []
      source.value = ''
      resetCredentialModes()
      agyGuideOpen.value = false
      copilotGuideOpen.value = false
      claudeGuideOpen.value = false
      oauthBusy.value = false
      proxyBusy.value = false
      proxyDirty.value = false
      proxyPending.value = false
      credentialPaste.value = ''
      credentialDetailsOpen.value = false
      editKnownFields.value = false
      deviceImportOpen.value = false
      devicePaste.value = ''
      knownKeys.value = new Set()
      authorizationStarted.value = false
      proxyChanged.value = false
      pushFailed.value = false
      pushBlocked.value = false
      submitted.value = null
      addedProxies.value = []
      submittedProxyUses.value = {}
      retainedDevices = null
      resetNotices()
      catalogPlans.value = []
      plansNotice.value = null
      oauthGeneration.value++
      if (!open) {
        edit.value = {}
        return
      }
      const row = props.account
      edit.value = row
        ? {
            ...row,
            balance: row.balance === undefined || row.balance === '' ? undefined : Number(row.balance),
            tags: [...new Set((row.tags || []).map(normalizeAccountTag))],
            credential_type: 'claude',
            register_location: row.register_location || (props.forceReauth ? row.register_location : 'US'),
            platform_connection_id: props.connectionId || row.submission_job?.connection_id || defaultConnection(),
          }
        : blank()
      proxySource.value =
        edit.value.proxy_id || props.forceReauth || locationNeedsCustomProxy.value ? 'existing' : 'system'
      if (keepsSavedCredential(edit.value)) {
        source.value = 'saved'
        captureKnown()
      }
      if (props.forceReauth && edit.value.id) {
        // Keep sealed credentials by default; user may startReauthorize().
        const bound = linkedConnectionId.value
        if (bound) edit.value.platform_connection_id = bound
        if (!keepsSavedCredential(edit.value)) {
          replaceSavedCredential()
          source.value = ''
        }
      }
      initialForm = JSON.stringify(edit.value)
      idempotencyKey = randomId()
      now.value = Date.now()
      clock = setInterval(() => (now.value = Date.now()), 60000)
    },
    { immediate: true },
  )
  watch(
    () => [props.modelValue, step.value, edit.value.platform_connection_id, edit.value.vendor] as const,
    ([open, currentStep, connectionId], previous) => {
      if (!open || currentStep < 2) return
      const wasOpen = previous?.[0]
      const prevStep = previous?.[1] ?? 0
      const prevConn = previous?.[2]
      const prevVendor = previous?.[3]
      const enteredProfile = !wasOpen || prevStep < 2
      const connectionChanged = previous != null && connectionId !== prevConn
      const vendorChanged = previous != null && edit.value.vendor !== prevVendor
      if (!enteredProfile && !connectionChanged && !vendorChanged) return
      void loadPlans(String(connectionId || ''), connectionChanged || vendorChanged)
    },
  )
  watch(locationNeedsCustomProxy, (needsCustom) => {
    if (needsCustom && proxySource.value === 'system') proxySource.value = 'existing'
  })
  watch(
    () => edit.value.account,
    (account, previous) => {
      if (source.value === 'oauth' && oauthIdentity.value?.email) return
      if (!hasValue(edit.value.credential_email) || edit.value.credential_email === previous)
        edit.value.credential_email = account
    },
  )
  watch(
    () => edit.value.vendor,
    (vendor, previous) => {
      if (!previous || vendor === previous || edit.value.id) return
      if (edit.value.proxy_id && !poolProxyReady.value) edit.value.proxy_id = ''
      resetCredentialModes()
      edit.value.agy_auth_json = null
      edit.value.copilot_auth_json = null
      edit.value.plan = ''
      catalogPlans.value = []
      if (vendor === 'copilot' || vendor === 'agy') {
        edit.value.balance = undefined
        edit.value.payment_method = ''
        edit.value.register_device = ''
        edit.value.recharge_time = ''
        edit.value.warranty_period = ''
        if (vendor === 'copilot') edit.value.tags = []
      }
      source.value = ''
      oauthIdentity.value = null
      oauthWarnings.value = []
      delete fieldErrors.value.proxy_id
      resetNotices()
    },
  )
  watch(
    () => ({ ...edit.value }),
    (current, previous) => {
      for (const key of Object.keys(fieldErrors.value))
        if (current[key] !== previous[key]) delete fieldErrors.value[key]
    },
  )
  onBeforeUnmount(() => {
    void releaseOAuthSession()
    stopTimers()
    edit.value = {}
    retainedDevices = null
  })
  const stepLabels = computed(() => {
    if (!linkedReauth.value) return [t('onboard.step.connect'), t('onboard.step.profile'), t('onboard.step.review')]
    if (savedCredentials.value) return [t('onboard.step.syncCred'), t('onboard.step.confirmUpdate')]
    if (edit.value.vendor === 'agy' || edit.value.vendor === 'copilot')
      return [t('onboard.step.reauth'), t('onboard.step.confirmUpdate')]
    return [t('onboard.step.reauth'), t('onboard.step.devices'), t('onboard.step.confirmUpdate')]
  })
  const displayStep = computed(() => {
    if (submitted.value) return stepLabels.value.length + 1
    if (!linkedReauth.value) return step.value
    if (stepLabels.value.length === 2) return step.value >= 3 ? 2 : 1
    return step.value
  })
  const submitLabel = computed(() => {
    if (saving.value) return linkedReauth.value ? t('onboard.submit.syncing') : t('onboard.submit.saving')
    if (pushBlocked.value) return t('onboard.submit.verifyPlatform')
    if (submitRetryAfter.value > 0) return t('onboard.submit.retryIn', { n: submitRetryAfter.value })
    if (linkedReauth.value) {
      if (pushFailed.value) return t('onboard.submit.retrySync')
      if (savedCredentials.value) return t('onboard.submit.syncToPlatform')
      return t('onboard.submit.confirmUpdate')
    }
    return pushFailed.value ? t('onboard.submit.retrySubmit') : t('onboard.submit.confirmOnboard')
  })
  return {
    stepLabels,
    submitted,
    oauthBlocker,
    finish,
    addAnother,
    step,
    displayStep,
    linkedReauth,
    linkedConnectionName,
    edit,
    source,
    agyMode,
    agyGuideOpen,
    copilotMode,
    copilotGuideOpen,
    claudeMode,
    claudeGuideOpen,
    credentialPaste,
    notice,
    fieldErrors,
    oauthBusy,
    proxyBusy,
    proxyDirty,
    proxyPending,
    saving,
    busy,
    authorizationStarted,
    oauthGeneration,
    oauthSessionId,
    setOAuthSession,
    pushBlocked,
    submitRetryAfter,
    proxyChanged,
    pushFailed,
    submitLabel,
    availableProxies,
    savedCredentials,
    connected,
    connectionReady,
    poolProxyReady,
    proxyRequired,
    proxyReady,
    locationNeedsCustomProxy,
    canReuseCredentialFields,
    savedProxyAccountId,
    selectedConnectionName,
    selectedProxyName,
    planLabel,
    sourceLabel,
    oauthSummary,
    oauthWarnings,
    editKnownFields,
    credentialDetailsOpen,
    deviceImportOpen,
    devicePaste,
    checklist,
    gapCount,
    missingFields,
    visibleCredentialInputs,
    subscriptionDates,
    enabledConnections,
    fieldAnchors,
    plans,
    plansLoading,
    plansNotice,
    showProfile,
    knownSource,
    fieldClass,
    fillFromOAuth,
    fillFromAgyOAuth,
    fillFromAgyManual,
    clearAgyManual,
    setAgyMode,
    fillFromCopilotOAuth,
    fillFromCopilotManual,
    clearCopilotManual,
    setCopilotMode,
    onAuthorizationStarted,
    proxyCreated,
    changeProxy,
    proxySource,
    systemProxy,
    changeProxySource,
    replaceSavedCredential,
    startReauthorize,
    changeAccount,
    fillFromPaste,
    setClaudeMode,
    clearClaudeManual,
    importDevices,
    jumpTo,
    goBack,
    backToConnection,
    advance,
    save,
    requestClose,
    beforeClose,
  }
}
