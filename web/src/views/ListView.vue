<template>
  <PageHead
    :eyebrow="route.meta.eyebrow || 'WORKSPACE'"
    :title="route.meta.titleKey ? t(route.meta.titleKey) : ''"
    :description="t(config.description)"
  >
    <el-button v-if="listKey === 'accounts' && reconcileConnection" @click="reconcileOpen = true"
      ><ListChecks :size="16" />{{ t('list.reconcile') }}</el-button
    >
    <el-button v-if="listKey === 'accounts' && canImportAccounts" @click="openImport"
      ><FileJson :size="16" />{{ t('list.jsonImport') }}</el-button
    >
    <el-button v-if="createLabel && canCreate" type="primary" @click="openCreate"
      ><Plus :size="16" />{{ t(createLabel) }}</el-button
    >
  </PageHead>
  <el-alert v-if="page.error.value" :title="page.error.value" type="error" show-icon @close="page.error.value = ''" />
  <ProxyNetworkPanel v-if="listKey === 'proxies'" ref="proxyNetworkPanel" @changed="page.load" />
  <OAuthSettingsPanel v-if="listKey === 'proxies' && can('oauth.settings.view')" @changed="page.load" />
  <div class="list-workspace panel" :class="{ 'platform-monitor': listKey === 'accounts' }">
    <div class="list-heading">
      <div
        v-if="page.statusTabs.value"
        class="status-tabs"
        role="tablist"
        :aria-label="t('list.accountStatusTabsAria')"
      >
        <button
          v-for="tab in accountStatusTabs"
          :key="tab.key"
          type="button"
          role="tab"
          class="status-tab"
          :class="{ active: page.statusTab.value === tab.key, attention: tab.key === 'abnormal' }"
          :aria-selected="page.statusTab.value === tab.key"
          @click="page.setStatusTab(tab.key)"
        >
          {{ t(tab.label) }}<span class="tab-count">{{ page.tabCounts.value[tab.key] }}</span>
        </button>
      </div>
      <div v-else>
        <span class="heading-icon small"><component :is="headingIcon" :size="18" /></span>
        <h2>{{ t(config.name) }}</h2>
        <span class="count-badge">{{ page.total.value }}</span>
      </div>
      <el-button text :loading="page.loading.value" @click="page.load"
        ><RefreshCw :size="15" />{{ t('list.refresh') }}</el-button
      >
    </div>
    <ListFilters
      v-model:draft-query="page.draftQuery.value"
      v-model:draft-conditions="page.draftConditions.value"
      v-model:filters-open="page.filtersOpen.value"
      :config="config"
      :query="page.query.value"
      :conditions="page.conditions.value"
      :active-fields="page.activeFields.value"
      :active-filter-count="page.activeFilterCount.value"
      :has-conditions="page.hasConditions.value"
      @apply="applySearch"
      @reset="page.resetFilters"
      @remove-query="page.removeQuery"
      @remove-condition="page.removeCondition"
    />
    <el-alert
      v-if="actionMessage"
      class="action-feedback"
      :title="actionMessage"
      :type="actionType"
      show-icon
      @close="actionMessage = ''"
    />
    <AccountCards
      v-if="listKey === 'accounts'"
      :accounts="accountsPaged"
      :loading="page.loading.value"
      @select="selectAccount"
      @edit-platform="editPlatform"
      @edit-plan="editPlan"
      @reauthorize="reauthorizeAccount"
      @assign="openAssignAccount"
    />
    <div v-else class="table-scroll">
      <el-table v-loading="page.loading.value" :data="page.pagedItems.value" row-key="id">
        <el-table-column :label="t(identityLabel)" :min-width="220">
          <template #default="{ row }">
            <div class="primary-cell">
              <span v-if="listKey === 'proxies'" class="record-icon"><Network :size="17" /></span>
              <div>
                <strong>{{ identity(row) }}</strong>
                <small v-if="row.id && row.id !== identity(row)" :title="String(row.id)">{{ row.id }}</small>
              </div>
            </div>
          </template>
        </el-table-column>
        <el-table-column
          v-for="column in config.columns"
          :key="column.field"
          :label="t(column.label)"
          :min-width="column.minWidth"
          :width="column.width"
          show-overflow-tooltip
        >
          <template #default="{ row }">
            <el-tag
              v-if="column.format === 'status'"
              :type="statusType(column.field, row[column.field])"
              effect="light"
              >{{ statusText(column.field, row[column.field]) }}</el-tag
            >
            <el-tag
              v-else-if="column.format === 'boolean'"
              :type="row[column.field] ? 'success' : 'info'"
              effect="plain"
              >{{ row[column.field] ? t('common.configured') : t('common.notConfigured') }}</el-tag
            >
            <span
              v-else-if="column.field === 'proxy_id'"
              :class="row.proxy_host || row.proxy_id ? 'bound-proxy' : 'muted'"
              :title="
                row.proxy_host ? String(row.proxy_host) : row.proxy_id ? t('list.cell.proxyRecordUnavailable') : ''
              "
              >{{ row.proxy_host || (row.proxy_id ? t('list.cell.proxyMissing') : t('list.cell.proxyUnbound')) }}</span
            >
            <span v-else>{{ cellText(row, column) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="listKey === 'proxies'" :label="t('list.cell.owner')" min-width="120">
          <template #default="{ row }">
            <span v-if="ownerLabel(row)">{{ ownerLabel(row) }}</span>
            <span v-else class="muted">{{ isAdmin ? t('common.unassigned') : t('common.none') }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="listKey === 'proxies'" :label="t('list.cell.latestCheck')" min-width="220">
          <template #default="{ row }">
            <div v-if="row.latest_check" class="primary-cell">
              <div>
                <el-tag :type="row.latest_check.ok ? 'success' : 'warning'" effect="plain">{{
                  row.latest_check.ok ? t('list.cell.reachable') : t('list.cell.checkFailed')
                }}</el-tag>
                <small
                  >{{ routeLabel(row.latest_check.route_mode) }} ·
                  {{ row.latest_check.exit_ip || t('list.cell.exitIpMissing') }}</small
                >
                <small>{{ formatDateTime(row.latest_check.checked_at) }}</small>
              </div>
            </div>
            <span v-else class="muted">{{ t('list.cell.notChecked') }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="listKey === 'jobs'" :label="t('list.cell.result')" min-width="200" show-overflow-tooltip>
          <template #default="{ row }">
            <span v-if="row.code" :title="String(row.code)">{{
              outcomeText(row as { code?: string; message?: string })
            }}</span
            ><span v-else class="muted">{{ t('common.none') }}</span>
          </template>
        </el-table-column>
        <el-table-column
          v-if="
            (listKey === 'proxies' &&
              (can('proxies.test') ||
                can('proxies.view') ||
                can('proxies.update') ||
                can('proxies.delete') ||
                isAdmin)) ||
            (listKey === 'connections' && (can('connections.update') || can('connections.delete')))
          "
          :label="t('common.actions')"
          :width="isAdmin ? 220 : 170"
          class-name="actions-column"
          fixed="right"
        >
          <template #default="{ row }">
            <template v-if="listKey === 'proxies'">
              <div class="row-actions">
                <el-button
                  text
                  type="primary"
                  v-if="can('proxies.test')"
                  :disabled="!row.enabled || !!testingProxy"
                  :loading="testingProxy === row.id"
                  @click="testProxy(row)"
                  >{{ t('list.cell.test') }}</el-button
                >
                <el-button v-if="isAdmin" text @click="openAssignProxy(row)">{{ t('common.assign') }}</el-button>
                <el-button
                  v-if="can('proxies.update') && owns(row.created_by_user_id)"
                  text
                  @click="openEditProxy(row)"
                  >{{ t('common.edit') }}</el-button
                >
                <el-dropdown trigger="click" placement="bottom-end" @command="(cmd: string) => proxyCommand(cmd, row)">
                  <el-button text class="row-more" :title="t('common.moreActions')"
                    ><MoreHorizontal :size="16"
                  /></el-button>
                  <template #dropdown>
                    <el-dropdown-menu>
                      <el-dropdown-item command="details">{{ t('list.cell.checkHistory') }}</el-dropdown-item>
                      <el-dropdown-item v-if="can('proxies.update') && owns(row.created_by_user_id)" command="toggle">{{
                        row.enabled ? t('common.disabled') : t('common.enabled')
                      }}</el-dropdown-item>
                      <el-dropdown-item
                        v-if="can('proxies.delete') && owns(row.created_by_user_id)"
                        command="delete"
                        divided
                        class="row-danger"
                        >{{ t('common.delete') }}</el-dropdown-item
                      >
                    </el-dropdown-menu>
                  </template>
                </el-dropdown>
              </div>
            </template>
            <template v-else>
              <el-button v-if="can('connections.update')" text type="primary" @click="openEditConnection(row)">{{
                t('common.modify')
              }}</el-button>
              <el-button v-if="can('connections.delete')" text type="danger" @click="removeConnection(row)">{{
                t('common.delete')
              }}</el-button>
            </template>
          </template>
        </el-table-column>
        <template #empty>
          <div class="list-empty">
            <div class="empty-icon">
              <SearchX v-if="page.hasConditions.value" :size="27" /><component :is="headingIcon" v-else :size="27" />
            </div>
            <strong>{{
              page.hasConditions.value
                ? t('list.empty.noMatch')
                : page.loading.value
                  ? t('common.loadingData')
                  : t('list.empty.noData', { name: t(config.name) })
            }}</strong>
            <p>
              {{ page.hasConditions.value ? t('list.empty.noMatchHint') : t(emptyHint) }}
            </p>
            <el-button v-if="page.hasConditions.value" @click="page.resetFilters">{{
              t('common.clearFilters')
            }}</el-button>
            <el-button v-else-if="createLabel && canCreate" type="primary" plain @click="openCreate"
              ><Plus :size="15" />{{ t(createLabel) }}</el-button
            >
          </div>
        </template>
      </el-table>
    </div>
    <div class="list-footer">
      <span>
        {{ page.hasConditions.value ? t('list.pagination.matched') : t('list.pagination.total') }}
        <strong>{{ page.total.value }}</strong
        >{{ t('list.pagination.items') }}
        <span v-if="page.hasConditions.value && !page.serverPaged.value">
          {{ t('list.pagination.loaded', { n: page.items.value.length }) }}</span
        >
      </span>
      <el-pagination
        v-model:current-page="page.currentPage.value"
        v-model:page-size="page.pageSize.value"
        :page-sizes="[10, 20, 50]"
        :total="page.total.value"
        layout="sizes, prev, pager, next"
        size="small"
      />
    </div>
  </div>
  <template v-if="listKey === 'accounts'">
    <AccountDeliveryDialog
      v-model="deliveryOpen"
      :account="selectedAccount"
      :connections="connections"
      @changed="onDeliveryChanged"
      @assigned="onAssigned"
      @configure="router.push({ name: 'connections' })"
      @complete="completeAccount"
      @reauthorize="reauthorizeAccount"
      @edit-platform="editPlatformFromDetail"
      @edit-plan="editPlan"
      @deleted="onAccountDeleted"
    />
    <ImportDialog v-model="importOpen" @feedback="feedback" @imported="onImported" />
    <PlatformProfileDialog
      v-model="platformProfileOpen"
      :account="platformProfileAccount"
      :plan-only="platformPlanOnly"
      @saved="onPlatformProfileSaved"
      @conflict="page.load"
    />
    <AccountFormDialog
      v-model="accountFormOpen"
      :account="editingAccount"
      :connection-id="editingConnectionId"
      :force-reauth="forceReauth"
      :proxies="proxies"
      :connections="connections"
      @saved="onAccountSaved"
      @submitted="onAccountSubmitted"
      @reauthorized="onAccountReauthorized"
      @proxy-created="refreshOnboardingProxies"
    />
  </template>
  <ProxyFormDialog v-if="listKey === 'proxies'" v-model="proxyFormOpen" :proxy="editingProxy" @saved="onProxySaved" />
  <AssignUserDialog
    v-if="assignOpen"
    v-model="assignOpen"
    :endpoint="assignEndpoint"
    :resource-id="assignResourceId"
    :resource-label="assignResourceLabel"
    :current-user-id="assignCurrentUserId"
    @assigned="onAssigned"
  />
  <RemoteAccountsDrawer v-if="reconcileConnection" v-model="reconcileOpen" :connection-id="reconcileConnection.id" />
  <ConnectionFormDialog
    v-if="listKey === 'connections'"
    v-model="connectionFormOpen"
    :connection="editingConnection"
    @saved="onConnectionSaved"
  />
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { ElMessageBox } from 'element-plus'
import { FileJson, Plus, RefreshCw, Network, UsersRound, ListChecks, SearchX, MoreHorizontal } from 'lucide-vue-next'
import PageHead from '../components/PageHead.vue'
import ListFilters from '../components/ListFilters.vue'
import AccountCards from '../components/AccountCards.vue'
import AccountDeliveryDialog from '../components/AccountDeliveryDialog.vue'
import AccountFormDialog from '../components/AccountFormDialog.vue'
import ImportDialog from '../components/ImportDialog.vue'
import PlatformProfileDialog from '../components/PlatformProfileDialog.vue'
import ProxyFormDialog from '../components/ProxyFormDialog.vue'
import AssignUserDialog from '../components/AssignUserDialog.vue'
import ConnectionFormDialog from '../components/ConnectionFormDialog.vue'
import RemoteAccountsDrawer from '../components/RemoteAccountsDrawer.vue'
import ProxyNetworkPanel from '../components/ProxyNetworkPanel.vue'
import OAuthSettingsPanel from '../components/OAuthSettingsPanel.vue'
import { api, errorMessage } from '../api'
import { listConfigs, states, type Choice, type Column } from '../list-model'
import { deliveryState, outcomeText } from '../account-workflow'
import { useListPage, type AccountStatusTab } from '../composables/useListPage'
import { useSession } from '../composables/useSession'
import { formatDateTime, formatMoneyFen, formatPercent, hasValue, planLabel } from '../utils/format'
import { formatUsd } from '../model/money'
import type {
  Account,
  ConnectionOption,
  ImportResult,
  ListRow,
  OnboardResult,
  PlatformConnection,
  PlatformProfileResult,
  Proxy,
  ProxyOption,
  User,
} from '../types/api'

const { t, te } = useI18n()
const route = useRoute()
const router = useRouter()
const { can, canOnboard, onboardAllowed, onboardBlockedMessage, owns, user, check } = useSession()
const isAdmin = computed(() => !!user.value?.is_admin)
const listKey = computed(() => route.meta.list || 'accounts')
const accountStatusTabs: { key: AccountStatusTab; label: string }[] = [
  { key: 'all', label: 'list.statusTab.all' },
  { key: 'using', label: 'list.statusTab.using' },
  { key: 'offline', label: 'list.statusTab.offline' },
  { key: 'ban', label: 'list.statusTab.ban' },
  { key: 'abnormal', label: 'list.statusTab.abnormal' },
]
const canCreate = computed(
  () =>
    (listKey.value === 'accounts' && canOnboard()) ||
    (listKey.value === 'proxies' && can('proxies.create')) ||
    (listKey.value === 'connections' && can('connections.create')),
)
const canImportAccounts = computed(() => can('accounts.import') && onboardAllowed())
const ownerChoices = ref<Choice[]>([{ label: 'common.unassigned', value: 'unassigned' }])
const config = computed(() => {
  const base = listConfigs[listKey.value] || listConfigs.accounts!
  const filters = base.filters
    .filter((f) => !f.adminOnly || isAdmin.value)
    .map((f) => (f.key === 'owner_user_id' ? { ...f, options: ownerChoices.value } : f))
  return { ...base, filters }
})

const proxies = ref<ProxyOption[]>([])
const connections = ref<ConnectionOption[]>([])
const reconcileOpen = ref(false)
const reconcileConnection = computed(() => connections.value.find((c) => c.web_configured && c.enabled) || null)
async function loadOwnerChoices() {
  if (!isAdmin.value || listKey.value !== 'accounts') return
  try {
    const res = await api<User[]>('/users')
    const users = (res.data || [])
      .slice()
      .sort((a, b) => (a.nickname || a.username).localeCompare(b.nickname || b.username, 'zh'))
      .map((u) => ({
        label: u.nickname ? `${u.nickname}（${u.username}）` : u.username,
        value: u.id,
      }))
    ownerChoices.value = [{ label: 'common.unassigned', value: 'unassigned' }, ...users]
  } catch {
    // Keep the unassigned option; filter still works for that case.
  }
}
async function loadLookups(keepAccountId?: string) {
  if (listKey.value !== 'accounts') return
  // Lookups only need accounts.view, so this page never depends on the proxies / connections modules.
  // Bound proxies are omitted; pass keepAccountId so edit/reauth still sees the current binding.
  const proxyPath = keepAccountId
    ? '/lookups/proxies?account_id=' + encodeURIComponent(keepAccountId)
    : '/lookups/proxies'
  const [p, c] = await Promise.all([
    api<ProxyOption[]>(proxyPath),
    api<ConnectionOption[]>('/lookups/platform-connections'),
  ])
  proxies.value = p.data
  connections.value = c.data
  await loadOwnerChoices()
}
watch(isAdmin, () => {
  void loadOwnerChoices()
})
async function refreshOnboardingProxies() {
  try {
    await loadLookups()
  } catch (e) {
    feedback(errorMessage(e, t('list.toast.proxySavedRefreshFailed')), 'warning')
  }
}
let currentItems: () => ListRow[] = () => []
const page = useListPage<ListRow>(config, {
  extra: loadLookups,
  pollWhile: () =>
    listKey.value === 'jobs' ||
    (currentItems() as unknown as Account[]).some((row) => deliveryState(row) === 'submitting'),
})
currentItems = () => page.items.value
const accountsAll = computed(() => page.items.value as unknown as Account[])
const accountsPaged = computed(() => page.pagedItems.value as unknown as Account[])

const actionMessage = ref('')
const actionType = ref<'success' | 'info' | 'warning' | 'error'>('info')
function feedback(message: string, type: 'success' | 'info' | 'warning' | 'error' = 'info') {
  actionMessage.value = message
  actionType.value = type
}
function applySearch() {
  const problem = page.applySearch()
  page.error.value = problem
}

const createLabel = computed(() => {
  const key = {
    accounts: 'list.create.accounts',
    proxies: 'list.create.proxies',
    connections: 'list.create.connections',
  }[listKey.value]
  return key || ''
})
const emptyHint = computed(() => {
  const key = { accounts: 'list.emptyHint.accounts', proxies: 'list.emptyHint.proxies' }[listKey.value]
  return key || 'list.emptyHint.default'
})
const headingIcon = computed(() =>
  listKey.value === 'proxies' ? Network : listKey.value === 'accounts' ? UsersRound : ListChecks,
)
const identityLabel = computed(
  () =>
    ({
      accounts: 'list.identity.accounts',
      proxies: 'list.identity.proxies',
      jobs: 'list.identity.jobs',
      connections: 'list.identity.connections',
      audit: 'list.identity.audit',
    })[listKey.value] || 'ID',
)

function identity(row: ListRow): string {
  const r = row as Record<string, unknown>
  switch (listKey.value) {
    case 'accounts':
      return String(r.account ?? '')
    case 'proxies':
      return String(r.name || r.host || '')
    case 'connections':
      return String(r.name || r.base_url || '')
    default:
      return String(r.id ?? '—')
  }
}
function statusText(field: string, value: unknown) {
  if (field === 'archived') return value ? t('list.cell.archived.true') : t('list.cell.archived.false')
  if (field === 'enabled') return value ? t('common.enabled') : t('common.disabled')
  if (field === 'platform_status') {
    const key = `list.platformStatus.${String(value)}`
    return te(key) ? t(key) : String(value || t('common.none'))
  }
  const stateKey = states[String(value)]
  if (stateKey) return t(stateKey)
  return String(value || t('common.none'))
}
function statusType(field: string, value: unknown): 'success' | 'info' | 'warning' | 'danger' {
  if (field === 'archived') return value ? 'info' : 'success'
  if (field === 'enabled') return value ? 'success' : 'info'
  return value === 'succeeded'
    ? 'success'
    : value === 'failed'
      ? 'danger'
      : value === 'running' || value === 'unknown'
        ? 'warning'
        : 'info'
}
function cellText(row: ListRow, column: Column) {
  const value = (row as Record<string, unknown>)[column.field]
  if (!hasValue(value)) return listKey.value === 'audit' ? t('common.none') : t('common.notSynced')
  if (column.format === 'plan') return planLabel(value)
  if (column.format === 'date') return formatDateTime(value)
  if (column.format === 'money') return formatMoneyFen(value)
  if (column.format === 'usd') return formatUsd(String(value))
  if (column.field === 'success_rate_percent') return formatPercent(value)
  return value === 'account.submit' ? t('list.cell.kindAccountSubmit') : String(value)
}
const routeLabel = (mode: string) =>
  mode === 'upstream'
    ? t('list.routeMode.upstream')
    : mode === 'direct'
      ? t('list.routeMode.direct')
      : t('list.routeMode.legacy')

// ---- accounts ----
const selectedAccount = ref<Account | null>(null)
const deliveryOpen = ref(false)
const importOpen = ref(false)
const accountFormOpen = ref(false)
const editingAccount = ref<Account | null>(null)
const editingConnectionId = ref('')
const forceReauth = ref(false)
const platformProfileOpen = ref(false)
const platformProfileAccount = ref<Account | null>(null)
const platformPlanOnly = ref(false)
function editPlatform(row: Account, planOnly = false) {
  platformPlanOnly.value = planOnly
  platformProfileAccount.value = accountsAll.value.find((item) => item.id === row.id) || row
  platformProfileOpen.value = true
  actionMessage.value = ''
}
function editPlan(row: Account) {
  deliveryOpen.value = false
  editPlatform(row, true)
}
function editPlatformFromDetail(row: Account) {
  deliveryOpen.value = false
  editPlatform(row)
}
async function ensureOnboardAllowed(): Promise<boolean> {
  try {
    await check()
  } catch {
    /* keep cached session; API still enforces */
  }
  if (onboardAllowed()) return true
  feedback(onboardBlockedMessage(), 'error')
  return false
}
async function reauthorizeAccount(row: Account) {
  // Paste-credential reauth stays available; Claude OAuth is blocked inside the panel / API.
  deliveryOpen.value = false
  const account = accountsAll.value.find((item) => item.id === row.id) || row
  await loadLookups(account.id)
  editingAccount.value = account
  editingConnectionId.value =
    row.platform_links?.find((l) => l.ingestion_state === 'accepted')?.connection_id ||
    row.submission_job?.connection_id ||
    ''
  forceReauth.value = true
  accountFormOpen.value = true
  actionMessage.value = ''
}
function ownerLabel(row: { created_by_nickname?: string; created_by_username?: string }) {
  return (row.created_by_nickname || row.created_by_username || '').trim()
}

const assignOpen = ref(false)
const assignEndpoint = ref('/accounts')
const assignResourceId = ref('')
const assignResourceLabel = ref('')
const assignCurrentUserId = ref('')
function openAssignAccount(row: Account) {
  assignEndpoint.value = '/accounts'
  assignResourceId.value = row.id
  assignResourceLabel.value = row.account || row.id
  assignCurrentUserId.value = row.created_by_user_id || ''
  assignOpen.value = true
}
function openAssignProxy(row: ListRow) {
  const p = row as unknown as Proxy
  assignEndpoint.value = '/proxies'
  assignResourceId.value = p.id
  assignResourceLabel.value = p.name || p.host || p.id
  assignCurrentUserId.value = p.created_by_user_id || ''
  assignOpen.value = true
}
async function onAssigned(result: { userId: string; message?: string }) {
  feedback(
    result.message || (result.userId ? t('list.toast.assignedToUser') : t('list.toast.unassignedAdminOnly')),
    'success',
  )
  await page.load()
}
function onPlatformProfileSaved(result: PlatformProfileResult) {
  actionType.value = result.verified ? 'success' : 'warning'
  actionMessage.value = result.verified
    ? t('list.platformProfile.verified', { fields: result.changed.join('、') })
    : t('list.platformProfile.accepted', { hint: result.hint ? '：' + result.hint : '' })
  void page.load()
}
function selectAccount(row: Account) {
  selectedAccount.value = accountsAll.value.find((item) => item.id === row.id) || row
  deliveryOpen.value = true
  actionMessage.value = ''
}
async function onDeliveryChanged() {
  const id = selectedAccount.value?.id
  await page.load()
  if (id) {
    selectedAccount.value = accountsAll.value.find((row) => row.id === id) || selectedAccount.value
  }
}
async function completeAccount(row: Account, connectionId?: string) {
  if (!(await ensureOnboardAllowed())) return
  deliveryOpen.value = false
  await loadLookups(row.id)
  editingAccount.value = row
  editingConnectionId.value = connectionId || ''
  forceReauth.value = false
  accountFormOpen.value = true
}
// The wizard stays open for the next account; refresh the list behind it.
async function onAccountSubmitted() {
  feedback(t('list.toast.accountSubmitted'), 'info')
  await page.load()
}
async function onAccountSaved(result: OnboardResult) {
  forceReauth.value = false
  feedback(t('list.toast.accountSubmitted'), 'info')
  await page.load()
  selectedAccount.value = accountsAll.value.find((row) => row.id === result.account_id) || null
  deliveryOpen.value = !!selectedAccount.value
}
async function onAccountReauthorized() {
  forceReauth.value = false
  feedback(t('list.toast.credentialsUpdated'), 'success')
  await page.load()
}
async function onAccountDeleted() {
  selectedAccount.value = null
  feedback(t('list.toast.accountDeleted'), 'success')
  await page.load()
}
async function onImported(result: ImportResult) {
  feedback(t('list.toast.importDone', { created: result.created, skipped: result.skipped }), 'success')
  await page.load()
}

// ---- proxies ----
const proxyNetworkPanel = ref<InstanceType<typeof ProxyNetworkPanel>>()
const proxyFormOpen = ref(false)
const editingProxy = ref<Proxy | null>(null)
const testingProxy = ref('')
function openEditProxy(row: ListRow) {
  editingProxy.value = row as unknown as Proxy
  proxyFormOpen.value = true
}
async function proxyCommand(cmd: string, row: ListRow) {
  const p = row as unknown as Proxy
  if (cmd === 'details') {
    proxyNetworkPanel.value?.details(row)
  } else if (cmd === 'toggle') {
    try {
      await api('/proxies/' + p.id, {
        method: 'PATCH',
        body: JSON.stringify({ enabled: !p.enabled, expected_version: p.version }),
      })
      feedback(p.enabled ? t('list.toast.proxyDisabled') : t('list.toast.proxyEnabled'), 'success')
      await page.load()
    } catch (e) {
      feedback(errorMessage(e, t('common.operationFailed')), 'error')
    }
  } else if (cmd === 'delete') {
    await removeProxy(row)
  }
}
async function removeProxy(row: ListRow) {
  const p = row as unknown as Proxy
  try {
    await ElMessageBox.confirm(
      t('list.confirm.deleteProxy.message', { name: p.name || p.host }),
      t('list.confirm.deleteProxy.title'),
      { type: 'warning', confirmButtonText: t('common.delete'), cancelButtonText: t('common.cancel') },
    )
  } catch {
    return
  }
  try {
    await api('/proxies/' + p.id, { method: 'DELETE' })
    feedback(t('list.toast.proxyDeleted'), 'success')
    await page.load()
  } catch (e) {
    feedback(errorMessage(e, t('common.deleteFailed')), 'error')
  }
}
async function testProxy(row: ListRow) {
  if (testingProxy.value) return
  testingProxy.value = String(row.id)
  try {
    await proxyNetworkPanel.value?.test(row)
  } finally {
    testingProxy.value = ''
  }
}
async function onProxySaved(updated: boolean) {
  feedback(updated ? t('list.toast.proxyUpdated') : t('list.toast.proxyAdded'), 'success')
  await page.load()
}

// ---- connections ----
const connectionFormOpen = ref(false)
const editingConnection = ref<PlatformConnection | null>(null)
function openEditConnection(row: ListRow) {
  editingConnection.value = row as unknown as PlatformConnection
  connectionFormOpen.value = true
}
async function onConnectionSaved(updated: boolean) {
  feedback(updated ? t('list.toast.connectionUpdated') : t('list.toast.connectionCreated'), 'success')
  await page.load()
}
async function removeConnection(row: ListRow) {
  const c = row as unknown as PlatformConnection
  try {
    await ElMessageBox.confirm(
      t('list.confirm.deleteConnection.message', { name: c.name || c.base_url }),
      t('list.confirm.deleteConnection.title'),
      {
        type: 'warning',
        confirmButtonText: t('common.delete'),
        cancelButtonText: t('common.cancel'),
      },
    )
  } catch {
    return
  }
  try {
    await api('/platform-connections/' + c.id, { method: 'DELETE' })
    feedback(t('list.toast.connectionDeleted'), 'success')
    await page.load()
  } catch (e) {
    feedback(errorMessage(e, t('common.deleteFailed')), 'error')
  }
}

async function openImport() {
  if (!(await ensureOnboardAllowed())) return
  importOpen.value = true
}
async function openCreate() {
  if (listKey.value === 'accounts') {
    if (!(await ensureOnboardAllowed())) return
    await loadLookups()
    editingAccount.value = null
    editingConnectionId.value = ''
    forceReauth.value = false
    accountFormOpen.value = true
    return
  }
  if (listKey.value === 'proxies') {
    editingProxy.value = null
    proxyFormOpen.value = true
  } else if (listKey.value === 'connections') {
    editingConnection.value = null
    connectionFormOpen.value = true
  }
}

onMounted(async () => {
  await page.load()
  if (listKey.value === 'jobs' || listKey.value === 'accounts') page.polling.start()
})
</script>

<style scoped>
:global(.list-heading h2) {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--ink);
}

.list-workspace {
  overflow: hidden;
  border-radius: 10px;
}

.list-workspace.platform-monitor {
  border-color: #dde5ee;
  box-shadow:
    0 1px 2px rgba(28, 31, 35, 0.03),
    0 10px 28px rgba(28, 31, 35, 0.04);
}

.list-heading {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 12px 16px;
  border-bottom: 1px solid var(--line-soft);
}

:global(.list-heading > div) {
  display: flex;
  gap: 8px;
  align-items: center;
}

:global(.list-heading > .el-button) {
  display: inline-flex;
  gap: 6px;
  align-items: center;
}

.count-badge {
  display: inline-grid;
  place-items: center;
  min-width: 20px;
  height: 18px;
  padding: 0 6px;
  background: var(--tint-50);
  color: var(--accent);
  border-radius: 3px;
  font-size: 12px;
  font-weight: 500;
}

.status-tabs {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  align-items: center;
  min-width: 0;
}

.status-tab {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 32px;
  padding: 0 12px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--muted-strong);
  font: inherit;
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
}

.status-tab:hover {
  background: #f3f5f7;
  color: var(--ink-soft);
}

.status-tab.active {
  background: var(--tint-50);
  color: var(--accent-dark);
}

.status-tab.attention.active {
  background: #fff4e8;
  color: #a85a12;
}

.tab-count {
  display: inline-grid;
  place-items: center;
  min-width: 18px;
  height: 18px;
  padding: 0 5px;
  border-radius: 99px;
  background: #e8eef2;
  color: #5f717b;
  font-size: 11px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.status-tab.active .tab-count {
  background: #d8eee8;
  color: var(--accent-dark);
}

.status-tab.attention.active .tab-count {
  background: #ffe2c4;
  color: #a85a12;
}

.action-feedback {
  margin: 10px 15px;
}

.table-scroll {
  overflow-x: auto;
}

:global(.list-workspace .el-table) {
  border: 0;
  border-radius: 0;
  box-shadow: none;
}

:global(.list-workspace .el-table th.el-table__cell) {
  background: #f5f6f8;
  padding: 11px 0;
}

:global(.list-workspace .el-table td.el-table__cell) {
  padding: 12px 0;
}

.primary-cell {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

:global(.primary-cell > div) {
  min-width: 0;
}

:global(.primary-cell strong) {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

:global(.primary-cell small) {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

:global(.primary-cell strong) {
  font-size: 13px;
  font-weight: 500;
  color: var(--ink);
}

:global(.primary-cell small) {
  margin-top: 2px;
  color: var(--muted);
  font: 12px/1.4 inherit;
}

.record-icon {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  border-radius: 6px;
  background: var(--tint-50);
  color: var(--accent);
  flex: none;
}

.bound-proxy {
  color: #0062d6;
  font-weight: 700;
}

.list-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  min-height: 260px;
  padding: 25px 15px;
  color: #667883;
}

.empty-icon {
  display: grid;
  place-items: center;
  width: 55px;
  height: 55px;
  border-radius: 8px;
  background: #f5f6f8;
  color: #9aabb0;
  margin-bottom: 14px;
}

:global(.list-empty strong) {
  font-size: 13px;
}

:global(.list-empty p) {
  margin: 6px 0 14px;
  color: #9aa7ad;
  font-size: 11px;
  text-align: center;
}

:global(.list-empty .el-button) {
  display: inline-flex;
  gap: 6px;
  align-items: center;
}

.list-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 15px;
  padding: 11px 15px;
  border-top: 1px solid var(--line-soft);
  color: #8a979d;
  font-size: 11px;
}

:global(.list-footer strong) {
  color: #435862;
}

.platform-monitor .list-heading {
  padding: 12px 16px;
}

:global(.platform-monitor .list-heading h2) {
  color: var(--ink);
}

.platform-monitor .count-badge {
  background: var(--tint-50);
  color: var(--accent);
}

:global(.platform-monitor .list-heading > .el-button) {
  color: var(--accent);
}

.platform-monitor .list-footer {
  border-color: var(--line);
  color: var(--muted);
}

@media (max-width: 720px) {
  .list-heading {
    align-items: flex-start;
    flex-direction: column;
    gap: 10px;
  }
  .status-tabs {
    width: 100%;
  }
}

@media (max-width: 620px) {
  .list-footer {
    align-items: flex-start;
    flex-direction: column;
  }
  :global(.list-footer .el-pagination) {
    width: 100%;
    justify-content: center;
  }
}
</style>
