<template>
  <div class="platform-card-grid">
    <article v-for="card in cards" :key="card.id" class="usage-card">
      <div class="usage-card-head">
        <div class="usage-identity">
          <span class="health-dot" :class="card.statusTone"></span>
          <strong
            :title="
              [
                card.platform_alias || card.account,
                card.platform?.auto_created ? t('components.accountCards.fromPlatformSync') : '',
              ]
                .filter(Boolean)
                .join(' · ')
            "
            >{{
              shortPlatformAlias(card.platform_alias) || card.account || t('components.accountCards.unnamed')
            }}</strong
          >
        </div>
        <span class="delivery-status" :class="card.delivery.tone">{{ card.delivery.label }}</span>
      </div>
      <div class="account-card-identity">
        <span :title="card.account">{{ card.account }}</span>
        <span v-if="card.platform_account_id" class="account-platform-id">ID {{ card.platform_account_id }}</span>
      </div>
      <div class="account-card-badges">
        <span v-if="card.vendor === 'agy'" class="mini-badge">AGY</span>
        <span v-else-if="card.vendor === 'copilot'" class="mini-badge">Copilot</span>
        <span class="mini-badge yellow">{{ planLabel(card.plan) || t('components.accountCards.planUnset') }}</span>
        <span v-if="card.deliveryState === 'linked'" class="mini-badge" :class="card.statusBadge">
          {{ card.statusLabel }}<Lock v-if="card.platform?.locked" :size="10" class="locked-icon" />
        </span>
        <span
          v-if="ownerLabel(card)"
          class="mini-badge creator"
          :title="t('components.accountCards.ownerTitle', { name: ownerLabel(card) })"
          >{{ t('components.accountCards.owner') }} {{ ownerLabel(card) }}</span
        >
        <span
          v-else-if="isAdmin"
          class="mini-badge creator muted-owner"
          :title="t('components.accountCards.unassignedTitle')"
          >{{ t('components.accountCards.unassigned') }}</span
        >
        <span v-if="card.platform?.missing_since" class="mini-badge attention" :title="card.platform.missing_since">{{
          t('dashboard.attentionLabels.platformRemoved')
        }}</span>
        <span v-if="card.archived" class="mini-badge">{{ t('components.accountCards.archived') }}</span>
        <span
          v-if="card.proxy_host || card.proxy_id"
          class="mini-badge proxy"
          :title="
            card.proxy_host
              ? t('components.accountCards.proxyBoundTitle', { host: card.proxy_host })
              : t('components.accountCards.proxyBoundMissing')
          "
          >{{ t('components.accountCards.proxy') }}
          {{ card.proxy_host || t('components.accountCards.proxyUnavailable') }}</span
        >
        <span v-for="tag in card.tags" :key="tag" class="mini-badge tag">{{ tag }}</span>
      </div>
      <div v-if="card.remarkText" class="account-card-remark" :title="card.remarkText">
        <StickyNote :size="12" /><span>{{ card.remarkText }}</span>
      </div>
      <template v-if="card.deliveryState === 'linked' && card.platform">
        <div
          v-if="card.showReason && card.platform.reason_text"
          class="platform-reason"
          :title="
            card.platform.reason_text +
            (showStatusChangedAt(card) && card.platform.status_changed_at
              ? '\n' +
                t('components.accountCards.statusChanged') +
                ' ' +
                formatDateTime(card.platform.status_changed_at)
              : card.platform.reason_fetched_at
                ? '\n' + formatDateTime(card.platform.reason_fetched_at)
                : '')
          "
        >
          <AlertCircle :size="13" />
          <span>{{ card.platform.reason_text }}</span>
          <button
            type="button"
            class="platform-reason-copy"
            :aria-label="t('components.accountCards.copyErrorAria')"
            @click.stop="copyReason(card.id, card.platform.reason_text)"
          >
            {{ copiedId === card.id ? t('components.accountCards.copied') : t('components.accountCards.copy') }}
          </button>
        </div>
        <div
          v-if="showStatusChangedAt(card) && card.platform.status_changed_at"
          class="platform-status-changed"
          :title="t('components.accountCards.statusChangedTitle', { status: card.statusLabel })"
        >
          {{ t('components.accountCards.statusChanged') }} {{ formatDateTime(card.platform.status_changed_at) }}
        </div>
        <div v-if="card.needsReauth" class="platform-reauth-hint">
          {{
            card.platform?.status === 'sync_failed' || card.platform_status === 'sync_failed'
              ? t('components.accountCards.reauthSyncFailed')
              : t('components.accountCards.reauthLoginFailed', { vendor: vendorName(card) })
          }}
        </div>
        <PlatformUsageBlock :usage="card.platform.usage" :observed-at="card.platform.observed_at" />
        <div v-if="card.profileSummary" class="platform-profile" :title="card.profileTitle">
          <span>{{ card.profileSummary }}</span>
          <em v-if="card.profileDiff" class="profile-diff">{{ t('components.accountDelivery.localNeLocal') }}</em>
        </div>
        <div v-if="hasValue(card.platform_requests)" class="usage-stats">
          <div>
            <small>{{ t('components.accountCards.todayRequests') }}</small
            ><b>{{ formatCount(card.platform_requests) }}</b>
          </div>
          <div>
            <small>{{ t('components.accountCards.inputTokens') }}</small
            ><b class="blue-number">{{ formatCount(card.platform_prompt_tokens) }}</b>
          </div>
          <div>
            <small>{{ t('components.accountCards.outputTokens') }}</small
            ><b class="date-number">{{ formatCount(card.platform_completion_tokens) }}</b>
          </div>
          <div>
            <small>{{ t('components.accountCards.recentBill') }}</small
            ><b class="purple-number">{{ billUsd(card.platform_cost_usd) }}</b>
          </div>
        </div>
      </template>
      <div v-else class="account-delivery-placeholder" :class="card.delivery.tone">
        <component
          :is="card.deliveryState === 'submitting' ? RefreshCw : card.deliveryState === 'failed' ? AlertCircle : Info"
          :size="22"
          :class="{ 'is-spinning': card.deliveryState === 'submitting' }"
        />
        <strong>{{ card.delivery.label }}</strong>
        <p :title="card.deliveryDetail">{{ card.deliveryDetail }}</p>
        <button
          v-if="(card.deliveryState === 'failed' || card.deliveryState === 'unknown') && card.deliveryDetail"
          type="button"
          class="delivery-error-copy"
          @click.stop="copyReason(card.id, card.deliveryDetail)"
        >
          {{ copiedId === card.id ? t('components.accountCards.copied') : t('components.accountCards.copyError') }}
        </button>
        <div v-if="card.deliveryState === 'pending' || card.deliveryState === 'failed'" class="account-material-status">
          <span>{{
            card.password_configured
              ? t('components.accountCards.passwordOk')
              : t('components.accountCards.passwordPending')
          }}</span
          ><span>{{
            card.credentials_configured ? t('components.accountCards.credOk') : t('components.accountCards.credPending')
          }}</span>
        </div>
      </div>
      <div class="usage-card-foot">
        <span
          v-if="card.footer"
          :title="card.deliveryState === 'linked' ? card.connectionNames : card.deliveryDetail"
          >{{ card.footer }}</span
        >
        <span
          v-else-if="card.platform?.remote_created_at"
          class="account-card-created"
          :title="t('components.accountCards.platformCreatedTitle')"
          >{{
            t('components.accountCards.createdOnPlatform', { date: card.platform.remote_created_at.slice(5) })
          }}</span
        >
        <el-button
          v-if="isAdmin"
          class="card-action"
          size="small"
          :title="t('components.accountCards.assignTitle')"
          @click="emit('assign', card)"
        >
          {{ t('components.accountCards.assign') }} <UserRoundPlus :size="13" />
        </el-button>
        <el-button
          v-if="canEditPlatform(card)"
          class="card-action"
          size="small"
          :title="t('components.accountCards.editPlatformTitle')"
          @click="emit('edit-platform', card)"
        >
          {{ t('components.accountCards.editPlatform') }} <PencilLine :size="13" />
        </el-button>
        <el-button
          v-if="card.needsReauth && canReauth"
          class="card-action"
          type="primary"
          size="small"
          :title="t('components.accountCards.reauthTitle', { vendor: vendorName(card) })"
          @click="emit('reauthorize', card)"
        >
          {{ t('components.accountCards.reauth') }} <KeyRound :size="13" />
        </el-button>
        <el-button
          class="card-action"
          :type="card.deliveryState === 'linked' || card.needsReauth ? '' : 'primary'"
          :disabled="card.archived && card.deliveryState !== 'linked'"
          size="small"
          @click="emit('select', card)"
        >
          {{ canOnboard() ? card.delivery.action : t('components.accountCards.viewDetails') }}
          <ArrowUpRight :size="13" />
        </el-button>
      </div>
    </article>
    <div v-if="!cards.length" class="platform-empty">
      <ChartNoAxesCombined :size="34" /><strong>{{
        loading ? t('components.accountCards.loading') : t('components.accountCards.empty')
      }}</strong>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
