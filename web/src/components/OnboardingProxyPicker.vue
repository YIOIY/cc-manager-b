<template>
  <div class="onboarding-proxy-picker">
    <el-radio-group
      class="proxy-source"
      :model-value="mode"
      :disabled="disabled || saving"
      :aria-label="t('components.onboardingProxy.sourceAria')"
      @update:model-value="changeMode($event as ProxySource)"
    >
      <el-radio
        v-if="!hideSystem"
        value="system"
        class="proxy-source-tab"
        data-proxy-source="system"
        :class="{ 'is-active': mode === 'system' }"
        :disabled="disabled || saving || systemUnsupported"
        :title="systemUnsupported ? t('onboard.hintRegionCustomProxy') : undefined"
      >
        {{ t('components.onboardingProxy.useSystem') }}
      </el-radio>
      <el-radio
        value="existing"
        class="proxy-source-tab"
        data-proxy-source="existing"
        :class="{ 'is-active': mode === 'existing' }"
        :disabled="disabled || saving"
      >
        {{ t('components.onboardingProxy.pickExisting') }}
      </el-radio>
      <el-radio
        value="new"
        class="proxy-source-tab"
        data-proxy-source="new"
        :class="{ 'is-active': mode === 'new' }"
        :disabled="disabled || saving || !canCreate"
        :title="canCreate ? undefined : t('components.onboardingProxy.noCreatePerm')"
      >
        {{ t('components.onboardingProxy.createNew') }}
      </el-radio>
    </el-radio-group>
    <div v-if="mode === 'existing'" class="proxy-existing">
      <el-select
        :model-value="modelValue"
        filterable
        clearable
        :disabled="disabled || saving"
        :placeholder="t('components.onboardingProxy.selectPlaceholder')"
        :aria-label="t('components.onboardingProxy.selectAria')"
        @update:model-value="emit('update:modelValue', $event || '')"
      >
        <el-option
          v-for="p in proxies"
          :key="p.id"
          :value="p.id"
          :label="
            `${p.name || p.host} · ${p.scheme.toUpperCase()} · ${p.host}:${p.port}` +
            (p.copilot_shared_count
              ? ` · ${t('components.onboardingProxy.sharedSuffix', { n: p.copilot_shared_count })}`
              : '')
          "
          :disabled="!p.enabled"
        />
      </el-select>
      <p v-if="!proxies.some((p) => p.enabled)" class="field-hint">
        {{ t('components.onboardingProxy.hintEmpty') }}
      </p>
    </div>
    <div v-else-if="mode === 'new'" class="proxy-inline-create">
      <label class="proxy-field-label" for="onboarding-proxy-host">{{ t('components.onboardingProxy.host') }}</label>
      <el-input
        id="onboarding-proxy-host"
        v-model="form.host"
        data-proxy-address
        clearable
        autocomplete="off"
        :disabled="saving || disabled"
        :placeholder="t('components.onboardingProxy.hostPlaceholder')"
        @update:model-value="recognizeAddress"
      />
      <p v-if="recognized" class="field-hint proxy-recognized">{{ recognized }}</p>
      <p v-else class="field-hint">{{ t('components.onboardingProxy.hostHint') }}</p>
      <div class="proxy-inline-grid">
        <div>
          <label class="proxy-field-label" for="onboarding-proxy-port">{{
            t('components.onboardingProxy.port')
          }}</label>
          <el-input-number
            id="onboarding-proxy-port"
            v-model="form.port"
            :min="1"
            :max="65535"
            controls-position="right"
            :disabled="saving || disabled"
          />
        </div>
        <div>
          <label class="proxy-field-label" for="onboarding-proxy-scheme">{{
            t('components.onboardingProxy.scheme')
          }}</label>
          <el-select id="onboarding-proxy-scheme" v-model="form.scheme" :disabled="saving || disabled">
            <el-option v-for="scheme in proxySchemes" :key="scheme" :label="scheme" :value="scheme" />
          </el-select>
        </div>
      </div>
      <div class="proxy-inline-grid">
        <div>
          <label class="proxy-field-label" for="onboarding-proxy-username">{{
            t('components.onboardingProxy.username')
          }}</label>
          <el-input
            id="onboarding-proxy-username"
            v-model="form.username"
            autocomplete="off"
            :disabled="saving || disabled"
            :placeholder="t('components.onboardingProxy.usernamePlaceholder')"
          />
        </div>
        <div>
          <label class="proxy-field-label" for="onboarding-proxy-password">{{
            t('components.onboardingProxy.password')
          }}</label>
          <el-input
            id="onboarding-proxy-password"
            v-model="form.password"
            type="password"
            show-password
            autocomplete="new-password"
            :disabled="saving || disabled"
            :placeholder="t('components.onboardingProxy.passwordPlaceholder')"
          />
        </div>
      </div>
      <details>
        <summary>{{ t('components.onboardingProxy.nameOptional') }}</summary>
        <el-input
          v-model="form.name"
          :aria-label="t('components.onboardingProxy.nameAria')"
          :disabled="saving || disabled"
          :placeholder="t('components.onboardingProxy.namePlaceholder')"
        />
      </details>
      <div class="proxy-save-row">
        <el-button
          data-save-proxy
          :loading="saving"
          :disabled="disabled || !canCreate || !form.host.trim()"
          @click="save"
          >{{
            saving ? t('components.onboardingProxy.testingSave') : t('components.onboardingProxy.testSave')
          }}</el-button
        >
      </div>
    </div>
    <p v-if="!canCreate" class="field-hint">{{ t('components.onboardingProxy.noCreatePerm') }}</p>
    <p v-if="created" class="field-hint">{{ t('components.onboardingProxy.created') }}</p>
    <ErrorNotice :error="notice" compact closable @close="notice = null" />
  </div>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api'
