<template>
  <el-dialog
    :model-value="modelValue"
    :title="proxy ? t('components.proxyForm.editTitle') : t('components.proxyForm.createTitle')"
    width="720px"
    class="create-dialog"
    :close-on-click-modal="!saving"
    :close-on-press-escape="!saving"
    :show-close="!saving"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <ErrorNotice :error="notice" compact closable @close="notice = null" />
    <el-form label-position="right" label-width="100px" class="account-form proxy-form" @submit.prevent="save">
      <el-form-item :label="t('components.proxyForm.name')"
        ><el-input v-model="form.name" :placeholder="t('components.proxyForm.namePlaceholder')"
      /></el-form-item>
      <div class="form-grid two">
        <el-form-item :label="t('components.proxyForm.host')" :error="fieldErrors.host" required>
          <el-input
            v-model="form.host"
            clearable
            :placeholder="t('components.proxyForm.hostPlaceholder')"
            @update:model-value="recognizeAddress"
          />
        </el-form-item>
        <el-form-item :label="t('components.proxyForm.port')" :error="fieldErrors.port" required
          ><el-input-number v-model="form.port" :min="1" :max="65535" controls-position="right"
        /></el-form-item>
      </div>
      <p v-if="recognized" class="muted proxy-recognized">{{ recognized }}</p>
      <p v-else class="muted proxy-host-hint">{{ t('components.proxyForm.hostHint') }}</p>
      <el-form-item :label="t('components.proxyForm.scheme')" :error="fieldErrors.scheme">
        <el-select v-model="form.scheme">
          <el-option v-for="scheme in proxySchemes" :key="scheme" :label="scheme" :value="scheme" />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('components.proxyForm.username')" :error="fieldErrors.username"
        ><el-input v-model="form.username" :placeholder="t('components.proxyForm.usernamePlaceholder')"
      /></el-form-item>
      <el-form-item :label="t('components.proxyForm.password')">
        <el-input
          v-model="form.password"
          type="password"
          show-password
          autocomplete="new-password"
          :disabled="form.clear_password"
          :placeholder="
            proxy?.password_configured
              ? t('components.proxyForm.passwordKeep')
              : t('components.proxyForm.passwordEmpty')
          "
        />
        <el-checkbox v-if="proxy?.password_configured" v-model="form.clear_password" class="proxy-clear-password">{{
          t('components.proxyForm.clearPassword')
        }}</el-checkbox>
      </el-form-item>
      <el-form-item v-if="proxy" :label="t('components.proxyForm.enabled')">
        <el-switch v-model="form.enabled" :active-text="t('common.enabled')" :inactive-text="t('common.disabled')" />
        <small class="muted proxy-enabled-hint">{{ t('components.proxyForm.enabledHint') }}</small>
      </el-form-item>
      <p v-else class="muted proxy-create-hint">{{ t('components.proxyForm.createHint') }}</p>
    </el-form>
    <template #footer>
      <div class="create-dialog-actions">
        <el-button :disabled="saving" @click="emit('update:modelValue', false)">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="saving" @click="save">{{ saveLabel }}</el-button>
      </div>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '../api'
import type { Proxy } from '../types/api'
import { parseProxyAddress } from '../model/proxy-address'
import ErrorNotice from './ErrorNotice.vue'
import { applyFieldErrors } from '../errors'
import { ApiError } from '../api'
import { getLocale } from '../i18n'

const { t } = useI18n()
const props = defineProps<{ modelValue: boolean; proxy?: Proxy | null }>()
const emit = defineEmits<{ 'update:modelValue': [value: boolean]; saved: [updated: boolean] }>()
const proxySchemes = ['http', 'https', 'socks5', 'socks5h']
const blank = () => ({
  name: '',
  scheme: 'http',
  host: '',
  port: 8080,
  username: '',
  password: '',
  enabled: true,
  clear_password: false,
})
const fromProxy = (p: Proxy) => ({
  ...blank(),
  name: p.name,
  scheme: p.scheme,
  host: p.host,
  port: p.port,
  username: p.username,
  enabled: p.enabled,
})
const form = ref(blank())
const saving = ref(false)
const error = ref('')
const notice = ref<unknown | null>(null)
const fieldErrors = ref<Record<string, string>>({})
const recognized = ref('')

const saveLabel = computed(() => {
  if (saving.value) return props.proxy ? t('components.proxyForm.saving') : t('components.proxyForm.testingSave')
  return props.proxy ? t('components.proxyForm.save') : t('components.proxyForm.testSave')
})

/** Splits a pasted full address into the separate fields. */
function recognizeAddress(value: string) {
  const parsed = parseProxyAddress(value)
  if (!parsed) {
    recognized.value = ''
    return
  }
  const filled: string[] = []
  const sep = getLocale() === 'zh-CN' ? '、' : ', '
  form.value.host = parsed.host
  if (parsed.scheme) {
    form.value.scheme = parsed.scheme
    filled.push(t('components.proxyForm.recognizedScheme'))
  }
  if (parsed.port !== undefined) {
    form.value.port = parsed.port
    filled.push(t('components.proxyForm.recognizedPort'))
  }
  if (parsed.username !== undefined) {
    form.value.username = parsed.username
    form.value.password = parsed.password ?? ''
    form.value.clear_password = false
    filled.push(t('components.proxyForm.recognizedAuth'))
  }
  recognized.value = filled.length ? t('components.proxyForm.recognized', { fields: filled.join(sep) }) : ''
}

watch(
  () => props.modelValue,
  (open) => {
    if (open) {
      form.value = props.proxy ? fromProxy(props.proxy) : blank()
      error.value = ''
      notice.value = null
      fieldErrors.value = {}
      recognized.value = ''
    }
  },
)
async function save() {
  if (saving.value) return
  if (!form.value.host.trim()) {
    notice.value = new Error(t('components.proxyForm.hostRequired'))
    return
  }
  saving.value = true
  notice.value = null
  fieldErrors.value = {}
  try {
    const { clear_password, enabled, password, ...rest } = form.value
    const body = { ...rest, host: rest.host.trim() }
    if (props.proxy) {
      await api('/proxies/' + props.proxy.id, {
        method: 'PATCH',
        body: JSON.stringify({
          ...body,
          enabled,
          clear_password,
          ...(password ? { password } : {}),
          expected_version: props.proxy.version,
        }),
      })
    } else {
      await api('/proxies', { method: 'POST', body: JSON.stringify({ ...body, ...(password ? { password } : {}) }) })
    }
    form.value = blank()
    emit('update:modelValue', false)
    emit('saved', !!props.proxy)
  } catch (e) {
    notice.value = e
    if (e instanceof ApiError && e.fields.length) fieldErrors.value = applyFieldErrors(e.fields)
  } finally {
    saving.value = false
  }
}
</script>

<style>
.proxy-clear-password {
  margin-top: 6px;
}
.proxy-enabled-hint {
  display: block;
  width: 100%;
  margin-top: 4px;
}
.proxy-recognized {
  display: block;
  margin: -6px 0 12px 100px;
  font-size: 12px;
  color: var(--accent-dark);
}
.proxy-host-hint {
  display: block;
  margin: -6px 0 12px 100px;
  font-size: 12px;
  line-height: 1.4;
}
.proxy-create-hint {
  margin: 0 0 4px 100px;
  font-size: 12px;
  line-height: 1.4;
}
.proxy-form .el-input-number {
  width: 100%;
}
</style>