import {
  RefreshCw,
  AlertCircle,
  Info,
  ArrowUpRight,
  ChartNoAxesCombined,
  Lock,
  PencilLine,
  UserRoundPlus,
  KeyRound,
  StickyNote,
} from 'lucide-vue-next'
import type { Account, PlatformInfo } from '../types/api'
import {
  deliveryDescription,
  deliveryState,
  deliveryStates,
  needsReauth,
  runtimeLabel,
  type DeliveryState,
} from '../account-workflow'
import { formatCount, formatDateTime, hasValue, planLabel } from '../utils/format'
import { formatUsd } from '../model/money'
import { useSession } from '../composables/useSession'
import { canEditPlatformProfile, hasPlatformReasonStatus, isFailingStatus } from '../model/account-detail'
import PlatformUsageBlock from './PlatformUsageBlock.vue'
import { formatTags, locationLabel, paymentLabel, shortPlatformAlias } from '../model/platform-card'
import { copyText } from '../utils/clipboard'

function billUsd(usd: string | undefined) {
  if (!hasValue(usd)) return t('components.accountCards.notSynced')
  return formatUsd(usd)
}

const props = defineProps<{ accounts: Account[]; loading: boolean }>()
const emit = defineEmits<{
  select: [account: Account]
  'edit-platform': [account: Account]
  reauthorize: [account: Account]
  assign: [account: Account]
}>()
const { can, canOnboard, owns, user } = useSession()
const isAdmin = computed(() => !!user.value?.is_admin)
const canReauth = computed(() => can('accounts.credentials') || canOnboard())

