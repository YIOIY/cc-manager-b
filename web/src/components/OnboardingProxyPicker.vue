<template>
  <div class="onboarding-proxy-picker">
    <div class="proxy-source" role="radiogroup" :aria-label="t('components.onboardingProxy.sourceAria')">
      <label
        ><input type="radio" :name="radioName" value="auto" disabled />{{ t('components.onboardingProxy.autoAssign') }}
        <small>{{ t('components.onboardingProxy.comingSoon') }}</small></label
      >
      <label
        ><input
          type="radio"
          :name="radioName"
          value="existing"
          :checked="mode === 'existing'"
          :disabled="disabled || saving"
          @change="changeMode('existing')"
        />{{ t('components.onboardingProxy.pickExisting') }}</label
      >
      <label
        ><input
          type="radio"
          :name="radioName"
          value="new"
          :checked="mode === 'new'"
          :disabled="disabled || saving || !canCreate"
          @change="changeMode('new')"
        />{{ t('components.onboardingProxy.createNew') }}</label
      >
    </div>
    <template v-if="mode === 'existing'">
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
          :label="`${p.name || p.host} · ${p.scheme.toUpperCase()} · ${p.host}:${p.port}`"
          :disabled="!p.enabled"
        />
      </el-select>
      <p class="field-hint">
        {{
          proxies.some((p) => p.enabled)
            ? t('components.onboardingProxy.hintAvailable')
            : t('components.onboardingProxy.hintEmpty')
        }}
      </p>
    </template>
    <div v-else class="proxy-inline-create">
      <label for="onboarding-proxy-address">{{ t('components.onboardingProxy.address') }}</label>
      <el-input
        id="onboarding-proxy-address"
        v-model="address"
        data-proxy-address
        autocomplete="off"
        :disabled="saving || disabled"
        :placeholder="t('components.onboardingProxy.addressPlaceholder')"
      />
      <p v-if="parsed" class="field-hint">
        {{
          t('components.onboardingProxy.parsed', {
            scheme: parsed.scheme || 'http',
            host: parsed.host,
            port: parsed.port,
            auth: parsed.username ? t('components.onboardingProxy.parsedAuth') : '',
          })
        }}
      </p>
      <details>
        <summary>{{ t('components.onboardingProxy.nameOptional') }}</summary>
        <el-input
          v-model="name"
          :aria-label="t('components.onboardingProxy.nameAria')"
          :disabled="saving || disabled"
          :placeholder="t('components.onboardingProxy.namePlaceholder')"
        />
      </details>
      <div class="proxy-save-row">
        <el-button
          data-save-proxy
          :loading="saving"
          :disabled="disabled || !canCreate || !address.trim()"
          @click="save"
          >{{
            saving ? t('components.onboardingProxy.testingSave') : t('components.onboardingProxy.testSave')
          }}</el-button
        ><span class="field-hint">{{ t('components.onboardingProxy.saveHint') }}</span>
      </div>
    </div>
    <p v-if="!canCreate" class="field-hint">{{ t('components.onboardingProxy.noCreatePerm') }}</p>
    <p v-if="created" class="field-hint">{{ t('components.onboardingProxy.created') }}</p>
    <ErrorNotice :error="notice" compact closable @close="notice = null" />
  </div>
</template>
<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api'
import { can } from '../composables/useSession'
import { parseProxyAddress } from '../model/proxy-address'
import type { ProxyOption } from '../types/api'
import ErrorNotice from './ErrorNotice.vue'

const { t } = useI18n()
const props = defineProps<{ modelValue?: string; proxies: ProxyOption[]; disabled?: boolean }>()
const emit = defineEmits<{
  'update:modelValue': [id: string]
  created: [proxy: ProxyOption]
  busy: [busy: boolean]
  dirty: [dirty: boolean]
  pending: [pending: boolean]
}>()
const radioName = useId()
const canCreate = computed(() => can('proxies.create'))
const mode = ref<'existing' | 'new'>(
  !props.modelValue && !props.proxies.some((p) => p.enabled) && can('proxies.create') ? 'new' : 'existing',
)
const address = ref('')
const name = ref('')
const saving = ref(false)
const created = ref(false)
const notice = ref<unknown>(null)
let disposed = false
const parsed = computed(() => {
  const text = address.value.trim()
  if (/^[a-z][a-z0-9+.-]*:\/\//i.test(text) && !/^(https?|socks5h?|socks):\/\//i.test(text)) return null
  const value = parseProxyAddress(text)
  return value?.host && value.port ? value : null
})
watch([address, name], () => emit('dirty', !!address.value || !!name.value))
const chosenNew = ref(false)
watch(
  () => mode.value === 'new' && (chosenNew.value || !!address.value.trim()),
  (pending) => emit('pending', pending),
)
function changeMode(value: 'existing' | 'new') {
  if (props.disabled || saving.value || (value === 'new' && !canCreate.value)) return
  mode.value = value
  chosenNew.value = value === 'new'
  notice.value = null
  emit('update:modelValue', '')
}
async function save() {
  if (saving.value || props.disabled || !canCreate.value) return
  if (!parsed.value) {
    notice.value = new Error(t('components.onboardingProxy.invalidAddress'))
    return
  }
  const value = {
    ...parsed.value,
    scheme: parsed.value.scheme || 'http',
    name: name.value.trim(),
    port: parsed.value.port!,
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
    address.value = ''
    name.value = ''
    mode.value = 'existing'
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
.proxy-source {
  display: flex;
  gap: 10px 18px;
  flex-wrap: wrap;
  margin-bottom: 12px;
}
.proxy-source label {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
}
.proxy-source input {
  accent-color: var(--accent);
}
.proxy-source small {
  color: var(--muted);
}
.proxy-inline-create {
  display: grid;
  gap: 8px;
}
.proxy-inline-create label {
  font-size: 12px;
  color: var(--ink-soft);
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
.onboarding-proxy-picker {
  width: 100%;
}
@media (max-width: 600px) {
  .proxy-source label {
    min-height: 36px;
  }
}
</style>
