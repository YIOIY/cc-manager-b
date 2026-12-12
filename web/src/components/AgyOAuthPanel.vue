<template>
  <div class="agy-oauth-panel claude-oauth-panel">
    <div v-if="!compact" class="oauth-intro">
      <span class="oauth-mark"><KeyRound :size="20" /></span>
      <div>
        <strong>{{ t('components.agyOAuth.connectTitle') }}</strong>
        <p>{{ t('components.agyOAuth.freshHint') }}</p>
      </div>
    </div>
    <ol v-if="pending" class="oauth-steps">
      <li>{{ t('components.agyOAuth.stepGenerate') }}</li>
      <li>{{ t('components.agyOAuth.stepLogin') }}</li>
      <li>{{ t('components.agyOAuth.stepPaste') }}</li>
    </ol>
    <el-alert v-if="error" :title="error" type="error" :closable="false" show-icon />
    <p v-if="retryAfter > 0" role="status">{{ t('components.agyOAuth.retryWait', { n: retryAfter }) }}</p>
    <div v-if="error && proxyProblem" class="oauth-proxy-problem">
      <span>{{ t('components.agyOAuth.proxyProblem') }}</span>
      <el-button text type="primary" data-change-proxy :disabled="busy" @click="emit('change-proxy')">{{
        t('components.agyOAuth.changeProxy')
      }}</el-button>
    </div>
    <template v-if="pending">
      <label class="oauth-label" for="agy-authorization-url">{{ t('components.agyOAuth.authUrl') }}</label>
      <div class="oauth-link-row">
        <a
          :href="pending.authorization_url"
          target="_blank"
          rel="noopener noreferrer"
          class="oauth-open oauth-open-primary"
          ><ExternalLink :size="16" />{{ t('components.agyOAuth.openAuth') }}</a
        >
        <el-input id="agy-authorization-url" :model-value="pending.authorization_url" readonly />
        <el-button :disabled="busy" @click="copyLink"><Copy :size="16" /></el-button>
      </div>
      <div class="oauth-link-caption">
        <span>{{ copied ? t('components.agyOAuth.linkCopied') : t('components.agyOAuth.linkTtl') }}</span>
        <el-button text :disabled="busy || disabled || retryAfter > 0" @click="start(true)">{{
          t('components.agyOAuth.invalidate')
        }}</el-button>
      </div>
      <label class="oauth-label" for="agy-authorization-result">{{ t('components.agyOAuth.authResult') }}</label>
      <el-input
        id="agy-authorization-result"
        v-model="authorizationResult"
        type="password"
        show-password
        autocomplete="off"
        :placeholder="t('components.agyOAuth.resultPlaceholder')"
        :disabled="busy"
        @keyup.enter.prevent="exchange"
        @paste="onPaste"
      />
      <p class="oauth-paste-hint">{{ t('components.agyOAuth.pasteHint') }}</p>
      <el-button
        type="primary"
        :loading="busy"
        :disabled="!authorizationResult.trim() || disabled || retryAfter > 0 || !proxyId"
        class="oauth-exchange"
        @click="exchange"
        >{{ t('components.agyOAuth.confirmAuth') }}</el-button
      >
    </template>
    <div v-else-if="summary" class="oauth-done">
      <span class="oauth-done-mark"><CheckCircle2 :size="20" /></span>
      <div class="oauth-done-body">
        <div class="oauth-done-title">
          <strong>{{ t('components.agyOAuth.connected') }}</strong>
          <span class="oauth-done-email">{{ summary.account }}</span>
        </div>
        <p v-if="summary.expires_at" class="oauth-done-meta">
          <span>{{ t('components.agyOAuth.tokenExpiry', { at: summary.expires_at }) }}</span>
        </p>
      </div>
      <el-button text :loading="busy" :disabled="disabled || retryAfter > 0" @click="start(true)">{{
        t('components.agyOAuth.reauth')
      }}</el-button>
    </div>
    <el-button
      v-else
      type="primary"
      :loading="busy"
      :disabled="disabled || retryAfter > 0 || !proxyId"
      @click="start(false)"
      >{{ t('components.agyOAuth.loginAgy') }}</el-button
    >
    <p v-if="!proxyId && !pending && !summary" class="oauth-paste-hint">{{ t('components.agyOAuth.proxyRequired') }}</p>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { CheckCircle2, Copy, ExternalLink, KeyRound } from 'lucide-vue-next'
import { api, ApiError, errorMessage } from '../api'
import { copyText } from '../utils/clipboard'
import { onboardAllowed, onboardBlockedMessage } from '../composables/useSession'

export type AgyOAuthSummary = {
  oauth_session_id: string
  vendor: 'agy'
  account: string
  credential_status: string
  expires_at?: string
  warnings?: string[]
}

type Pending = {
  id: string
  authorization_url: string
  expires_at: string
  proxy_id?: string
  account_id?: string
  stage?: string
  vendor?: string
  retry_after_seconds?: number
}

const props = defineProps<{
  proxyId?: string
  accountId?: string
  email?: string
  disabled?: boolean
  compact?: boolean
}>()

const emit = defineEmits<{
  session: [id: string]
  started: []
  authorized: [result: AgyOAuthSummary]
  'change-proxy': []
  /** Align with ClaudeOAuthPanel: parent listens for local loading state. */
  busy: [value: boolean]
}>()

