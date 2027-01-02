<template>
  <div class="bills-workspace">
    <section class="panel bill-query-panel">
      <div class="bill-query-heading">
        <div class="bill-query-title">
          <span class="bill-query-icon"><ReceiptText :size="22" /></span>
          <div>
            <h2>{{ t('platformBills.sectionTitle') }}</h2>
          </div>
        </div>
        <div class="bill-range-presets" role="group" :aria-label="t('platformBills.datePresetsAria')">
          <button
            v-for="days in [1, 7, 30, 90]"
            :key="days"
            type="button"
            :class="{ 'is-active': rangeIs(days) }"
            :aria-pressed="rangeIs(days)"
            :disabled="loading"
            @click="quickRange(days)"
          >
            {{ days === 1 ? t('platformBills.today') : t('platformBills.lastNDays', { n: days }) }}
          </button>
        </div>
      </div>
      <form class="bill-summary-form" @submit.prevent="runQuery">
        <div class="bill-main-filters">
          <div class="bill-field">
            <label for="bill-connection">{{ t('platformBills.platformConnection') }} <span>*</span></label
            ><el-select
              id="bill-connection"
              v-model="connectionId"
              :disabled="loading || initializing"
              :placeholder="t('platformBills.selectEnabledPlatform')"
              filterable
              ><el-option
                v-for="c in connections"
                :key="c.id"
                :label="c.name + (c.enabled ? '' : t('platformBills.connectionDisabled'))"
                :value="c.id"
                :disabled="!c.enabled"
            /></el-select>
          </div>
          <div class="bill-field">
            <label for="bill-dates"
              >{{ t('platformBills.queryDates') }} <span>*</span
              ><small>{{ t('platformBills.includesEndDates') }}</small></label
            ><el-date-picker
              id="bill-dates"
              v-model="dates"
              type="daterange"
              value-format="YYYY-MM-DD"
              :clearable="false"
              :disabled="loading"
              :disabled-date="disabledDate"
              :start-placeholder="t('platformBills.startDate')"
              :end-placeholder="t('platformBills.endDate')"
              :range-separator="t('common.to')"
            />
          </div>
        </div>
        <div class="bill-field bill-account-field">
          <div class="bill-account-label">
            <label for="bill-accounts"
              >{{ t('platformBills.queryAccounts') }} <span>*</span
              ><small>{{ t('platformBills.selectedCount', { n: accountIds.length }) }}</small></label
            >
            <div>
              <button
                type="button"
                :disabled="loading || accountsLoading || !eligibleAccounts.length || eligibleAccounts.length > 100"
                @click="selectAll"
              >
                {{ t('platformBills.selectAll', { n: eligibleAccounts.length }) }}</button
              ><button type="button" :disabled="loading || !accountIds.length" @click="accountIds = []">
                {{ t('platformBills.clear') }}
              </button>
            </div>
          </div>
          <el-select
            id="bill-accounts"
            v-model="accountIds"
            multiple
            :multiple-limit="100"
            collapse-tags
            collapse-tags-tooltip
            :max-collapse-tags="3"
            filterable
            clearable
            :loading="accountsLoading"
            :disabled="loading || !connectionId || accountsLoading"
            :placeholder="t('platformBills.accountPlaceholder')"
            ><el-option
              class="bill-account-choice"
              v-for="a in eligibleAccounts"
              :key="a.id"
              :label="accountLabel(a)"
              :value="a.supplier_account_id"
              ><div class="bill-account-option">
                <span>{{ shortPlatformAlias(a.alias) || a.alias || a.account }}</span
                ><small
                  >{{ a.alias ? a.account + ' · ' : '' }}{{ t('platformBills.deliveryId') }}
                  {{ a.supplier_account_id }}</small
                >
              </div></el-option
            ></el-select
          >
          <p class="bill-field-hint">
            {{ t('platformBills.accountHint')
            }}<span v-if="eligibleAccounts.length > 100">{{ t('platformBills.manyAccountsHint') }}</span>
          </p>
        </div>
        <div v-if="!enabledConnections.length && !initializing" class="bill-setup-notice">
          <Info :size="17" /><span>{{ t('platformBills.configureConnection') }}</span
          ><el-button text type="primary" @click="$emit('configure')"
            >{{ t('platformBills.goToSettings') }} <ArrowUpRight :size="14"
          /></el-button>
        </div>
        <div v-else-if="connectionId && !accountsLoading && !eligibleAccounts.length" class="bill-setup-notice">
          <Info :size="17" /><span>{{ t('platformBills.noEligibleAccounts') }}</span
          ><el-button text type="primary" @click="$emit('manage-accounts')"
            >{{ t('platformBills.accountManagement') }} <ArrowUpRight :size="14"
          /></el-button>
        </div>
        <el-alert v-if="error" class="bill-error" :title="error" type="error" show-icon :closable="false" />
        <div class="bill-query-footer">
          <div>
            <CalendarDays :size="15" /><span
              >{{ t('platformBills.earliestStart', { day: earliestDay })
              }}<small
                >{{ t('platformBills.bizTimezone') }}
                {{ currentConnection?.timezone || t('platformBills.timezonePending') }}</small
              ></span
            >
          </div>
          <el-button type="primary" native-type="submit" :loading="loading" :disabled="!canQuery"
            ><Search v-if="!loading" :size="16" />{{
              loading ? t('platformBills.querying') : t('platformBills.queryBills')
            }}</el-button
          >
        </div>
      </form>
    </section>

    <div v-if="result" class="bill-result-context">
      <div>
        <span class="bill-result-dot" /><strong
          >{{ result.range.start_ds }}<span>—</span>{{ result.range.end_ds }}</strong
        ><span>{{ t('platformBills.actualRange') }}</span>
      </div>
      <span>{{ t('platformBills.queriedAt', { time: displayTime(result.queried_at) }) }}</span>
    </div>
    <el-alert
      v-if="result && dirty"
      class="bill-result-notice"
      :title="t('platformBills.staleResult')"
      type="info"
      show-icon
      :closable="false"
    />
    <el-alert
      v-if="result?.range_adjusted"
      class="bill-result-notice"
      :title="
        t('platformBills.rangeAdjusted', {
          reqStart: result.requested_range.start_ds,
          reqEnd: result.requested_range.end_ds,
        })
      "
      type="warning"
      show-icon
      :closable="false"
    />
    <section class="bill-summary" :aria-label="t('platformBills.summaryAria')">
      <div class="panel bill-cost-summary">
        <div>
          <span class="bill-stat-icon"><Wallet :size="18" /></span
          ><small>{{
            result?.totals.is_partial ? t('platformBills.partialTotal') : t('platformBills.platformTotal')
          }}</small>
        </div>
        <strong>{{ formatBillUsd(result?.totals.cost_usd) }}</strong>
        ><span>{{
          result
            ? t('platformBills.returnedAccounts', {
                returned: result.returned_count,
                total: result.account_count,
              })
            : error
              ? t('platformBills.queryIncomplete')
              : t('platformBills.pickAccountsAndDates')
        }}</span>
      </div>
      <div class="panel">
        <div>
          <span class="bill-stat-icon"><Activity :size="18" /></span
          ><small>{{ t('platformBills.requestCountTotal') }}</small>
        </div>
        <strong>{{ formatBillCount(result?.totals.request_count) }}</strong
        ><span>{{
          result
            ? t('platformBills.rangeRequestTotal')
            : error
              ? t('platformBills.queryIncomplete')
              : t('platformBills.notQueriedYet')
        }}</span>
      </div>
      <div class="panel bill-token-summary">
        <div>
          <span class="bill-stat-icon"><Layers3 :size="18" /></span
          ><small>{{ t('platformBills.tokenUsageTotal') }}</small>
        </div>
        <div class="bill-token-pair">
          <span
            ><small>{{ t('platformBills.input') }}</small
            ><b>{{ formatBillCount(result?.totals.prompt_tokens) }}</b></span
          ><i /><span
            ><small>{{ t('platformBills.output') }}</small
            ><b>{{ formatBillCount(result?.totals.completion_tokens) }}</b></span
          >
        </div>
        <span
          >{{ t('platformBills.cacheRead') }} {{ formatBillCount(result?.totals.cache_read_input_tokens) }}<em>·</em
          >{{ t('platformBills.cacheWrite') }} {{ formatBillCount(result?.totals.cache_write_input_tokens) }}</span
        >
      </div>
    </section>
    <div v-if="result && !result.complete" class="bill-partial-notice">
      <Info :size="18" />
      <div>
        <strong>{{
          result.returned_count ? t('platformBills.partialSomeTitle') : t('platformBills.partialNoneTitle')
        }}</strong>
        <p>
          {{
            t('platformBills.partialBody', {
              returned: result.returned_count,
              noData: result.no_data_count ? t('platformBills.noDataSuffix', { n: result.no_data_count }) : '',
              invalid: result.invalid_count ? t('platformBills.invalidSuffix', { n: result.invalid_count }) : '',
              partialNote: result.returned_count
                ? t('platformBills.partialNoteSome')
                : t('platformBills.partialNoteNone'),
            })
          }}
        </p>
      </div>
    </div>

    <section class="panel bill-table-panel">
      <div class="bill-table-heading">
        <div>
          <span class="bill-table-icon"><ListFilter :size="18" /></span>
          <h2>{{ t('platformBills.tableTitle') }}</h2>
          <span v-if="result" class="bill-result-count">{{
            t('platformBills.accountCount', { n: result.account_count })
          }}</span>
        </div>
        <span>{{ t('platformBills.currencyUsd') }}</span>
      </div>
      <el-table :data="pagedRows" v-loading="loading" row-key="account_id" class="bill-summary-table">
        <el-table-column :label="t('platformBills.colAccount')" min-width="245"
          ><template #default="{ row }"
            ><strong class="bill-account-name">{{ shortPlatformAlias(row.alias) || row.alias || row.account }}</strong>
            <div v-if="row.alias" class="bill-secondary">{{ row.account }}</div></template
          ></el-table-column
        >
        <el-table-column :label="t('platformBills.colDeliveryId')" width="105"
          ><template #default="{ row }"
            ><span class="bill-delivery-id">{{ row.supplier_account_id }}</span></template
          ></el-table-column
        >
        <el-table-column
          v-for="column in tokenColumns"
          :key="column.key"
          :label="column.label"
          :min-width="column.width"
          align="right"
          class-name="bill-number-column"
          ><template #default="{ row }">{{ formatBillCount(row[column.key]) }}</template></el-table-column
        >
        <el-table-column :label="t('platformBills.colSpendUsd')" min-width="135" align="right"
          ><template #default="{ row }"
            ><span class="bill-cost-cell">{{ formatBillUsd(row.cost_usd) }}</span></template
          ></el-table-column
        >
        <el-table-column :label="t('platformBills.colReturnState')" width="108" fixed="right"
          ><template #default="{ row }"
            ><el-tag :type="summaryStateMeta(row.state as SummaryStateKey).tone" effect="light">{{
              summaryStateMeta(row.state as SummaryStateKey).label
            }}</el-tag></template
          ></el-table-column
        >
        <template #empty
          ><div class="bill-empty-state">
            <span><ReceiptText :size="29" :stroke-width="1.4" /></span
            ><strong>{{
              loading
                ? t('platformBills.emptyQuerying')
                : error
                  ? t('platformBills.emptyError')
                  : t('platformBills.emptyIdle')
            }}</strong>
          </div></template
        >
      </el-table>
      <div class="bill-table-footer">
        <span><Info :size="13" />{{ t('platformBills.tableFooter') }}</span
        ><el-pagination
          v-if="result && result.items.length > 10"
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :page-sizes="[10, 20, 50, 100]"
          :total="result.items.length"
          layout="sizes, prev, pager, next"
          small
        />
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getLocale } from '../i18n'

