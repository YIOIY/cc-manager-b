<template>
  <div class="copilot-oauth-panel claude-oauth-panel">
    <div v-if="!compact" class="oauth-intro">
      <span class="oauth-mark"><KeyRound :size="20" /></span>
      <div>
        <strong>{{ t('components.copilotOAuth.connectTitle') }}</strong>
        <p>{{ t('components.copilotOAuth.freshHint') }}</p>
      </div>
    </div>
    <ol v-if="pending" class="oauth-steps">
      <li>{{ t('components.copilotOAuth.stepGenerate') }}</li>
      <li>{{ t('components.copilotOAuth.stepLogin') }}</li>
      <li>{{ t('components.copilotOAuth.stepWait') }}</li>
    </ol>
    <el-alert v-if="error" :title="error" type="error" :closable="false" show-icon />
    <p v-if="retryAfter > 0" role="status">{{ t('components.copilotOAuth.retryWait', { n: retryAfter }) }}</p>
    <div v-if="error && proxyProblem" class="oauth-proxy-problem">
      <span>{{ t('components.copilotOAuth.proxyProblem') }}</span>
      <el-button text type="primary" data-change-proxy :disabled="busy" @click="emit('change-proxy')">{{
        t('components.copilotOAuth.changeProxy')
      }}</el-button>
    </div>
    <template v-if="pending">
      <label class="oauth-label" for="copilot-user-code">{{ t('components.copilotOAuth.userCodeLabel') }}</label>
      <div class="oauth-link-row">
        <a
          :href="pending.verification_uri_complete || pending.verification_uri"
          target="_blank"
          rel="noopener noreferrer"
          class="oauth-open oauth-open-primary"
          ><ExternalLink :size="16" />{{ t('components.copilotOAuth.openVerify') }}</a
        >
        <el-input id="copilot-user-code" class="copilot-user-code" :model-value="pending.user_code" readonly />
        <el-button :disabled="busy" :aria-label="t('components.copilotOAuth.copyCode')" @click="copyCode"
          ><Copy :size="16"
        /></el-button>
      </div>
      <div class="oauth-link-caption">
        <span>{{
          copied
            ? t('components.copilotOAuth.codeCopied')
            : t('components.copilotOAuth.pollingHint', { n: pollInterval })
        }}</span>
        <el-button text :disabled="busy || disabled || retryAfter > 0" @click="start(true)">{{
          t('components.copilotOAuth.invalidate')
        }}</el-button>
      </div>
      <el-button
        type="primary"
        :loading="polling"
        :disabled="busy || polling || disabled || retryAfter > 0 || !proxyId"
        class="oauth-poll"
        @click="pollNow"
        >{{ t('components.copilotOAuth.checkStatus') }}</el-button
      >
    </template>
    <div v-else-if="summary" class="oauth-done">
      <span class="oauth-done-mark"><CheckCircle2 :size="20" /></span>
      <div class="oauth-done-body">
        <div class="oauth-done-title">
          <strong>{{ t('components.copilotOAuth.connected') }}</strong>
          <span class="oauth-done-email">{{ summary.login || summary.account }}</span>
        </div>
        <p v-if="summary.plan" class="oauth-done-meta">
          <span>{{ t('components.copilotOAuth.detectedPlan', { plan: summary.plan }) }}</span>
        </p>
      </div>
      <el-button text :loading="busy" :disabled="disabled || retryAfter > 0" @click="start(true)">{{
        t('components.copilotOAuth.reauth')
      }}</el-button>
    </div>
    <el-button
      v-else
      type="primary"
      :loading="busy"
      :disabled="disabled || retryAfter > 0 || !proxyId"
      @click="start(false)"
      >{{ t('components.copilotOAuth.loginCopilot') }}</el-button
    >
    <p v-if="!proxyId && !pending && !summary" class="oauth-paste-hint">
      {{ t('components.copilotOAuth.proxyRequired') }}
    </p>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { CheckCircle2, Copy, ExternalLink, KeyRound } from 'lucide-vue-next'
import { api, ApiError, errorMessage } from '../api'
import { copyText } from '../utils/clipboard'
import { onboardAllowed, onboardBlockedMessage } from '../composables/useSession'

export type CopilotOAuthSummary = {
  status?: 'authorized'
  oauth_session_id: string
  vendor: 'copilot'
  account: string
  login?: string
  email?: string
  plan?: string
  credential_status: string
  warnings?: string[]
}

type Pending = {
  id: string
  user_code: string
  verification_uri: string
  verification_uri_complete?: string
  interval: number
  expires_at: string
  proxy_id?: string
  account_id?: string
  stage?: string
  vendor?: string
  retry_after_seconds?: number
}

