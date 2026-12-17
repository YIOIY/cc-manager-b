<template>
  <div class="copilot-oauth-panel claude-oauth-panel">
    <div class="copilot-mode-switch" role="tablist">
      <button
        type="button"
        role="tab"
        data-copilot-mode="oauth"
        :aria-selected="mode === 'oauth'"
        :class="['copilot-mode-tab', { 'is-active': mode === 'oauth' }]"
        :disabled="busy"
        @click="switchMode('oauth')"
      >
        {{ t('components.copilotOAuth.modeOneClick') }}
      </button>
      <button
        type="button"
        role="tab"
        data-copilot-mode="manual"
        :aria-selected="mode === 'manual'"
        :class="['copilot-mode-tab', { 'is-active': mode === 'manual' }]"
        :disabled="busy"
        @click="switchMode('manual')"
      >
        {{ t('components.copilotOAuth.modeManual') }}
      </button>
    </div>

    <el-alert v-if="error" :title="error" type="error" :closable="false" show-icon />

    <template v-if="mode === 'oauth'">
      <ol v-if="pending" class="oauth-steps">
        <li>{{ t('components.copilotOAuth.step1') }}</li>
        <li>{{ t('components.copilotOAuth.step2') }}</li>
        <li>{{ t('components.copilotOAuth.step3') }}</li>
      </ol>

      <div v-if="summary" class="oauth-done" data-copilot-oauth-done>
        <span class="oauth-done-mark"><CheckCircle2 :size="20" /></span>
        <div class="oauth-done-body">
          <div class="oauth-done-title">
            <strong>{{ t('components.copilotOAuth.connected') }}</strong>
            <span class="oauth-done-email">{{ summary.account }}</span>
          </div>
          <p class="oauth-done-meta">
            <span>{{
              t('components.copilotOAuth.connectedDetail', {
                account: summary.account,
                plan: summary.expected_plan,
              })
            }}</span>
          </p>
        </div>
        <el-button text :disabled="busy || disabled" @click="restart">{{
          t('components.copilotOAuth.reauth')
        }}</el-button>
      </div>

      <template v-else-if="pending">
        <div class="copilot-device-card" data-copilot-device-card>
          <div class="copilot-device-code-block">
            <span class="copilot-device-label">{{ t('components.copilotOAuth.codeLabel') }}</span>
            <div class="copilot-device-code-row">
              <strong class="copilot-device-code" data-copilot-user-code>{{ pending.user_code }}</strong>
              <el-button size="small" @click="copyCode">
                <Copy :size="14" />{{
                  codeCopied ? t('components.copilotOAuth.codeCopied') : t('components.copilotOAuth.copyCode')
                }}
              </el-button>
            </div>
          </div>
          <div class="copilot-device-actions">
            <a
              :href="pending.verification_uri"
              target="_blank"
              rel="noopener noreferrer"
              class="oauth-open oauth-open-primary"
            >
              <ExternalLink :size="15" />{{ t('components.copilotOAuth.openVerify') }}
            </a>
            <el-button text :disabled="busy" @click="cancelPending">{{
              t('components.copilotOAuth.cancelSession')
            }}</el-button>
          </div>
          <p class="copilot-polling-status" role="status">
            {{ t('components.copilotOAuth.pollingStatus', { n: pollInterval }) }}
          </p>
        </div>
      </template>

      <div v-else class="copilot-start-form">
        <label class="oauth-label" for="copilot-github-login">{{ t('components.copilotOAuth.usernameLabel') }}</label>
        <div class="copilot-start-row">
          <el-input
            id="copilot-github-login"
            v-model="githubLogin"
            data-copilot-login-input
            :disabled="busy"
            :placeholder="t('components.copilotOAuth.usernamePlaceholder')"
            autocomplete="off"
            @keyup.enter.prevent="start(false)"
          />
          <el-button
            type="primary"
            data-copilot-start
            :loading="starting"
            :disabled="disabled || !proxyId || !githubLogin.trim()"
            @click="start(false)"
          >
            {{ starting ? t('components.copilotOAuth.starting') : t('components.copilotOAuth.startButton') }}
          </el-button>
        </div>
      </div>
    </template>

    <template v-else>
      <div v-if="manualAuth" class="oauth-done" data-copilot-manual-done>
        <span class="oauth-done-mark"><CheckCircle2 :size="20" /></span>
        <div class="oauth-done-body">
          <div class="oauth-done-title">
            <strong>{{ t('components.copilotOAuth.manualConnected') }}</strong>
            <span class="oauth-done-email">{{ manualAuth.expected_login }}</span>
          </div>
          <p class="oauth-done-meta">
            <span>{{
              t('components.copilotOAuth.connectedDetail', {
                account: manualAuth.expected_login,
                plan: manualAuth.expected_plan,
              })
            }}</span>
          </p>
        </div>
        <el-button text :disabled="busy" @click="clearManual">{{ t('components.copilotOAuth.clearManual') }}</el-button>
      </div>

      <div v-else class="copilot-manual-form">
        <div class="copilot-manual-toolbar">
          <input
            ref="fileInput"
            type="file"
            accept=".json,application/json"
            class="copilot-file-input"
            data-copilot-file-input
            @change="onFileSelected"
          />
          <el-button size="small" :disabled="busy" @click="triggerFilePicker">
            <Upload :size="14" />{{ t('components.copilotOAuth.uploadJson') }}
          </el-button>
          <a
            class="copilot-download-inline"
            href="/downloads/copilot_auth.py"
            download="copilot_auth.py"
            data-copilot-panel-download
          >
            <Download :size="14" />{{ t('components.copilotOAuth.downloadScript') }}
          </a>
        </div>
        <el-input
          v-model="manualText"
          data-copilot-manual-input
          type="textarea"
          :rows="4"
          :disabled="busy"
          :placeholder="t('components.copilotOAuth.jsonPlaceholder')"
          autocomplete="off"
          spellcheck="false"
        />
        <div class="copilot-manual-actions">
          <el-button
            type="primary"
            data-copilot-manual-parse
            :disabled="busy || !manualText.trim()"
            @click="parseManual"
          >
            {{ t('components.copilotOAuth.parseConfirm') }}
          </el-button>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { CheckCircle2, Copy, Download, ExternalLink, Upload } from 'lucide-vue-next'