// Admins can edit platform profiles across owners; other users need ownership.
function canEditPlatform(card: Account): boolean {
  return canEditPlatformProfile(card, { owns, can, isAdmin: isAdmin.value })
}

function vendorName(row: Account): string {
  if (row.vendor === 'agy') return 'AGY'
  if (row.vendor === 'copilot') return 'Copilot'
  return 'Claude'
}

function ownerLabel(row: Account): string {
  return (row.created_by_nickname || row.created_by_username || '').trim()
}

const copiedId = ref('')
let copiedTimer: ReturnType<typeof setTimeout> | undefined
async function copyReason(id: string, text: string) {
  if (!text || !(await copyText(text))) return
  copiedId.value = id
  clearTimeout(copiedTimer)
  copiedTimer = setTimeout(() => {
    if (copiedId.value === id) copiedId.value = ''
  }, 1600)
}

/** Only ban / offline show the local status-change clock. */
function showStatusChangedAt(card: Card) {
  const status = card.platform?.status || card.platform_status
  return status === 'ban' || status === 'banned' || status === 'offline'
}

type ProfileField = { key: string; label: string; value: string; local: string; diff: boolean }
type Card = Account & {
  deliveryState: DeliveryState
  delivery: (typeof deliveryStates)[DeliveryState]
  deliveryDetail: string
  statusLabel: string
  statusTone: string
  statusBadge: string
  showReason: boolean
  needsReauth: boolean
  connectionNames: string
  footer: string
  tags: string[]
  remarkText: string
  profileSummary: string
  profileTitle: string
  profileDiff: boolean
}

