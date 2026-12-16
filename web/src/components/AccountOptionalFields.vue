<template>
  <details class="account-optional-section">
    <summary>
      <span class="account-optional-icon"><Plus :size="15" /></span
      ><strong>{{ t('components.accountOptional.title') }}</strong
      ><span>{{
        isCopilot
          ? t('components.accountOptional.copilotSub')
          : isAgy
            ? t('components.accountOptional.agySub')
            : t('components.accountOptional.sub')
      }}</span
      ><ChevronDown :size="16" />
    </summary>
    <div class="account-optional-body">
      <div v-if="!isCopilot" class="form-grid two">
        <el-form-item v-if="!isAgy" :label="t('components.accountOptional.balance')"
          ><el-input-number v-model="edit.balance" :min="0" :max="100" placeholder="0–100"
        /></el-form-item>
        <el-form-item :label="t('components.accountOptional.tags')">
          <el-select
            v-model="edit.tags"
            multiple
            :multiple-limit="1"
            clearable
            :placeholder="t('components.accountOptional.tagsPlaceholder')"
          >
            <el-option :label="t('components.accountOptional.tagFast')" value="速刷coding" /><el-option
              :label="t('components.accountOptional.tagSlow')"
              value="coding"
            />
          </el-select>
        </el-form-item>
        <template v-if="!isAgy">
          <el-form-item :label="t('components.accountOptional.payment')">
            <el-select v-model="edit.payment_method" clearable :placeholder="t('components.accountOptional.optional')">
              <el-option v-for="p in paymentMethods" :key="p.value" :label="p.label" :value="p.value" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('components.accountOptional.device')">
            <el-select v-model="edit.register_device" clearable :placeholder="t('components.accountOptional.optional')">
              <el-option v-for="device in ['Mac', 'Windows', 'Linux']" :key="device" :label="device" :value="device" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('components.accountOptional.recharge')"
            ><el-date-picker
              v-model="edit.recharge_time"
              value-format="YYYY-MM-DD"
              :placeholder="t('components.accountOptional.optionalDate')"
          /></el-form-item>
          <el-form-item :label="t('components.accountOptional.warranty')">
            <el-select v-model="edit.warranty_period" clearable :placeholder="t('components.accountOptional.optional')">
              <el-option
                v-for="days in [1, 7, 30]"
                :key="days"
                :label="t('components.accountOptional.days', { n: days })"
                :value="days"
              />
            </el-select>
          </el-form-item>
        </template>
      </div>
      <el-form-item :label="t('components.accountOptional.remark')"
        ><el-input
          v-model="edit.remark"
          type="textarea"
          :rows="2"
          :placeholder="t('components.accountOptional.remarkPlaceholder')"
      /></el-form-item>
    </div>
  </details>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Plus, ChevronDown } from 'lucide-vue-next'
import type { AccountForm } from '../model/account-form'

const { t } = useI18n()
const props = withDefaults(defineProps<{ vendor?: 'claude' | 'agy' | 'copilot' }>(), { vendor: 'claude' })
const isAgy = computed(() => props.vendor === 'agy')
const isCopilot = computed(() => props.vendor === 'copilot')
const edit = defineModel<AccountForm>({ required: true })
const paymentMethods = computed(() => [
  { label: t('components.accountOptional.paymentPhysical'), value: 'physical_credit_card' },
  { label: t('components.accountOptional.paymentVirtual'), value: 'virtual_credit_card' },
  { label: 'PayPal', value: 'paypal' },
  { label: 'Apple Pay', value: 'apple_pay' },
  { label: 'Google Pay', value: 'google_pay' },
  { label: t('components.accountOptional.paymentThirdParty'), value: 'third_party_payment' },
])
</script>