import { api, ApiError, errorMessage } from '../api'
import { copyText } from '../utils/clipboard'
import { onboardAllowed, onboardBlockedMessage } from '../composables/useSession'
import { GITHUB_USERNAME_PATTERN, parseCopilotAuthJson, type CopilotAuthPayload } from '../model/account-form'

export type CopilotOAuthSummary = {
  oauth_session_id: string
  vendor: 'copilot'
  account: string
  expected_plan: string
  suggested_plan?: string
  credential_status: string
  warnings?: string[]
}

type Pending = {
  id: string
  verification_uri: string
  user_code: string
  interval: number
  expires_at: string
  account: string
  proxy_id?: string
}

type PollResponse =
  { status: 'pending'; interval?: number; expires_at?: string } | ({ status: 'ready' } & CopilotOAuthSummary)

const props = defineProps<{
  proxyId?: string
  accountId?: string
  account?: string
  disabled?: boolean
  compact?: boolean
  initialMode?: 'oauth' | 'manual'
  manualAuth?: CopilotAuthPayload | null
}>()

const emit = defineEmits<{
  session: [id: string]
  started: []
  authorized: [result: CopilotOAuthSummary]
  'manual-auth': [payload: CopilotAuthPayload]
  'clear-manual': []
  'mode-change': [mode: 'oauth' | 'manual']
  'change-proxy': []
  busy: [value: boolean]
}>()

const { t } = useI18n()
const mode = ref<'oauth' | 'manual'>(props.initialMode || 'oauth')
const initialLogin = (val?: string) => (val && GITHUB_USERNAME_PATTERN.test(val.trim()) ? val.trim() : '')
const githubLogin = ref(initialLogin(props.account))
const pending = ref<Pending | null>(null)
const summary = ref<CopilotOAuthSummary | null>(null)
const manualText = ref('')
const error = ref('')
const starting = ref(false)
const polling = ref(false)
const codeCopied = ref(false)
const pollInterval = ref(5)
const fileInput = ref<HTMLInputElement | null>(null)

const busy = computed(() => starting.value)
let generation = 0
let pollTimer: ReturnType<typeof setTimeout> | null = null

watch(
  () => props.account,
  (val) => {
    const login = initialLogin(val)
    if (login && !pending.value && !summary.value) githubLogin.value = login
  },
)

function setStarting(v: boolean) {
  starting.value = v
  emit('busy', v)
}

function clearPollTimer() {
  if (pollTimer) {
    clearTimeout(pollTimer)
    pollTimer = null
  }
  polling.value = false
}

async function cancelSession(id?: string) {
  if (id) await api('/copilot-oauth/sessions/' + id, { method: 'DELETE' }).catch(() => {})
}

