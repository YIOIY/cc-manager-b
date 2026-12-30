<template>
  <el-form-item class="auth-mode-field" :label="t('onboard.authModeLabel')">
    <el-radio-group
      class="auth-mode-options"
      :model-value="mode"
      :disabled="disabled"
      :aria-label="t('onboard.authModeLabel')"
      v-bind="$attrs"
      @update:model-value="emit('change', $event as Mode)"
    >
      <el-radio
        value="oauth"
        :class="{ 'is-active': mode === 'oauth' }"
        :disabled="disabled || systemProxy"
        :title="systemProxy ? t('onboard.systemProxyNoOneClick') : undefined"
        v-bind="{ [`data-${vendor}-mode`]: 'oauth' }"
        >{{ oneClickLabel }}</el-radio
      >
      <el-radio
        value="manual"
        :class="{ 'is-active': mode === 'manual' }"
        :disabled="disabled"
        v-bind="{ [`data-${vendor}-mode`]: 'manual' }"
        >{{ manualLabel }}</el-radio
      >
    </el-radio-group>
    <div v-if="systemProxy" class="field-hint system-proxy-hint" data-system-proxy-hint>
      {{ t('onboard.systemProxyNoOneClick') }}
    </div>
  </el-form-item>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

type Mode = 'oauth' | 'manual'
defineOptions({ inheritAttrs: false })
defineProps<{
  vendor: 'claude' | 'agy' | 'copilot'
  mode: Mode
  oneClickLabel: string
  manualLabel: string
  disabled?: boolean
  systemProxy?: boolean
}>()
const emit = defineEmits<{ change: [mode: Mode] }>()
const { t } = useI18n()
</script>