const { t } = useI18n()
import { api, errorMessage } from '../api'
import { billGet, billPost, businessDay, shiftBillDay, formatBillCount, type BillConnection } from '../bills-api'
import { formatUsd } from '../model/money'

function formatBillUsd(value: string | null | undefined) {
  if (value == null || value === '') return '—'
  return formatUsd(value)
}
import {
  eligibleBillAccount,
  summaryValidation,
  summaryStateMeta,
  type SummaryAccount,
  type SummaryResult,
  type SummaryStateKey,
} from '../bill-summary'
import { shortPlatformAlias } from '../model/platform-card'
import {
  Search,
  ReceiptText,
  Info,
  ArrowUpRight,
  CalendarDays,
  Wallet,
  Activity,
  Layers3,
  ListFilter,
} from 'lucide-vue-next'
const props = defineProps<{ owner_user_id?: string }>()
const ownerParam = computed(() =>
  props.owner_user_id ? 'owner_user_id=' + encodeURIComponent(props.owner_user_id) : '',
)
defineEmits<{ (event: 'configure'): void; (event: 'manage-accounts'): void }>()

const connections = ref<BillConnection[]>([]),
  connectionId = ref(''),
  accounts = ref<SummaryAccount[]>([]),
  accountIds = ref<string[]>([]),
  dates = ref<string[]>([]),
  result = ref<SummaryResult>(),
  initializing = ref(true),
  accountsLoading = ref(false),
  loading = ref(false),
  error = ref(''),
  page = ref(1),
  pageSize = ref(20),
  lastSelection = ref('')