type PollResponse =
  { status: 'pending'; interval: number; expires_at?: string } | (CopilotOAuthSummary & { status: 'authorized' })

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
  authorized: [result: CopilotOAuthSummary]
  'change-proxy': []
  busy: [value: boolean]
}>()

const { t } = useI18n()
const pending = ref<Pending | null>(null)
const summary = ref<CopilotOAuthSummary | null>(null)
const error = ref('')
const proxyProblem = ref(false)
const busy = ref(false)
const polling = ref(false)
const copied = ref(false)
const pollInterval = ref(5)
const retryAfter = ref(0)
let generation = 0
let retryTimer: ReturnType<typeof setInterval> | null = null
let pollTimer: ReturnType<typeof setTimeout> | null = null

const deadSessionCodes = new Set(['OAUTH_SESSION_EXPIRED', 'OAUTH_IDENTITY_REJECTED'])
function shouldRetireSession(e: ApiError) {
  if (e.details?.oauth_session_expired === true) return true
  if (deadSessionCodes.has(e.code)) return true
  return e.code === 'OAUTH_EXCHANGE_FAILED' && e.details?.oauth_stage !== 'userinfo'
}

function setBusy(v: boolean) {
  busy.value = v
  emit('busy', v)
}
function clearPollTimer() {
  if (pollTimer) {
    clearTimeout(pollTimer)
    pollTimer = null
  }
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
  if (id) await api('/copilot-oauth/sessions/' + id, { method: 'DELETE' }).catch(() => {})
}
function schedulePoll(current: number, seconds: number) {
  clearPollTimer()
  const waitMs = Math.max(5, Math.ceil(seconds || 5)) * 1000
  pollTimer = setTimeout(() => {
    if (current !== generation || !pending.value) return
    void pollOnce(current, true)
  }, waitMs)
}
async function start(refresh = false) {
  if (busy.value || props.disabled || retryAfter.value > 0 || !props.proxyId) return
  generation++
  const current = generation
  clearPollTimer()
  clearRetryCountdown()
  error.value = ''
  proxyProblem.value = false
  setBusy(true)
  try {
    if (!onboardAllowed()) {
      error.value = onboardBlockedMessage()
      return
    }
    const { data } = await api<Pending>('/copilot-oauth/sessions', {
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
    pending.value = data
    summary.value = null
    pollInterval.value = Math.max(5, data.interval || 5)
    emit('session', data.id)
    emit('started')
    copied.value = false
    if (data.retry_after_seconds) startRetryCountdown(data.retry_after_seconds)
    else schedulePoll(current, pollInterval.value)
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
async function pollOnce(current: number, auto: boolean) {
  if (!pending.value || polling.value || busy.value || props.disabled || retryAfter.value > 0) return
  const id = pending.value.id
  clearPollTimer()
  polling.value = true
  if (!auto) {
    error.value = ''
    proxyProblem.value = false
  }
  try {
    const { data } = await api<PollResponse>('/copilot-oauth/sessions/' + id + '/poll', {
      method: 'POST',
      body: JSON.stringify({}),
      timeoutMs: 65_000,
    })
    if (current !== generation) return
    if (data.status === 'pending') {
      pollInterval.value = Math.max(5, data.interval || pollInterval.value)
      schedulePoll(current, pollInterval.value)
      return
    }
    pending.value = null
    summary.value = data
    clearRetryCountdown()
    if (data.oauth_session_id) emit('session', data.oauth_session_id)
    emit('authorized', data)
  } catch (e) {
    if (current !== generation) return
    error.value = errorMessage(e)
    proxyProblem.value = isProxyProblem(e)
    retryWait(e)
    if (e instanceof ApiError && shouldRetireSession(e)) {
      pending.value = null
      emit('session', '')
    }
  } finally {
    if (current === generation) polling.value = false
  }
}
function pollNow() {
  void pollOnce(generation, false)
}
async function copyCode() {
  if (!pending.value) return
  if (await copyText(pending.value.user_code)) copied.value = true
  else error.value = t('components.copilotOAuth.copyFailed')
}
onBeforeUnmount(() => {
  generation++
  clearPollTimer()
  clearRetryCountdown()
  if (!summary.value) void cancel(pending.value?.id)
})

defineExpose({
  reset: () => {
    generation++
    clearPollTimer()
    void cancel(pending.value?.id)
    pending.value = null
    summary.value = null
    error.value = ''
    clearRetryCountdown()
    polling.value = false
    setBusy(false)
  },
})
</script>
<style scoped>
.copilot-user-code :deep(.el-input__inner) {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 18px;
  font-weight: 700;
  letter-spacing: 0.12em;
}
</style>