// The platform card's two-column profile, with a marker where the local
// record disagrees with the platform.
function profileFields(row: Account, p: PlatformInfo): ProfileField[] {
  const f = p.profile
  const field = (
    key: string,
    label: string,
    value: string,
    local = '',
    display?: (v: string) => string,
  ): ProfileField => ({
    key,
    label,
    value: display ? display(value) : value,
    local: display ? display(local) : local,
    diff: !!value && !!local && value !== local,
  })
  const list: ProfileField[] = [
    field('alias', t('components.accountCards.profileFields.alias'), shortPlatformAlias(p.alias) || p.alias),
    field(
      'aid',
      t('components.accountCards.profileFields.aid'),
      (p.aid && p.aid !== '0' ? p.aid : '') || p.upstream_id || '',
    ),
    field('plan', t('components.accountCards.profileFields.plan'), f.plan, row.plan),
    field(
      'register_time',
      t('components.accountCards.profileFields.register_time'),
      f.register_time,
      row.register_time,
    ),
    field(
      'plan_start_time',
      t('components.accountCards.profileFields.plan_start_time'),
      f.plan_start_time,
      row.plan_start_time,
    ),
    field(
      'plan_end_time',
      t('components.accountCards.profileFields.plan_end_time'),
      f.plan_end_time,
      row.plan_end_time,
    ),
    field(
      'register_location',
      t('components.accountCards.profileFields.register_location'),
      f.register_location,
      row.register_location,
      locationLabel,
    ),
    field('balance', t('components.accountCards.profileFields.balance'), f.balance ? f.balance + '%' : ''),
    field(
      'payment_method',
      t('components.accountCards.profileFields.payment_method'),
      f.payment_method,
      '',
      paymentLabel,
    ),
    field('register_device', t('components.accountCards.profileFields.register_device'), f.register_device),
  ]
  if (f.recharge_time)
    list.push(field('recharge_time', t('components.accountCards.profileFields.recharge_time'), f.recharge_time))
  if (f.warranty_period)
    list.push(field('warranty_period', t('components.accountCards.profileFields.warranty_period'), f.warranty_period))
  if (f.tags?.length) list.push(field('tags', t('components.accountCards.profileFields.tags'), formatTags(f.tags)))
  return list
}

// Fields already shown in the head or tag row stay out of the one-line summary.
const summaryHidden = new Set(['alias', 'aid', 'plan', 'tags'])
const shortDate = (v: string) => (/^\d{4}-\d{2}-\d{2}/.test(v) ? v.slice(5, 10) : v)

function profileSummary(fields: ProfileField[]) {
  // Label helpers render an empty value as "—"; the summary simply skips it.
  const value = (key: string) => {
    const v = fields.find((f) => f.key === key)?.value || ''
    return v === '—' ? '' : v
  }
  const start = value('plan_start_time')
  const end = value('plan_end_time')
  const parts = [
    start || end
      ? t('components.accountCards.profilePlanRange', {
          start: shortDate(start) || '?',
          end: shortDate(end) || '?',
        })
      : '',
    value('register_location'),
    value('payment_method'),
    value('register_device'),
    value('balance') ? t('components.accountCards.balancePrefix') + ' ' + value('balance') : '',
  ].filter(Boolean)
  const title = fields
    .filter((f) => !summaryHidden.has(f.key) && f.value && f.value !== '—')
    .map(
      (f) =>
        t('components.accountCards.profileLine', {
          label: f.label,
          value: f.value,
        }) + (f.diff ? t('components.accountCards.localDiff', { local: f.local }) : ''),
    )
    .join('\n')
  return { summary: parts.join(' · '), title, diff: fields.some((f) => f.diff) }
}