const { t } = useI18n()
const pending = ref<Pending | null>(null)
const summary = ref<AgyOAuthSummary | null>(null)
const authorizationResult = ref('')
const error = ref('')
const proxyProblem = ref(false)
const busy = ref(false)
const copied = ref(false)
const retryAfter = ref(0)
let generation = 0
let retryTimer: ReturnType<typeof setInterval> | null = null

/** Link/session is unusable; excludes retryable userinfo failures (token already cached). */
const deadLinkCodes = new Set(['OAUTH_SESSION_EXPIRED', 'OAUTH_IDENTITY_REJECTED'])
function shouldRetireSession(e: ApiError) {
  if (e.details?.oauth_session_expired === true) return true
  if (deadLinkCodes.has(e.code)) return true
  // Spent/invalid code: clear. oauth_stage=userinfo keeps the session for retry.
  return e.code === 'OAUTH_EXCHANGE_FAILED' && e.details?.oauth_stage !== 'userinfo'
}

function setBusy(v: boolean) {
  busy.value = v
  emit('busy', v)
}
function clearRetryCountdown() {
  retryAfter.value = 0
  if (retryTimer) {
    clearInterval(retryTimer)
    retryTimer = null
  }
}
function startRetryCountdown(seconds: number) {
  clearRetryCountdown()
  retryAfter.value = Math.max(1, Math.ceil(seconds))
  retryTimer = setInterval(() => {
    retryAfter.value -= 1
    if (retryAfter.value <= 0) clearRetryCountdown()
  }, 1000)
}
function retryWait(e: unknown) {
  if (e instanceof ApiError && typeof e.details?.retry_after_seconds === 'number') {
    startRetryCountdown(e.details.retry_after_seconds as number)
  }
}
function isProxyProblem(e: unknown) {
  return e instanceof ApiError && (e.code === 'OAUTH_PROXY_UNREACHABLE' || e.code === 'OAUTH_PROXY_INVALID')
}
async function cancel(id?: string) {
  if (id) await api('/agy-oauth/sessions/' + id, { method: 'DELETE' }).catch(() => {})
}
async function start(refresh = false) {
  if (busy.value || props.disabled || retryAfter.value > 0 || !props.proxyId) return
  generation++
  const current = generation
  const previous = pending.value?.id
  clearRetryCountdown()
  error.value = ''
  proxyProblem.value = false
  setBusy(true)
  try {
    if (!onboardAllowed()) {
      error.value = onboardBlockedMessage()
      return
    }
    const { data } = await api<Pending>('/agy-oauth/sessions', {
      method: 'POST',
      body: JSON.stringify({
        proxy_id: props.proxyId,
        ...(props.accountId ? { account_id: props.accountId } : {}),
        ...(props.email?.trim() ? { email: props.email.trim() } : {}),
        ...(refresh ? { refresh: true } : {}),
      }),
      timeoutMs: 45_000,
    })
    if (current !== generation) {
      void cancel(data.id)
      return
    }
    if (data.id !== previous) authorizationResult.value = ''
    pending.value = data
    summary.value = null
    emit('session', data.id)
    emit('started')
    copied.value = false
    if (data.retry_after_seconds) startRetryCountdown(data.retry_after_seconds)
  } catch (e) {
    if (current === generation) {
      error.value = errorMessage(e)
      proxyProblem.value = isProxyProblem(e)
      retryWait(e)
    }
  } finally {
    if (current === generation) setBusy(false)
  }
}
async function exchange() {
  if (!pending.value || busy.value || props.disabled || retryAfter.value > 0 || !authorizationResult.value.trim())
    return
  const current = generation
  const id = pending.value.id
  setBusy(true)
  error.value = ''
  proxyProblem.value = false
  try {
    const { data } = await api<AgyOAuthSummary>('/agy-oauth/sessions/' + id + '/exchange', {
      method: 'POST',
      body: JSON.stringify({ result: authorizationResult.value.trim() }),
      timeoutMs: 95_000,
    })
    if (current !== generation) return
    pending.value = null
    authorizationResult.value = ''
    summary.value = data
    clearRetryCountdown()
    if (data.oauth_session_id) emit('session', data.oauth_session_id)
    emit('authorized', data)
  } catch (e) {
    if (current !== generation) return
    error.value = errorMessage(e)
    proxyProblem.value = isProxyProblem(e)
    retryWait(e)
    if (e instanceof ApiError && e.code === 'OAUTH_RESULT_INVALID') authorizationResult.value = ''
    if (e instanceof ApiError && shouldRetireSession(e)) {
      pending.value = null
      authorizationResult.value = ''
      emit('session', '')
    }
  } finally {
    if (current === generation) setBusy(false)
  }
}
function onPaste(event: ClipboardEvent) {
  const text = event.clipboardData?.getData('text') || ''
  if (!text.trim()) return
  event.preventDefault()
  authorizationResult.value = text.trim()
  void exchange()
}
async function copyLink() {
  if (await copyText(pending.value!.authorization_url)) copied.value = true
  else error.value = t('components.agyOAuth.copyFailed')
}
onBeforeUnmount(() => {
  generation++
  clearRetryCountdown()
  if (!summary.value) void cancel(pending.value?.id)
})

defineExpose({
  reset: () => {
    generation++
    void cancel(pending.value?.id)
    pending.value = null
    summary.value = null
    authorizationResult.value = ''
    error.value = ''
    clearRetryCountdown()
    setBusy(false)
  },
})
</script>