let sequence = 0,
  stopped = false
const currentConnection = computed(() => connections.value.find((c) => c.id === connectionId.value)),
  enabledConnections = computed(() => connections.value.filter((c) => c.enabled)),
  eligibleAccounts = computed(() => accounts.value.filter(eligibleBillAccount))
const today = computed(() => {
    try {
      return businessDay(currentConnection.value?.timezone || 'Asia/Shanghai')
    } catch {
      return businessDay('Asia/Shanghai')
    }
  }),
  earliestDay = computed(() => shiftBillDay(today.value, -90))
const validTimezone = computed(() => {
  try {
    return (
      !!currentConnection.value?.timezone &&
      currentConnection.value.timezone !== 'Local' &&
      !!businessDay(currentConnection.value.timezone)
    )
  } catch {
    return false
  }
})
const canQuery = computed(
  () =>
    !!currentConnection.value?.enabled &&
    validTimezone.value &&
    !!accountIds.value.length &&
    !accountsLoading.value &&
    !initializing.value,
)
const selectionKey = computed(() => JSON.stringify([connectionId.value, [...accountIds.value].sort(), dates.value])),
  dirty = computed(() => !!result.value && selectionKey.value !== lastSelection.value)
const pagedRows = computed(
  () => result.value?.items.slice((page.value - 1) * pageSize.value, page.value * pageSize.value) || [],
)
const tokenColumns = computed(() => [
  { key: 'request_count', label: t('platformBills.colRequestCount'), width: 110 },
  { key: 'prompt_tokens', label: t('platformBills.colPromptTokens'), width: 135 },
  { key: 'completion_tokens', label: t('platformBills.colCompletionTokens'), width: 135 },
  { key: 'cache_read_input_tokens', label: t('platformBills.colCacheRead'), width: 150 },
  { key: 'cache_write_input_tokens', label: t('platformBills.colCacheWrite'), width: 150 },
])
function accountLabel(a: SummaryAccount) {
  const alias = shortPlatformAlias(a.alias) || a.alias
  return (alias ? alias + ' · ' : '') + a.account + ' · ' + a.supplier_account_id
}
function displayTime(value: string) {
  return new Date(value).toLocaleString(getLocale(), {
    timeZone: result.value?.timezone || 'Asia/Shanghai',
    hour12: false,
  })
}
function disabledDate(value: Date) {
  const day = [
    value.getFullYear(),
    String(value.getMonth() + 1).padStart(2, '0'),
    String(value.getDate()).padStart(2, '0'),
  ].join('-')
  return day < earliestDay.value
}
function quickRange(days: number) {
  dates.value = [shiftBillDay(today.value, -days + 1), today.value]
  error.value = ''
}
function rangeIs(days: number) {
  return dates.value?.[0] === shiftBillDay(today.value, -days + 1) && dates.value?.[1] === today.value
}
function selectAll() {
  if (eligibleAccounts.value.length <= 100) accountIds.value = eligibleAccounts.value.map((a) => a.supplier_account_id)
}
async function runQuery() {
  if (loading.value) return
  error.value = summaryValidation(connectionId.value, accountIds.value, dates.value || [], today.value)
  if (error.value) return
  if (!validTimezone.value) {
    error.value = t('platformBills.invalidTimezone')
    return
  }
  const request = ++sequence,
    key = selectionKey.value
  loading.value = true
  result.value = undefined
  page.value = 1
  try {
    const value = await billPost<SummaryResult>('/bills/summary' + (ownerParam.value ? '?' + ownerParam.value : ''), {
      connection_id: connectionId.value,
      account_ids: accountIds.value.map(Number),
      start_ds: dates.value[0],
      end_ds: dates.value[1],
    })
    if (!stopped && request === sequence) {
      result.value = value
      lastSelection.value = key
    }
  } catch (e) {
    if (!stopped && request === sequence) error.value = errorMessage(e)
  } finally {
    if (request === sequence) loading.value = false
  }
}
watch([connectionId, ownerParam], async ([conn], [previous]) => {
  const request = ++sequence
  result.value = undefined
  accounts.value = []
  accountIds.value = []
  error.value = ''
  loading.value = false
  page.value = 1
  if (conn !== previous) quickRange(30)
  if (!conn) return
  accountsLoading.value = true
  try {
    const value = await billGet<SummaryAccount[]>(
      '/bills/accounts?connection_id=' + encodeURIComponent(conn) + (ownerParam.value ? '&' + ownerParam.value : ''),
    )
    if (!stopped && request === sequence) {
      accounts.value = value
      if (eligibleAccounts.value.length <= 100) selectAll()
      if (!validTimezone.value) error.value = t('platformBills.badTimezone')
    }
  } catch (e) {
    if (!stopped && request === sequence) error.value = errorMessage(e)
  } finally {
    if (request === sequence) accountsLoading.value = false
  }
})
watch(pageSize, () => {
  page.value = 1
})
onMounted(async () => {
  quickRange(30)
  try {
    const value = (await api<BillConnection[]>('/lookups/platform-connections')).data
    if (!stopped) {
      connections.value = value
      connectionId.value = value.find((c) => c.enabled)?.id || ''
    }
  } catch (e) {
    if (!stopped) error.value = errorMessage(e)
  } finally {
    initializing.value = false
  }
})
onUnmounted(() => {
  stopped = true
  sequence++
})
</script>

<style scoped src="../styles/bill-summary.css"></style>
