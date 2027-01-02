<template>
  <el-alert v-if="ownerError" :title="ownerError" type="error" />
  <PageHead eyebrow="CHANNEL USAGE" :title="t('channelUsage.title')" />
  <ErrorNotice :error="notice" compact closable @close="notice = null" />
  <div class="cu-toolbar">
    <el-select
      class="cu-conn"
      v-model="connectionId"
      :placeholder="t('channelUsage.connection')"
      @change="onConnectionChange"
    >
      <el-option
        v-for="c in connections"
        :key="c.id"
        :label="c.name + (c.web_configured ? '' : t('channelUsage.webNotConfigured'))"
        :value="c.id"
      />
    </el-select>
    <el-date-picker
      class="cu-dates"
      v-model="range"
      type="daterange"
      value-format="YYYY-MM-DD"
      :range-separator="t('common.to')"
      :start-placeholder="t('common.start')"
      :end-placeholder="t('common.end')"
      :clearable="false"
    />
    <el-select
      class="cu-accounts"
      v-model="upstreamIds"
      multiple
      filterable
      clearable
      :placeholder="t('channelUsage.accountId')"
    >
      <el-option v-for="a in filteredAccounts" :key="a.upstream_id" :label="optionLabel(a)" :value="a.upstream_id" />
    </el-select>
    <el-select
      v-if="isAdmin || isAgent()"
      class="cu-owners"
      v-model="ownerUserIds"
      multiple
      filterable
      clearable
      :placeholder="t('channelUsage.owner')"
      @change="onOwnerChange"
    >
      <el-option v-for="o in ownerChoices" :key="o.value" :label="o.label" :value="o.value" />
    </el-select>
    <el-button class="cu-query" type="primary" :loading="loading" :disabled="!connectionId" @click="reload"
      ><Search :size="14" />{{ t('common.query') }}</el-button
    >
    <el-button
      class="cu-export"
      :loading="exporting"
      :disabled="!connectionId || !range?.[0] || !range?.[1]"
      @click="exportExcel"
      ><Download :size="14" />{{ t('channelUsage.exportExcel') }}</el-button
    >
  </div>
  <el-table
    class="cu-table"
    :data="tableRows"
    v-loading="loading"
    size="small"
    :empty-text="t('common.empty')"
    table-layout="fixed"
    :row-class-name="rowClassName"
  >
    <el-table-column :label="t('channelUsage.colDate')" min-width="120">
      <template #default="{ row }">
        <template v-if="row.kind === 'day_total'">{{ t('channelUsage.dayTotal') }}</template>
        <template v-else>{{ row.bill_date }}</template>
      </template>
    </el-table-column>
    <el-table-column :label="t('channelUsage.colAccountId')" min-width="120">
      <template #default="{ row }">
        <span v-if="row.kind === 'detail'" class="mono">{{ row.platform_account_id }}</span>
      </template>
    </el-table-column>
    <el-table-column :label="t('channelUsage.colAccount')" min-width="120" show-overflow-tooltip>
      <template #default="{ row }">
        <template v-if="row.kind === 'detail'">{{ row.account || t('channelUsage.notLinked') }}</template>
      </template>
    </el-table-column>
    <el-table-column :label="t('channelUsage.colOwner')" min-width="120" show-overflow-tooltip>
      <template #default="{ row }">
        <template v-if="row.kind === 'detail'">{{
          row.owner_nickname || row.owner_username || t('common.none')
        }}</template>
      </template>
    </el-table-column>
    <el-table-column :label="t('channelUsage.colSpendUsd')" min-width="120" align="right">
      <template #default="{ row }">
        <b>${{ row.cost_usd }}</b>
      </template>
    </el-table-column>
  </el-table>
  <div class="cu-pager">
    <el-pagination
      background
      layout="total, sizes, prev, pager, next"
      :total="data?.total || 0"
      :page-size="pageSize"
      :current-page="page"
      :page-sizes="[20, 50, 100]"
      @current-change="onPage"
      @size-change="onSize"
    />
  </div>
</template>

<script setup lang="ts">
import { useTeamOwners } from '../composables/useTeamOwners'
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Download, Search } from 'lucide-vue-next'
import { ApiError, api } from '../api'
import ErrorNotice from '../components/ErrorNotice.vue'
import PageHead from '../components/PageHead.vue'
import { useSession } from '../composables/useSession'
import type {
  ChannelUsageAccount,
  ChannelUsageAccountsResponse,
  ChannelUsageResponse,
  ChannelUsageRow,
  ConnectionOption,
} from '../types/api'