const cards = computed<Card[]>(() =>
  props.accounts.map((row) => {
    const state = deliveryState(row)
    const names = (row.platform_links || [])
      .map((l) => l.connection_name)
      .filter(Boolean)
      .join('、')
    const platformStatus = row.platform?.status || row.platform_status
    const failing = isFailingStatus(platformStatus)
    const offline = platformStatus === 'offline'
    const detail = deliveryDescription(state, row.submission_job)
    return {
      ...row,
      deliveryState: state,
      delivery: deliveryStates[state],
      deliveryDetail: detail,
      statusLabel: runtimeLabel(platformStatus),
      statusTone:
        state === 'linked'
          ? failing || offline
            ? 'attention'
            : 'online'
          : state === 'failed' || state === 'unknown'
            ? 'attention'
            : 'unknown',
      // Offline is intentional downtime: stronger red than the soft attention tone.
      statusBadge: offline ? 'danger' : failing ? 'attention' : 'teal',
      showReason: hasPlatformReasonStatus(platformStatus),
      needsReauth: state === 'linked' && needsReauth(platformStatus),
      connectionNames: names,
      ...(() => {
        const p = profileSummary(row.platform ? profileFields(row, row.platform) : [])
        return { profileSummary: p.summary, profileTitle: p.title, profileDiff: p.diff }
      })(),
      tags: formatTags(row.platform?.profile?.tags).split('、').filter(Boolean),
      // The console remark wins once linked; before that only the local draft exists.
      remarkText: String(row.platform?.remark ?? row.remark ?? '').trim(),
      footer:
        state === 'linked'
          ? ''
          : state === 'submitting'
            ? t('components.accountCards.autoUpdating')
            : t('components.accountCards.notOnboarded'),
    }
  }),
)
</script>

<style scoped>
:global(.usage-card-foot > div) {
  display: flex;
  align-items: center;
  gap: 8px;
}

:global(.usage-card-foot .el-button) {
  padding: 0 2px;
  font-size: 10px;
}

:global(.usage-card-foot .el-button + .el-button) {
  margin-left: 0;
}

:global(.usage-card-foot .el-button svg) {
  vertical-align: -2px;
}

.platform-card-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
  padding: 16px 18px 20px;
}

.usage-card {
  position: relative;
  overflow: hidden;
  min-width: 0;
  padding: 13px 14px 11px;
  background: #232429;
  border: 1px solid #aa9516;
  border-radius: 14px;
  box-shadow:
    inset 0 0 0 1px rgba(255, 219, 52, 0.08),
    0 9px 22px rgba(0, 0, 0, 0.22);
  transition:
    transform 0.18s ease,
    border-color 0.18s ease;
}

.usage-card:hover {
  transform: translateY(-2px);
  border-color: #e0c426;
}

.usage-card-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  min-width: 0;
}

.usage-identity {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
}

