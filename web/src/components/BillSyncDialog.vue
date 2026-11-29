<template>
  <el-dialog
    :model-value="open"
    :title="t('bills.sync.title')"
    width="min(580px, calc(100vw - 24px))"
    destroy-on-close
    @update:model-value="$emit('update:open', $event)"
  >
    <el-alert type="info" :closable="false" show-icon :title="t('bills.sync.alert', { timezone })" />
    <el-form label-position="top" class="sync-form" @submit.prevent="submit">
      <el-form-item :label="t('bills.sync.scope')"
        ><el-radio-group v-model="scope"
          ><el-radio-button value="selected">{{ t('bills.sync.scopeSelected') }}</el-radio-button
          ><el-radio-button value="all_linked">{{ t('bills.sync.scopeAll') }}</el-radio-button></el-radio-group
        ></el-form-item
      >
      <el-form-item v-if="scope === 'selected'" :label="t('bills.sync.accounts')"
        ><el-select v-model="ids" multiple filterable clearable :placeholder="t('bills.sync.selectAccounts')"
          ><el-option
            v-for="a in linkedAccounts"
            :key="a.id"
            :label="a.account + ' · ' + a.supplier_account_id"
            :value="a.id" /></el-select
      ></el-form-item>
      <el-form-item :label="t('bills.sync.billDates')"
        ><el-date-picker
          v-model="dates"
          type="daterange"
          value-format="YYYY-MM-DD"
          :clearable="false"
          :start-placeholder="t('platformBills.startDate')"
          :end-placeholder="t('platformBills.endDate')"
          :disabled-date="disabledDate"
      /></el-form-item>
      <p class="muted">
        {{ t('bills.sync.windowHint', { earliest: earliest, today: today, count: count }) }}
      </p>
      <el-alert v-if="error" :title="error" type="error" :closable="false" show-icon />
    </el-form>
    <template #footer
      ><el-button @click="$emit('update:open', false)">{{ t('common.cancel') }}</el-button
      ><el-button type="primary" :loading="busy" :disabled="!count" @click="submit">{{
        t('bills.sync.startSync')
      }}</el-button></template
    >
  </el-dialog>
</template>
<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { errorMessage } from '../api'
import { randomId } from '../utils/id'
import { billPost, businessDay, shiftBillDay, type BillAccount, type BillSelection } from '../bills-api'

const { t } = useI18n()
const props = defineProps<{ open: boolean; accounts: BillAccount[]; selection: BillSelection; timezone: string }>()
const emit = defineEmits<{ (event: 'update:open', value: boolean): void; (event: 'submitted', value: unknown): void }>()
let submissionKey = '',
  submissionPayload = ''
const scope = ref('selected'),
  ids = ref<string[]>([]),
  dates = ref<string[]>([]),
  busy = ref(false),
  error = ref('')
const linkedAccounts = computed(() => props.accounts.filter((a) => a.linked)),
  today = computed(() => businessDay(props.timezone)),
  earliest = computed(() => shiftBillDay(today.value, -90)),
  count = computed(() => (scope.value === 'all_linked' ? linkedAccounts.value.length : ids.value.length))
watch(
  () => props.open,
  (open) => {
    if (open) {
      submissionKey = ''
      submissionPayload = ''
      ids.value = props.selection.account_ids.filter((id) => linkedAccounts.value.some((a) => a.id === id))
      scope.value = ids.value.length ? 'selected' : 'all_linked'
      dates.value = [props.selection.from, props.selection.to]
      error.value = ''
    }
  },
)
function disabledDate(d: Date) {
  const day = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
  return day < earliest.value || day > today.value
}
async function submit() {
  error.value = ''
  if (
    dates.value.length !== 2 ||
    dates.value[0]! < earliest.value ||
    dates.value[1]! > today.value ||
    dates.value[0]! > dates.value[1]!
  ) {
    error.value = t('bills.validation.syncDateWindow')
    return
  }
  busy.value = true
  try {
    const payload = {
      ...props.selection,
      scope: scope.value,
      account_ids: scope.value === 'selected' ? [...ids.value].sort() : [],
      from: dates.value[0],
      to: dates.value[1],
    }
    const serialized = JSON.stringify(payload)
    if (serialized !== submissionPayload) {
      submissionKey = randomId()
      submissionPayload = serialized
    }
    const result = await billPost('/bills/sync', payload, submissionKey)
    emit('submitted', result)
    emit('update:open', false)
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    busy.value = false
  }
}
</script>
<style scoped>
.sync-form {
  margin-top: 20px;
}
.sync-form .el-select,
.sync-form .el-date-editor {
  width: 100%;
}
.sync-form p {
  line-height: 1.7;
}
</style>
