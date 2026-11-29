<template>
  <el-dialog
    :model-value="modelValue"
    :title="t('components.assignUser.title')"
    width="440px"
    destroy-on-close
    :close-on-click-modal="!busy"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <p v-if="resourceLabel" class="assign-target">
      {{ t('components.assignUser.intro', { name: resourceLabel }) }}
      <template v-if="endpoint === '/accounts'">{{ t('components.assignUser.accountProxyNote') }}</template>
    </p>
    <el-form label-position="top" :disabled="busy" @submit.prevent="submit">
      <el-form-item :label="t('components.assignUser.owner')">
        <el-select
          v-model="userId"
          filterable
          clearable
          :placeholder="t('components.assignUser.placeholder')"
          style="width: 100%"
          :loading="loading"
        >
          <el-option v-for="u in enabledUsers" :key="u.id" :label="optionLabel(u)" :value="u.id" />
        </el-select>
      </el-form-item>
      <el-alert v-if="error" :title="error" type="error" :closable="false" show-icon />
    </el-form>
    <template #footer>
      <el-button :disabled="busy" @click="emit('update:modelValue', false)">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="busy" :disabled="loading || !listReady" @click="submit">{{
        t('components.assignUser.save')
      }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, errorMessage } from '../api'
import type { User } from '../types/api'

const { t } = useI18n()

const props = defineProps<{
  modelValue: boolean
  /** API path prefix without trailing slash, e.g. /accounts or /proxies */
  endpoint: string
  resourceId: string
  resourceLabel?: string
  currentUserId?: string
}>()
export type AssignResult = {
  userId: string
  message?: string
  proxy_action?: string
}

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  assigned: [result: AssignResult]
}>()

const users = ref<User[]>([])
const userId = ref(props.currentUserId || '')
const loading = ref(false)
const listReady = ref(false)
const busy = ref(false)
const error = ref('')
const enabledUsers = computed(() => users.value.filter((u) => u.enabled))

function optionLabel(u: User) {
  const nick = (u.nickname || '').trim()
  return nick && nick !== u.username ? `${nick}（${u.username}）` : u.username
}

function resetForm() {
  userId.value = props.currentUserId || ''
  error.value = ''
  listReady.value = false
}

async function loadUsers() {
  loading.value = true
  error.value = ''
  try {
    const res = await api<User[]>('/users')
    users.value = res.data
    listReady.value = true
  } catch (e) {
    error.value = errorMessage(e, t('components.assignUser.loadUsersFailed'))
    users.value = []
    listReady.value = false
  } finally {
    loading.value = false
  }
}

watch(
  () => props.modelValue,
  (open) => {
    if (!open) return
    resetForm()
    void loadUsers()
  },
  { immediate: true },
)

async function submit() {
  if (!props.resourceId || busy.value || loading.value || !listReady.value) return
  busy.value = true
  error.value = ''
  try {
    const res = await api<{
      message?: string
      proxy_action?: string
      created_by_user_id?: string
    }>(props.endpoint + '/' + props.resourceId + '/assign', {
      method: 'POST',
      body: JSON.stringify({ user_id: userId.value }),
    })
    emit('update:modelValue', false)
    emit('assigned', {
      userId: userId.value,
      message: res.data.message,
      proxy_action: res.data.proxy_action,
    })
  } catch (e) {
    error.value = errorMessage(e, t('components.assignUser.assignFailed'))
  } finally {
    busy.value = false
  }
}
</script>

<style scoped>
.assign-target {
  margin: 0 0 14px;
  color: var(--text-secondary, #606266);
  font-size: 13px;
  line-height: 1.6;
}
.assign-target strong {
  color: var(--ink-soft, #303133);
}
</style>