:global(.usage-identity strong) {
  overflow: hidden;
  color: #d7e6f7;
  font: 700 12px/1.2 monospace;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.health-dot {
  width: 9px;
  height: 9px;
  flex: none;
  border-radius: 50%;
  background: #f3dd37;
  box-shadow: 0 0 9px rgba(243, 221, 55, 0.65);
}

.health-dot.online {
  background: #54a9ff;
  box-shadow: 0 0 9px rgba(84, 221, 189, 0.65);
}

.health-dot.attention {
  background: #ffbc4f;
  box-shadow: 0 0 9px rgba(255, 188, 79, 0.55);
}

.health-dot.unknown {
  background: #7f93aa;
  box-shadow: none;
}

.mini-badge {
  padding: 4px 7px;
  border-radius: 5px;
  font: 700 10px/1 monospace;
}

.mini-badge.green {
  background: #2a3a28;
  color: #8fcea0;
}

.mini-badge.teal {
  background: #3a2a14;
  color: #54a9ff;
}

.mini-badge.yellow {
  background: #39360e;
  color: #e7d231;
}

.mini-badge.attention {
  background: #3d1414;
  color: #ff8a80;
}

.mini-badge.danger {
  background: #5c0f0f;
  color: #ff5252;
  box-shadow: inset 0 0 0 1px rgba(255, 82, 82, 0.45);
}

.mini-badge.provider {
  background: #0077fa;
  color: white;
  text-transform: none;
}

.mini-badge.creator {
  background: #1a2a3a;
  color: #8ec8e8;
  text-transform: none;
}

.mini-badge.proxy {
  background: #1b2433;
  color: #9db4cf;
  text-transform: none;
}

.mini-badge.muted-owner {
  opacity: 0.85;
  color: #a8b4c0;
}

.locked-icon {
  margin-left: 4px;
  vertical-align: -1px;
}

.account-card-created {
  flex: none;
  font-size: 11px;
  color: var(--muted, #909399);
  font-variant-numeric: tabular-nums;
}

.mini-badge.tag {
  text-transform: none;
}

.platform-profile {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  margin-top: 9px;
  color: var(--muted, #909399);
  font-size: 11.5px;
  cursor: default;
}

.platform-profile span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.profile-diff {
  flex: none;
  font-style: normal;
  font-size: 10px;
  padding: 1px 5px;
  border-radius: 4px;
  background: rgba(252, 136, 0, 0.1);
  color: #fc8800;
}

.platform-reason {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  margin-top: 10px;
  padding: 5px 8px;
  border-radius: 6px;
  background: rgba(245, 63, 63, 0.08);
  color: #d4380d;
  font-size: 12px;
  cursor: default;
}

.platform-reason :deep(svg) {
  flex: none;
}

.platform-reason span {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.platform-reason-copy,
.delivery-error-copy {
  flex: none;
  margin: 0;
  border: 0;
  padding: 0;
  background: none;
  color: var(--accent, #409eff);
  font: inherit;
  font-size: 11px;
  cursor: pointer;
}

.platform-reason-copy:hover,
.delivery-error-copy:hover {
  text-decoration: underline;
}

.delivery-error-copy {
  margin-top: 6px;
}

.platform-status-changed {
  margin-top: 8px;
  color: var(--muted, #909399);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
}

.platform-reauth-hint {
  margin-top: 6px;
  color: #c9a227;
  font-size: 12px;
}

.usage-card-rule {
  height: 1px;
  margin: 14px 0 12px;
  background: #2a2b30;
}

.usage-stats {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 7px;
}

:global(.usage-stats small) {
  display: block;
  margin-bottom: 6px;
  color: #7187a0;
  font: 10px/1 monospace;
}

:global(.usage-stats b) {
  display: block;
  overflow: hidden;
  color: #dce7f5;
  font: 700 16px/1 monospace;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.usage-stats .blue-number {
  color: #46aefa;
}

.usage-stats .date-number {
  color: #a8d4ff;
}

.usage-card-foot {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 14px;
  color: #74899f;
  font: 10px/1 monospace;
}

:global(.usage-card-foot strong) {
  padding: 4px 7px;
  border-radius: 6px;
  background: #2a2b30;
  color: #5eaef0;
}

.platform-empty {
  grid-column: 1/-1;
  display: flex;
  min-height: 300px;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  color: #7890aa;
}

:global(.platform-empty strong) {
  color: #c8d8e8;
  font-size: 14px;
}

:global(.platform-empty span) {
  font-size: 11px;
}

@media (max-width: 1240px) {
  .platform-card-grid {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

@media (max-width: 920px) {
  .platform-card-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 620px) {
  .platform-card-grid {
    grid-template-columns: 1fr;
    padding: 12px;
  }
  .usage-card {
    border-radius: 11px;
  }
  :global(.usage-stats b) {
    font-size: 14px;
  }
}

.platform-monitor .platform-card-grid {
  padding: 14px;
  gap: 14px;
  background: linear-gradient(180deg, #f3f6fa 0%, #eef2f7 100%);
  border-top: 1px solid var(--line);
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 340px), 1fr));
  align-items: stretch;
}

.platform-monitor .usage-card {
  padding: 14px 16px 12px;
  background: linear-gradient(180deg, #ffffff 0%, #fbfcfe 100%);
  border: 1px solid #e2e8f0;
  border-radius: 12px;
  box-shadow:
    0 1px 2px rgba(28, 31, 35, 0.04),
    0 8px 20px rgba(28, 31, 35, 0.04);
  display: flex;
  flex-direction: column;
}

.platform-monitor .usage-card > :nth-last-child(2) {
  margin-bottom: 10px;
}

.platform-monitor .usage-card:hover {
  transform: translateY(-1px);
  border-color: #c9daf0;
  box-shadow: 0 4px 16px rgba(0, 119, 250, 0.08);
  background: #fff;
}

:global(.platform-monitor .usage-identity strong) {
  color: var(--ink);
  font-family: inherit;
  font-size: 15px;
  font-weight: 700;
  line-height: 1.35;
  letter-spacing: -0.01em;
}

.platform-monitor .health-dot {
  width: 8px;
  height: 8px;
  background: var(--line-strong);
  box-shadow: none;
}

.platform-monitor .health-dot.online {
  background: #3bb346;
  box-shadow: 0 0 0 3px rgba(59, 179, 70, 0.16);
}

.platform-monitor .health-dot.attention {
  background: #fc8800;
  box-shadow: 0 0 0 3px rgba(252, 136, 0, 0.16);
}

.platform-monitor .usage-card-rule {
  background: var(--line-soft);
}

:global(.platform-monitor .usage-stats small) {
  color: var(--muted);
  font-family: inherit;
  font-size: 12px;
}

:global(.platform-monitor .usage-stats b) {
  color: var(--ink);
  font-family: inherit;
  font-size: 15px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.platform-monitor .usage-stats .blue-number {
  color: var(--accent);
}

.platform-monitor .usage-stats .date-number {
  color: var(--ink-mid);
}

.platform-monitor .usage-card-foot {
  color: var(--muted);
  margin-top: auto;
  padding-top: 12px;
  border-top: 1px solid #edf1f5;
  line-height: 1.5;
  gap: 6px;
  font-family: inherit;
  font-size: 12px;
}

:global(.platform-monitor .usage-card-foot strong) {
  background: var(--tint-50);
  color: var(--accent);
  font-weight: 500;
}

.platform-monitor .mini-badge {
  border: 0;
  border-radius: 999px;
  font-family: inherit;
  font-weight: 600;
  background: #f1f4f8;
  color: var(--ink-mid);
}

.platform-monitor .mini-badge.green {
  background: rgba(59, 179, 70, 0.12);
  border-color: transparent;
  color: #2f9e3a;
}

.platform-monitor .mini-badge.teal {
  background: #eaf5ff;
  border-color: transparent;
  color: var(--accent-deep);
}

.platform-monitor .mini-badge.yellow {
  background: #fff4e5;
  border-color: transparent;
  color: #c56a00;
}

.platform-monitor .mini-badge.attention {
  background: rgba(245, 63, 63, 0.1);
  border-color: transparent;
  color: #d4380d;
}

.platform-monitor .mini-badge.danger {
  background: rgba(220, 38, 38, 0.14);
  border-color: rgba(220, 38, 38, 0.35);
  color: #c62828;
  font-weight: 700;
  box-shadow: none;
}

.platform-monitor .mini-badge.creator {
  background: #eef2ff;
  color: #4355a5;
  border-color: transparent;
}

.platform-monitor .mini-badge.proxy {
  background: #f0f7f4;
  color: #2f6b57;
}

.platform-monitor .mini-badge.tag {
  background: #f7f2ff;
  color: #6b4ea3;
}

.platform-monitor .mini-badge.attention {
  background: #ffece9;
  color: #d94836;
}

.platform-monitor .platform-reason-copy,
.platform-monitor .delivery-error-copy {
  color: var(--accent-dark, #337ecc);
}

.platform-monitor .platform-empty {
  color: #9aabb0;
}

:global(.platform-monitor .platform-empty strong) {
  color: #526773;
}

:global(.platform-monitor .platform-empty span) {
  color: #9aa7ad;
}

:global(.platform-monitor .usage-card-foot > div) {
  gap: 10px;
}

.platform-monitor .usage-card-foot {
  flex-wrap: wrap;
  row-gap: 6px;
}

.platform-monitor .usage-card-foot .card-action {
  height: 26px;
  padding: 0 8px;
  border-radius: 6px;
  font-weight: 500;
  box-shadow: none;
  flex: none;
  min-height: 26px;
  margin: 0;
}

.platform-monitor .usage-card-foot .card-action:first-of-type {
  margin-left: auto;
}

:global(.platform-monitor .usage-card-foot .card-action svg) {
  margin-left: 3px;
  vertical-align: -2px;
}

:global(.platform-monitor .usage-card-foot > span) {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-family: inherit;
  min-width: 0;
}

.platform-monitor .usage-card-head {
  align-items: flex-start;
  gap: 12px;
}

.platform-monitor .usage-identity {
  padding-top: 2px;
  flex: 1;
}

.platform-monitor .platform-profile {
  margin-top: 10px;
  padding: 6px 8px;
  border-radius: 8px;
  background: #f7f9fc;
  color: var(--muted-strong);
  font-size: 12px;
}

.platform-monitor .platform-reason {
  background: #fff1ee;
  border: 1px solid #ffd8d0;
}

.platform-monitor .platform-reauth-hint {
  margin-top: 8px;
  padding: 6px 8px;
  border-radius: 8px;
  background: #fff8e8;
  color: #9a6b00;
}

:global(.platform-monitor .platform-usage-block) {
  margin-top: 12px;
  padding: 10px;
  border-radius: 10px;
  background: #f7f9fc;
  border: 1px solid #e8eef5;
}

:global(.platform-monitor .usage-track) {
  background: #e6edf5;
  height: 7px;
}

:global(.platform-monitor .usd-number) {
  font-size: 16px;
  font-weight: 700;
}

.account-card-identity {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin: 6px 0 10px;
  padding: 6px 8px;
  border-radius: 8px;
  background: #f5f7fa;
  color: var(--muted-strong);
  font-size: 12px;
}

:global(.account-card-identity > span:first-child) {
  min-width: 0;
  overflow-wrap: anywhere;
}

.account-platform-id {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11px;
  color: var(--muted);
  background: #fff;
  border: 1px solid #e6ebf0;
  border-radius: 999px;
  padding: 1px 7px;
}

.account-card-badges {
  display: flex;
  gap: 6px;
  align-items: center;
  flex-wrap: wrap;
  margin-bottom: 2px;
}

.account-card-badges .mini-badge {
  font-family: inherit;
  font-size: 11px;
  font-weight: 600;
  line-height: 1.35;
  padding: 3px 9px;
}

.account-card-remark {
  display: flex;
  align-items: flex-start;
  gap: 5px;
  min-width: 0;
  margin-top: 8px;
  color: var(--muted-strong, #606266);
  font-size: 12px;
  line-height: 1.45;
  cursor: default;
}

.account-card-remark :deep(svg) {
  flex: none;
  margin-top: 2px;
  color: var(--muted, #909399);
}

.account-card-remark span {
  min-width: 0;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow: hidden;
  word-break: break-word;
  white-space: pre-line;
}

.account-delivery-placeholder {
  display: flex;
  align-items: center;
  flex-direction: column;
  justify-content: center;
  min-height: 148px;
  margin-top: 12px;
  padding: 18px 16px;
  border: 1px solid #e7edf3;
  border-radius: 10px;
  background: linear-gradient(180deg, #f8fafc 0%, #f3f6fa 100%);
  color: var(--muted);
  text-align: center;
  box-sizing: border-box;
}

:global(.account-delivery-placeholder > strong) {
  margin-top: 9px;
  color: #586d73;
  font-size: 13px;
}

:global(.account-delivery-placeholder > p) {
  max-width: 100%;
  margin: 7px 0 0;
  color: #87969d;
  font-family: inherit;
  font-size: 11px;
  line-height: 1.55;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 5;
  overflow: hidden;
  word-break: break-word;
}

.account-delivery-placeholder.progress {
  background: #f8fbff;
  border-color: #dae7f5;
  color: #6c9bc5;
}

.account-delivery-placeholder.danger {
  background: #fffafa;
  border-color: #f0dddd;
  color: #ce8d86;
}

.account-delivery-placeholder.warning {
  background: #fffdf8;
  border-color: #eee4ce;
  color: #c3a05e;
}

.account-material-status {
  display: flex;
  gap: 12px;
  flex-wrap: wrap;
  justify-content: center;
  margin-top: 13px;
  color: #82938a;
  font-size: 10px;
}

@media (max-width: 620px) {
  .platform-monitor .usage-card {
    padding: 15px;
  }
}
</style>