type DetailRow = ChannelUsageRow & { kind: 'detail' }
type DayTotalRow = { kind: 'day_total'; bill_date: string; cost_usd: string }
type TableRow = DetailRow | DayTotalRow

const { t } = useI18n()
const { user, isAgent } = useSession()
const isAdmin = computed(() => !!user.value?.is_admin)

const connections = ref<ConnectionOption[]>([])
const connectionId = ref('')
const range = ref<[string, string]>(defaultRange())
const upstreamIds = ref<string[]>([])
const ownerUserIds = ref<string[]>([])
const accountOptions = ref<ChannelUsageAccount[]>([])
const { ownerChoices, ownerError } = useTeamOwners()
const data = ref<ChannelUsageResponse | null>(null)
const loading = ref(false)
const exporting = ref(false)
const notice = ref<unknown | null>(null)
const page = ref(1)
const pageSize = ref(50)

/** Account picker follows the owner filter; empty owners shows everyone. */
const filteredAccounts = computed(() => {
  if (!ownerUserIds.value.length) return accountOptions.value
  const allowed = new Set(ownerUserIds.value)
  return accountOptions.value.filter((a) => a.owner_user_id && allowed.has(a.owner_user_id))
})

/** Detail rows with a day-total row after each complete date group on this page. */
const tableRows = computed((): TableRow[] => {
  const list = data.value?.list || []
  if (!list.length) return []
  const byDay = new Map((data.value?.by_day || []).map((d) => [d.bill_date, d.cost_usd]))
  const lastPage = !data.value || page.value * pageSize.value >= data.value.total
  const rows: TableRow[] = []
  for (let i = 0; i < list.length; i++) {
    const row = list[i]
    if (!row) continue
    rows.push({ kind: 'detail', ...row })
    const next = list[i + 1]
    const groupEnded = !next || next.bill_date !== row.bill_date
    // Skip the subtotal when this date continues on the next page.
    if (groupEnded && (next || lastPage)) {
      rows.push({
        kind: 'day_total',
        bill_date: row.bill_date,
        cost_usd: byDay.get(row.bill_date) || '0.00',
      })
    }
  }
  return rows
})

function rowClassName({ row }: { row: TableRow }) {
  return row.kind === 'day_total' ? 'cu-day-total' : ''
}

function dayString(d: Date) {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}
function defaultRange(): [string, string] {
  const end = new Date()
  const start = new Date(end.getTime() - 6 * 24 * 60 * 60 * 1000)
  return [dayString(start), dayString(end)]
}
function optionLabel(a: ChannelUsageAccount) {
  const id = a.platform_account_id || a.upstream_id
  const account = a.account || t('channelUsage.notLinked')
  const owner = a.owner_nickname || a.owner_username || t('common.none')
  return `ID ${id} · ${account} · ${owner}`
}
/** Drop selected accounts that no longer match the owner filter. */
function pruneUpstreamSelection() {
  const allowed = new Set(filteredAccounts.value.map((a) => a.upstream_id))
  upstreamIds.value = upstreamIds.value.filter((id) => allowed.has(id))
}
function onOwnerChange() {
  pruneUpstreamSelection()
  data.value = null
  reload()
}
async function loadAccounts() {
  if (!connectionId.value) {
    accountOptions.value = []
    return
  }
  const res = (
    await api<ChannelUsageAccountsResponse>(
      '/platform-usage/channel-usage/accounts?connection_id=' + encodeURIComponent(connectionId.value),
    )
  ).data
  accountOptions.value = res.list || []
  pruneUpstreamSelection()
}
/** Shared filters for list + Excel export (export omits pagination). */
function filterParams(includePage: boolean) {
  const params = new URLSearchParams({
    connection_id: connectionId.value,
    from: range.value[0],
    to: range.value[1],
  })
  if (includePage) {
    params.set('page', String(page.value))
    params.set('page_size', String(pageSize.value))
  }
  if (upstreamIds.value.length) params.set('upstream_ids', upstreamIds.value.join(','))
  if ((isAdmin.value || isAgent()) && ownerUserIds.value.length)
    params.set('owner_user_ids', ownerUserIds.value.join(','))
  return params
}