import { can } from '../composables/useSession'
import { getLocale } from '../i18n'
import { parseProxyAddress } from '../model/proxy-address'
import type { ProxyOption } from '../types/api'
import ErrorNotice from './ErrorNotice.vue'

const { t } = useI18n()
type ProxySource = 'system' | 'existing' | 'new'
const props = defineProps<{
  modelValue?: string
  proxies: ProxyOption[]
  disabled?: boolean
  source?: ProxySource
  hideSystem?: boolean
  systemUnsupported?: boolean
}>()
const emit = defineEmits<{
  'update:modelValue': [id: string]
  'update:source': [source: ProxySource]
  created: [proxy: ProxyOption]
  busy: [busy: boolean]
  dirty: [dirty: boolean]
  pending: [pending: boolean]
}>()
const proxySchemes = ['http', 'https', 'socks5', 'socks5h'] as const
const canCreate = computed(() => can('proxies.create'))
const localMode = ref<ProxySource>(
  props.modelValue
    ? 'existing'
    : !props.hideSystem
      ? props.systemUnsupported
        ? 'existing'
        : 'system'
      : !props.proxies.some((p) => p.enabled) && can('proxies.create')
        ? 'new'
        : 'existing',
)
const mode = computed(() => props.source ?? localMode.value)
function setMode(value: ProxySource) {
  localMode.value = value
  emit('update:source', value)
}
const blank = () => ({
  name: '',
  scheme: 'http' as (typeof proxySchemes)[number],
  host: '',
  port: 8080,
  username: '',
  password: '',
})
const form = ref(blank())
const saving = ref(false)
const created = ref(false)
const notice = ref<unknown>(null)
const recognized = ref('')
let disposed = false
const chosenNew = ref(false)
const dirty = computed(
  () =>
    !!form.value.host.trim() ||
    !!form.value.username.trim() ||
    !!form.value.password ||
    !!form.value.name.trim() ||
    form.value.port !== 8080 ||
    form.value.scheme !== 'http',
)
watch(dirty, (value) => emit('dirty', value), { immediate: true })
watch(
  () => mode.value === 'new' && (chosenNew.value || !!form.value.host.trim()),
  (pending) => emit('pending', pending),
)
function changeMode(value: ProxySource) {
  if (props.disabled || saving.value || (value === 'new' && !canCreate.value)) return
  if (value === 'system' && props.systemUnsupported) return
  if (mode.value === value) return
  chosenNew.value = value === 'new'
  notice.value = null
  recognized.value = ''
  created.value = false
  setMode(value)
  // A controlling parent clears the selection itself and may refuse the switch.
  if (props.source === undefined) emit('update:modelValue', '')
}
/** Splits a pasted full address into the separate fields. */
function recognizeAddress(value: string) {
  const text = value.trim()
  // Reject unknown schemes (e.g. ftp://) so the user can correct them.
  if (/^[a-z][a-z0-9+.-]*:\/\//i.test(text) && !/^(https?|socks5h?|socks):\/\//i.test(text)) {
    recognized.value = ''
    return
  }
  const parsed = parseProxyAddress(text)
  if (!parsed) {
    recognized.value = ''
    return
  }
  const filled: string[] = []
  const sep = getLocale() === 'zh-CN' ? '、' : ', '
  form.value.host = parsed.host
  if (parsed.scheme) {
    form.value.scheme = parsed.scheme
    filled.push(t('components.onboardingProxy.recognizedScheme'))
  }
  if (parsed.port !== undefined) {
    form.value.port = parsed.port
    filled.push(t('components.onboardingProxy.recognizedPort'))
  }
  if (parsed.username !== undefined) {
    form.value.username = parsed.username
    form.value.password = parsed.password ?? ''
    filled.push(t('components.onboardingProxy.recognizedAuth'))
  }
  recognized.value = filled.length ? t('components.onboardingProxy.recognized', { fields: filled.join(sep) }) : ''
}
async function save() {
  if (saving.value || props.disabled || !canCreate.value) return
  const host = form.value.host.trim()
  if (!host) {
    notice.value = new Error(t('components.onboardingProxy.hostRequired'))
    return
  }
  if (!form.value.port || form.value.port < 1 || form.value.port > 65535) {
    notice.value = new Error(t('components.onboardingProxy.invalidAddress'))
    return
  }
  const value = {
    scheme: form.value.scheme,
    host,
    port: form.value.port,
    name: form.value.name.trim(),
    ...(form.value.username.trim() ? { username: form.value.username.trim() } : {}),
    ...(form.value.password ? { password: form.value.password } : {}),
  }
  saving.value = true
  emit('busy', true)
  notice.value = null
  try {
    const { data } = await api<{ id: string }>('/proxies', { method: 'POST', body: JSON.stringify(value) })
    if (disposed) return
    const proxy: ProxyOption = {
      id: data.id,
      name: value.name,
      host: value.host,
      port: value.port,
      scheme: value.scheme,
      enabled: true,
    }
    emit('created', proxy)
    emit('update:modelValue', data.id)
    form.value = blank()
    recognized.value = ''
    localMode.value = 'existing'
    emit('pending', false)
    created.value = true
  } catch (e) {
    if (!disposed) notice.value = e
  } finally {
    if (!disposed) {
      saving.value = false
      emit('busy', false)
    }
  }
}
onBeforeUnmount(() => {
  disposed = true
})
</script>
<style scoped>
.onboarding-proxy-picker {
  width: 100%;
}
.proxy-source {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  min-height: 32px;
}
.proxy-source .el-radio:last-child {
  margin-right: 0;
}
.proxy-source + .proxy-existing,
.proxy-source + .proxy-inline-create {
  margin-top: 10px;
}
.proxy-existing,
.proxy-inline-create {
  display: grid;
  gap: 8px;
  width: 100%;
}
.proxy-field-label {
  display: block;
  margin-bottom: 4px;
  font-size: 12px;
  font-weight: 600;
  color: var(--ink-soft);
}
.proxy-inline-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
}
.proxy-inline-grid .el-input-number,
.proxy-inline-grid .el-select {
  width: 100%;
}
.proxy-recognized {
  color: var(--accent-dark);
}
.proxy-inline-create summary {
  font-size: 12px;
  color: var(--muted);
  cursor: pointer;
}
.proxy-inline-create details[open] summary {
  margin-bottom: 8px;
}
.proxy-save-row {
  display: flex;
  gap: 12px;
  align-items: center;
  flex-wrap: wrap;
}
@media (max-width: 600px) {
  .proxy-inline-grid {
    grid-template-columns: 1fr;
  }
}
</style>