function switchMode(next: 'oauth' | 'manual') {
  if (mode.value === next || busy.value) return
  if (next === 'manual' && pending.value) {
    generation++
    const id = pending.value.id
    clearPollTimer()
    pending.value = null
    emit('session', '')
    void cancelSession(id)
  }
  error.value = ''
  mode.value = next
  emit('mode-change', next)
}

async function start(refresh = false) {
  if (busy.value || props.disabled || !props.proxyId) return
  const login = githubLogin.value.trim()
  if (!GITHUB_USERNAME_PATTERN.test(login)) {
    error.value = t('onboard.copilotErrors.invalidLogin')
    return
  }
  generation++
  const current = generation
  clearPollTimer()
  error.value = ''
  setStarting(true)
  try {
    if (!onboardAllowed()) {
      error.value = onboardBlockedMessage()
      return
    }
    const { data } = await api<Pending>('/copilot-oauth/sessions', {
      method: 'POST',
      body: JSON.stringify({
        proxy_id: props.proxyId,
        account: login,
        ...(props.accountId ? { account_id: props.accountId } : {}),
        ...(refresh ? { refresh: true } : {}),
      }),
      timeoutMs: 45_000,
    })
    if (current !== generation) {
      void cancelSession(data.id)
      return
    }
    pending.value = data
    summary.value = null
    pollInterval.value = Math.max(2, data.interval || 5)
    codeCopied.value = false
    emit('session', data.id)
    emit('started')
    schedulePoll(current, data.id, pollInterval.value)
  } catch (e) {
    if (current === generation) {
      error.value = errorMessage(e)
    }
  } finally {
    if (current === generation) setStarting(false)
  }
}

function schedulePoll(gen: number, id: string, seconds: number) {
  clearPollTimer()
  polling.value = true
  pollTimer = setTimeout(
    () => {
      void pollOnce(gen, id)
    },
    Math.max(1, seconds) * 1000,
  )
}

async function pollOnce(gen: number, id: string) {
  if (gen !== generation || !pending.value || pending.value.id !== id) return
  try {
    const { data } = await api<PollResponse>('/copilot-oauth/sessions/' + id + '/poll', {
      method: 'POST',
      timeoutMs: 45_000,
    })
    if (gen !== generation) return
    if (data.status === 'pending') {
      if (data.interval && data.interval > 0) pollInterval.value = data.interval
      schedulePoll(gen, id, pollInterval.value)
      return
    }
    if (data.status === 'ready') {
      clearPollTimer()
      pending.value = null
      summary.value = data
      if (data.oauth_session_id) emit('session', data.oauth_session_id)
      emit('authorized', data)
    }
  } catch (e) {
    if (gen !== generation) return
    clearPollTimer()
    error.value =
      e instanceof ApiError && e.code === 'OAUTH_SESSION_EXPIRED'
        ? t('components.copilotOAuth.expired')
        : errorMessage(e)
    pending.value = null
    emit('session', '')
    void cancelSession(id)
  }
}

async function cancelPending() {
  const id = pending.value?.id
  generation++
  clearPollTimer()
  pending.value = null
  error.value = ''
  emit('session', '')
  await cancelSession(id)
}

async function restart() {
  generation++
  clearPollTimer()
  const id = pending.value?.id || summary.value?.oauth_session_id
  pending.value = null
  summary.value = null
  error.value = ''
  emit('session', '')
  await cancelSession(id)
}

async function copyCode() {
  if (!pending.value) return
  if (await copyText(pending.value.user_code)) codeCopied.value = true
  else error.value = t('components.copilotOAuth.copyFailed')
}

function triggerFilePicker() {
  fileInput.value?.click()
}

async function onFileSelected(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  try {
    const text = await file.text()
    manualText.value = text
    parseManual()
  } catch (e) {
    error.value = errorMessage(e)
  }
}

function parseManual() {
  error.value = ''
  try {
    const parsed = parseCopilotAuthJson(manualText.value)
    manualText.value = ''
    emit('manual-auth', parsed)
  } catch (e) {
    error.value = errorMessage(e)
  }
}

function clearManual() {
  error.value = ''
  manualText.value = ''
  emit('clear-manual')
}

onBeforeUnmount(() => {
  generation++
  clearPollTimer()
  if (!summary.value) void cancelSession(pending.value?.id)
})

defineExpose({
  reset: () => {
    generation++
    clearPollTimer()
    void cancelSession(pending.value?.id)
    pending.value = null
    summary.value = null
    manualText.value = ''
    error.value = ''
    setStarting(false)
  },
})
</script>