let sequence = 0
async function load() {
  const request = ++sequence
  if (!connectionId.value || !range.value?.[0] || !range.value?.[1]) {
    loading.value = false
    return
  }
  loading.value = true
  notice.value = null
  try {
    const result = (await api<ChannelUsageResponse>('/platform-usage/channel-usage?' + filterParams(true))).data
    if (request === sequence) data.value = result
  } catch (e) {
    if (request !== sequence) return
    notice.value = e
    data.value = null
  } finally {
    if (request === sequence) loading.value = false
  }
}

function filenameFromDisposition(header: string | null, fallback: string) {
  if (!header) return fallback
  const utf = /filename\*=UTF-8''([^;]+)/i.exec(header)
  if (utf?.[1]) {
    try {
      return decodeURIComponent(utf[1].trim())
    } catch {
      /* keep looking */
    }
  }
  const plain = /filename="?([^";]+)"?/i.exec(header)
  return plain?.[1]?.trim() || fallback
}

async function exportExcel() {
  if (!connectionId.value || !range.value?.[0] || !range.value?.[1]) return
  exporting.value = true
  notice.value = null
  try {
    const res = await fetch('/api/v1/platform-usage/channel-usage/export?' + filterParams(false), {
      credentials: 'include',
      signal: AbortSignal.timeout(60_000),
    })
    if (!res.ok) {
      const payload = (await res.json().catch(() => ({}))) as {
        error?: { code?: string; message?: string; hint?: string }
        request_id?: string
      }
      throw new ApiError(
        res.status,
        payload.error?.code || 'HTTP_' + res.status,
        payload.error?.message || t('channelUsage.exportFailed'),
        {
          hint: payload.error?.hint,
          requestId: payload.request_id || res.headers.get('X-Request-ID') || undefined,
        },
      )
    }
    const blob = await res.blob()
    const fallback = `channel-usage-${range.value[0]}-${range.value[1]}.xlsx`
    const name = filenameFromDisposition(res.headers.get('Content-Disposition'), fallback)
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = name
    a.click()
    URL.revokeObjectURL(url)
  } catch (e) {
    if (e instanceof DOMException && e.name === 'TimeoutError') {
      notice.value = new ApiError(0, 'TIMEOUT', t('api.exportTimeout'))
    } else if (e instanceof ApiError) {
      notice.value = e
    } else {
      notice.value = new ApiError(0, 'NETWORK', t('api.network'))
    }
  } finally {
    exporting.value = false
  }
}
function reload() {
  page.value = 1
  void load()
}
function onPage(p: number) {
  page.value = p
  void load()
}
function onSize(s: number) {
  pageSize.value = s
  reload()
}
async function onConnectionChange() {
  sequence++
  loading.value = false
  upstreamIds.value = []
  ownerUserIds.value = []
  data.value = null
  try {
    await loadAccounts()
  } catch (e) {
    notice.value = e
  }
}
onMounted(async () => {
  try {
    const list = (await api<ConnectionOption[]>('/lookups/platform-connections')).data
    connections.value = list
    connectionId.value = (list.find((c) => c.enabled && c.web_configured) || list.find((c) => c.enabled))?.id || ''
    await loadAccounts()
  } catch (e) {
    notice.value = e
  }
})
</script>

<style scoped>
.cu-toolbar {
  display: flex;
  gap: 8px;
  align-items: center;
  flex-wrap: nowrap;
  margin-bottom: 10px;
}
.cu-conn {
  flex: 0 0 120px;
  width: 120px;
}
.cu-dates {
  flex: 0 0 180px;
  width: 180px;
}
.cu-accounts {
  flex: 1 1 auto;
  min-width: 0;
}
.cu-owners {
  flex: 0 0 200px;
  width: 200px;
  max-width: 200px;
}
.cu-query,
.cu-export {
  flex: 0 0 auto;
}
.cu-toolbar :deep(.el-select),
.cu-toolbar :deep(.el-date-editor) {
  width: 100%;
}
.cu-owners :deep(.el-select__selection) {
  flex-wrap: wrap;
}
.cu-note {
  margin: 0 0 14px;
  font-size: 12px;
  color: var(--muted-strong);
}
.cu-table {
  width: 100%;
}
.cu-table :deep(.cu-day-total) {
  background: #f5f6f8;
  font-weight: 600;
}
.cu-table :deep(.cu-day-total td) {
  color: #1c1f23;
}
.cu-pager {
  display: flex;
  justify-content: flex-end;
  margin-top: 12px;
}
.mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
}
</style>
