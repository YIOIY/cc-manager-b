<template>
  <el-dialog
    :model-value="modelValue"
    :title="
      t('components.platformProfile.title', {
        name: shortPlatformAlias(account?.platform?.alias) || account?.platform?.alias || account?.account || '',
      })
    "
    width="640px"
    destroy-on-close
    @update:model-value="emit('update:modelValue', $event)"
  >
    <p class="profile-dialog-lead">{{ t('components.platformProfile.lead') }}</p>
    <template v-if="step === 1">
      <el-form label-width="110px" @submit.prevent>
        <el-form-item :label="t('list.columns.plan')">
          <el-select v-model="form.plan" :placeholder="t('list.columns.plan')" filterable :loading="plansLoading">
            <el-option v-for="p in planOptions" :key="p.value" :label="p.label" :value="p.value" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('components.platformProfile.registerDate')"
          ><el-date-picker v-model="form.register_time" value-format="YYYY-MM-DD" placeholder="YYYY-MM-DD"
        /></el-form-item>
        <el-form-item :label="t('components.platformProfile.planStart')"
          ><el-date-picker v-model="form.plan_start_time" value-format="YYYY-MM-DD" placeholder="YYYY-MM-DD"
        /></el-form-item>
        <el-form-item :label="t('components.platformProfile.planEnd')"
          ><el-date-picker v-model="form.plan_end_time" value-format="YYYY-MM-DD" placeholder="YYYY-MM-DD"
        /></el-form-item>
        <el-form-item :label="t('list.columns.registerLocation')">
          <el-select
            v-model="form.register_location"
            filterable
            :placeholder="t('components.platformProfile.locationPlaceholder')"
          >
            <el-option
              v-for="code in registerLocations"
              :key="code"
              :label="`${locationLabel(code)} (${code})`"
              :value="code"
            />
          </el-select>
        </el-form-item>
        <template v-if="!isAgy && !isCopilot">
          <el-form-item :label="t('components.platformProfile.balance')"
            ><el-input-number v-model="balance" :min="0" :max="100" :precision="0" controls-position="right"
          /></el-form-item>
          <el-form-item :label="t('components.platformProfile.paymentMethod')"
            ><el-input v-model="form.payment_method" :placeholder="t('components.platformProfile.paymentPlaceholder')"
          /></el-form-item>
          <el-form-item :label="t('components.platformProfile.registerDevice')"
            ><el-input v-model="form.register_device" :placeholder="t('components.platformProfile.devicePlaceholder')"
          /></el-form-item>
          <el-form-item :label="t('components.platformProfile.rechargeDate')"
            ><el-date-picker
              v-model="form.recharge_time"
              value-format="YYYY-MM-DD"
              :placeholder="t('components.platformProfile.optionalDate')"
              clearable
          /></el-form-item>
          <el-form-item :label="t('components.platformProfile.warranty')"
            ><el-input v-model="form.warranty_period" :placeholder="t('components.platformProfile.optionalWarranty')"
          /></el-form-item>
        </template>
        <el-form-item :label="t('components.platformProfile.remark')"
          ><el-input v-model="form.remark" type="textarea" :rows="2"
        /></el-form-item>
        <el-form-item v-if="isOffline" :label="t('components.platformProfile.authJson')">
          <el-input
            v-model="authJsonText"
            data-platform-auth-json
            type="textarea"
            :rows="4"
            autocomplete="off"
            spellcheck="false"
            :placeholder="t('components.platformProfile.authJsonPlaceholder')"
          />
          <div class="profile-dialog-hint">{{ t('components.platformProfile.authJsonHint') }}</div>
        </el-form-item>
      </el-form>
      <div class="profile-dialog-tools">
        <el-button text type="primary" @click="fillFromLocal">{{
          t('components.platformProfile.fillFromLocal')
        }}</el-button>
        <span v-if="localFilled" class="profile-dialog-hint">{{ t('components.platformProfile.localFilled') }}</span>
      </div>
    </template>
    <template v-else>
      <table v-if="changes.length" class="profile-compare">
        <thead>
          <tr>
            <th>{{ t('components.platformProfile.colField') }}</th>
            <th>{{ t('components.platformProfile.colBefore') }}</th>
            <th>{{ t('components.platformProfile.colAfter') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="c in changes" :key="c.key" :data-compare="c.key">
            <td>{{ c.label }}</td>
            <td>{{ c.beforeLabel || t('components.platformProfile.empty') }}</td>
            <td>{{ c.afterLabel || t('components.platformProfile.empty') }}</td>
          </tr>
        </tbody>
      </table>
      <div v-else class="profile-dialog-hint">{{ t('components.platformProfile.noChanges') }}</div>
      <p v-if="changes.length" class="profile-dialog-hint">
        {{ t('components.platformProfile.irreversible') }}
      </p>
    </template>
    <el-alert v-if="conflict" :title="conflict" type="warning" :closable="false" show-icon />
    <ErrorNotice
      v-else-if="notice"
      :error="notice"
      :fallback="t('components.platformProfile.submitFailed')"
      closable
      @close="notice = null"
    />
    <template #footer>
      <el-button @click="emit('update:modelValue', false)">{{ t('common.cancel') }}</el-button>
      <el-button v-if="step === 2" @click="step = 1">{{ t('common.back') }}</el-button>
      <el-button v-if="step === 1" type="primary" @click="review">{{ t('common.next') }}</el-button>
      <el-button v-else type="primary" :loading="saving" :disabled="!changes.length || !!conflict" @click="submit">{{
        t('components.platformProfile.submit')
      }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, ApiError } from '../api'
import ErrorNotice from './ErrorNotice.vue'
import type { Choice } from '../list-model'
import type { Account, PlatformProfileResult } from '../types/api'
import { locationLabel, shortPlatformAlias } from '../model/platform-card'
import { REGISTER_LOCATIONS } from '../model/register-location'
import { parseAgyAuthJson, parseCopilotAuthJson } from '../model/account-form'

const { t } = useI18n()
const registerLocations = REGISTER_LOCATIONS

const props = defineProps<{ modelValue: boolean; account: Account | null }>()
const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  saved: [result: PlatformProfileResult]
  conflict: []
}>()

const commonFields = ['plan', 'register_time', 'plan_start_time', 'plan_end_time', 'register_location'] as const
const claudeFields = ['balance', 'payment_method', 'register_device', 'recharge_time', 'warranty_period'] as const
const fieldOrder = [...commonFields, ...claudeFields, 'remark'] as const
type ProfileForm = Record<(typeof fieldOrder)[number], string>
const isAgy = computed(
  () => props.account?.vendor === 'agy' || props.account?.platform?.provider?.trim().toLowerCase() === 'agy',
)
const isCopilot = computed(
  () => props.account?.vendor === 'copilot' || props.account?.platform?.provider?.trim().toLowerCase() === 'copilot',
)
const isOffline = computed(
  () =>
    String(props.account?.platform?.status || props.account?.platform_status || '')
      .trim()
      .toLowerCase() === 'offline',
)
const editableFields = computed(() =>
  isAgy.value || isCopilot.value ? ([...commonFields, 'remark'] as const) : fieldOrder,
)

function fieldLabel(key: (typeof fieldOrder)[number]): string {
  const map: Record<(typeof fieldOrder)[number], string> = {
    plan: t('list.columns.plan'),
    register_time: t('components.platformProfile.registerDate'),
    plan_start_time: t('components.platformProfile.planStart'),
    plan_end_time: t('components.platformProfile.planEnd'),
    register_location: t('list.columns.registerLocation'),
    balance: t('components.platformProfile.balance'),
    payment_method: t('components.platformProfile.paymentMethod'),
    register_device: t('components.platformProfile.registerDevice'),
    recharge_time: t('components.platformProfile.rechargeDate'),
    warranty_period: t('components.platformProfile.warranty'),
    remark: t('components.platformProfile.remark'),
  }
  return map[key]
}

const blank = (): ProfileForm => ({
  plan: '',
  register_time: '',
  plan_start_time: '',
  plan_end_time: '',
  register_location: '',
  balance: '',
  payment_method: '',
  register_device: '',
  recharge_time: '',
  warranty_period: '',
  remark: '',
})

function snapshotOf(account: Account | null): ProfileForm {
  const p = account?.platform
  if (!p) return blank()
  return {
    plan: p.profile.plan,
    register_time: p.profile.register_time,
    plan_start_time: p.profile.plan_start_time,
    plan_end_time: p.profile.plan_end_time,
    register_location: p.profile.register_location,
    balance: p.profile.balance,
    payment_method: p.profile.payment_method,
    register_device: p.profile.register_device,
    recharge_time: p.profile.recharge_time,
    warranty_period: p.profile.warranty_period,
    remark: p.remark || '',
  }
}

const step = ref<1 | 2>(1)
const base = ref<ProfileForm>(blank())
const form = ref<ProfileForm>(blank())
const authJsonText = ref('')
const parsedAuthJson = ref<Record<string, unknown> | null>(null)
const saving = ref(false)
const notice = ref<unknown | null>(null)
const conflict = ref('')
const localFilled = ref(false)
const catalogPlans = ref<Choice[]>([])
const plansLoading = ref(false)

const balance = computed({
  get: () => (form.value.balance === '' ? undefined : Number(form.value.balance)),
  set: (v: number | undefined) => {
    form.value.balance = v === undefined || v === null || Number.isNaN(v) ? '' : String(v)
  },
})

function linkedConnectionId(account: Account | null): string {
  return (
    account?.platform_links?.find((l) => l.ingestion_state === 'accepted')?.connection_id ||
    account?.platform_links?.[0]?.connection_id ||
    ''
  )
}

const planOptions = computed(() => {
  const current = base.value.plan
  if (!current || catalogPlans.value.some((p) => p.value === current)) return catalogPlans.value
  return [{ label: current, value: current }, ...catalogPlans.value]
})

async function loadPlans(connectionId: string) {
  catalogPlans.value = []
  if (!connectionId) return
  plansLoading.value = true
  try {
    const vendor = isAgy.value ? 'agy' : isCopilot.value ? 'copilot' : 'claude'
    const res = await api<Choice[]>(
      '/platform-connections/' + encodeURIComponent(connectionId) + '/models?vendor=' + vendor,
    )
    catalogPlans.value = res.data || []
  } catch (e) {
    notice.value = e
  } finally {
    plansLoading.value = false
  }
}

const valueOf = (k: (typeof fieldOrder)[number]) => String(form.value[k] ?? '').trim()

function displayValue(key: (typeof fieldOrder)[number], value: string): string {
  if (key === 'register_location' && value) return `${locationLabel(value)} (${value})`
  return value
}

const profileChanges = computed(() =>
  editableFields.value
    .filter((k) => valueOf(k) !== base.value[k])
    .map((k) => {
      const before = base.value[k]
      const after = valueOf(k)
      return {
        key: k,
        label: fieldLabel(k),
        // Keep raw codes for submit; format only for the review table.
        before,
        after,
        beforeLabel: displayValue(k, before),
        afterLabel: displayValue(k, after),
      }
    }),
)

const changes = computed(() => {
  const list: Array<{
    key: string
    label: string
    before: string
    after: string
    beforeLabel: string
    afterLabel: string
  }> = [...profileChanges.value]
  if (isOffline.value && authJsonText.value.trim()) {
    list.push({
      key: 'auth_json',
      label: t('components.platformProfile.authJson'),
      before: '',
      after: '[auth_json]',
      beforeLabel: t('components.platformProfile.authJsonKeep'),
      afterLabel: t('components.platformProfile.authJsonReplace'),
    })
  }
  return list
})

function parseOfflineAuthJson(rawText: string): Record<string, unknown> {
  if (isCopilot.value) {
    return parseCopilotAuthJson(rawText) as unknown as Record<string, unknown>
  }
  if (isAgy.value) {
    return parseAgyAuthJson(rawText).auth as unknown as Record<string, unknown>
  }
  let parsed: unknown
  try {
    parsed = JSON.parse(rawText)
  } catch {
    throw new Error(t('components.platformProfile.authJsonInvalid'))
  }
  if (Array.isArray(parsed)) parsed = parsed[0]
  if (!parsed || typeof parsed !== 'object') {
    throw new Error(t('components.platformProfile.authJsonInvalid'))
  }
  const rec = parsed as Record<string, unknown>
  const obj =
    typeof rec.auth_json === 'string'
      ? (JSON.parse(rec.auth_json) as unknown)
      : rec.auth_json && typeof rec.auth_json === 'object' && !Array.isArray(rec.auth_json)
        ? rec.auth_json
        : rec
  if (!obj || typeof obj !== 'object' || Array.isArray(obj)) {
    throw new Error(t('components.platformProfile.authJsonInvalid'))
  }
  return obj as Record<string, unknown>
}

watch(
  () => props.modelValue,
  (open) => {
    if (!open) return
    step.value = 1
    notice.value = null
    conflict.value = ''
    localFilled.value = false
    authJsonText.value = ''
    parsedAuthJson.value = null
    base.value = snapshotOf(props.account)
    form.value = { ...base.value }
    void loadPlans(linkedConnectionId(props.account))
  },
  { immediate: true },
)

function fillFromLocal() {
  const a = props.account
  if (!a) return
  form.value.plan = a.plan || form.value.plan
  form.value.register_time = a.register_time || form.value.register_time
  form.value.plan_start_time = a.plan_start_time || form.value.plan_start_time
  form.value.plan_end_time = a.plan_end_time || form.value.plan_end_time
  form.value.register_location = a.register_location || form.value.register_location
  localFilled.value = true
}

function review() {
  notice.value = null
  parsedAuthJson.value = null
  const raw = authJsonText.value.trim()
  if (isOffline.value && raw) {
    try {
      parsedAuthJson.value = parseOfflineAuthJson(raw)
    } catch (e) {
      notice.value = e
      return
    }
  }
  step.value = 2
}

async function submit() {
  if (saving.value || !props.account || !changes.value.length) return
  saving.value = true
  notice.value = null
  conflict.value = ''
  const body: Record<string, unknown> = {
    changes: Object.fromEntries(profileChanges.value.map((c) => [c.key, c.after])),
    base: Object.fromEntries(editableFields.value.map((k) => [k, base.value[k]])),
  }
  if (isOffline.value && parsedAuthJson.value) {
    body.auth_json = parsedAuthJson.value
  }
  try {
    const res = await api<PlatformProfileResult>('/accounts/' + props.account.id + '/platform-profile', {
      method: 'POST',
      body: JSON.stringify(body),
    })
    emit('update:modelValue', false)
    emit('saved', res.data)
  } catch (e) {
    if (e instanceof ApiError && e.status === 409) {
      conflict.value = t('components.platformProfile.conflict')
      emit('conflict')
    } else {
      notice.value = e
    }
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.profile-dialog-lead {
  margin: 0 0 14px;
  font-size: 12px;
  line-height: 1.6;
  color: var(--text-secondary, #606266);
}
.profile-dialog-tools {
  display: flex;
  align-items: center;
  gap: 10px;
  margin-left: 110px;
}
.profile-dialog-hint {
  font-size: 12px;
  color: var(--text-tertiary, #909399);
}
.profile-compare {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}
.profile-compare th,
.profile-compare td {
  padding: 8px 10px;
  text-align: left;
  border-bottom: 1px solid var(--line-tint, #eef2f2);
  vertical-align: top;
  word-break: break-all;
}
.profile-compare th {
  font-size: 12px;
  color: var(--text-tertiary, #909399);
  font-weight: 600;
}
.profile-compare td:nth-child(2) {
  color: var(--text-secondary, #606266);
}
.profile-compare td:nth-child(3) {
  color: var(--accent-deep, #004fb3);
  font-weight: 600;
}
.profile-compare + .profile-dialog-hint {
  display: block;
  margin-top: 10px;
}
</style>
