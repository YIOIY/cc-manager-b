<template>
  <el-dialog
    :model-value="modelValue"
    :title="t('components.changePassword.title')"
    width="440px"
    :close-on-click-modal="!busy"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <el-form label-position="top" :disabled="busy" @submit.prevent="submit">
      <el-form-item :label="t('components.changePassword.current')" required>
        <el-input v-model="current" type="password" show-password autocomplete="current-password" />
      </el-form-item>
      <el-form-item :label="t('components.changePassword.newPassword')" required :error="mismatch">
        <el-input
          v-model="next"
          type="password"
          show-password
          autocomplete="new-password"
          :placeholder="t('users.passwordMin')"
        />
      </el-form-item>
      <el-form-item :label="t('components.changePassword.confirm')" required>
        <el-input v-model="confirm" type="password" show-password autocomplete="new-password" />
      </el-form-item>
      <el-alert v-if="error" :title="error" type="error" :closable="false" show-icon />
      <p class="field-hint">{{ t('components.changePassword.hint') }}</p>
    </el-form>
    <template #footer>
      <el-button :disabled="busy" @click="emit('update:modelValue', false)">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="busy" :disabled="!ready" @click="submit">{{
        t('shell.changePassword')
      }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useSession } from '../composables/useSession'

const { t } = useI18n()
const props = defineProps<{ modelValue: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [value: boolean]; changed: [] }>()
const { changePassword, errorMessage } = useSession()
const current = ref('')
const next = ref('')
const confirm = ref('')
const busy = ref(false)
const error = ref('')
const mismatch = computed(() => (next.value && next.value.length < 12 ? t('components.changePassword.minLength') : ''))
const ready = computed(() => !!current.value && next.value.length >= 12 && next.value === confirm.value)

watch(
  () => props.modelValue,
  (open) => {
    if (open) {
      current.value = next.value = confirm.value = ''
      error.value = ''
    }
  },
)
async function submit() {
  if (!ready.value || busy.value) return
  busy.value = true
  error.value = ''
  try {
    await changePassword(current.value, next.value)
    emit('update:modelValue', false)
    emit('changed')
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    busy.value = false
  }
}
</script>
