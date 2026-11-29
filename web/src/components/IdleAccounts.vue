<template>
  <section class="dashboard-panel idle-panel">
    <div class="dashboard-panel-head">
      <div>
        <h2>{{ t('dashboard.idle.title') }}</h2>
        <p class="panel-sub">{{ t('dashboard.idle.sub') }}</p>
      </div>
    </div>
    <ul v-if="rows.length" class="idle-list">
      <li
        v-for="row in rows"
        :key="row.account_id"
        :data-idle="row.account_id"
        role="button"
        tabindex="0"
        @click="emit('open', row)"
        @keyup.enter="emit('open', row)"
      >
        <div class="idle-account">
          <strong :title="row.account">{{ row.account || shortPlatformAlias(row.alias) }}</strong>
          <small v-if="accountMeta(row)" class="meta" :title="accountMeta(row)">{{ accountMeta(row) }}</small>
          <small v-if="shortPlatformAlias(row.alias)">{{ shortPlatformAlias(row.alias) }}</small>
        </div>
        <span class="idle-week" :title="t('dashboard.idle.weekUsed')">7d {{ percent(row.week_percent) }}</span>
        <span class="idle-left" :class="{ soon: row.days_left !== null && row.days_left <= 7 }" :title="row.plan_end">{{
          row.days_left === null
            ? t('dashboard.idle.expiryUnknown')
            : t('dashboard.idle.daysLeft', { n: row.days_left })
        }}</span>
      </li>
    </ul>
    <div v-else class="dashboard-muted idle-empty">
      {{ failed ? t('dashboard.idle.loadFailed') : loading ? t('dashboard.idle.loading') : t('dashboard.idle.empty') }}
    </div>
  </section>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { IdleRow } from '../types/api'
import { shortPlatformAlias } from '../model/platform-card'

const { t } = useI18n()

defineProps<{ rows: IdleRow[]; loading: boolean; failed?: boolean }>()
const emit = defineEmits<{ open: [row: IdleRow] }>()

function ownerLabel(row: IdleRow) {
  return (row.created_by_nickname || row.created_by_username || '').trim()
}

function accountMeta(row: IdleRow) {
  const parts: string[] = []
  if (row.platform_account_id) parts.push('ID ' + row.platform_account_id)
  const owner = ownerLabel(row)
  if (owner) parts.push(t('dashboard.quota.owner', { name: owner }))
  return parts.join(' · ')
}

function percent(value: number | null) {
  return value === null ? '—' : Math.round(value) + '%'
}
</script>

<style scoped>
.idle-list {
  list-style: none;
  margin: 0;
  padding: 0;
}
.idle-list li {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 72px 88px;
  gap: 12px;
  align-items: center;
  padding: 9px 6px;
  border-bottom: 1px solid var(--line-soft);
  cursor: pointer;
  border-radius: 8px;
}
.idle-list li:last-child {
  border-bottom: 0;
}
.idle-list li:hover,
.idle-list li:focus-visible {
  background: #eaf5ff;
  outline: none;
}
.idle-account {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}
.idle-account strong,
.idle-account small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.idle-account strong {
  color: var(--ink);
  font: 500 13px/1.5 inherit;
}
.idle-account small {
  color: var(--muted-soft);
  font-size: 11px;
}
.idle-account small.meta {
  color: var(--muted);
}
.idle-week,
.idle-left {
  font-size: 12px;
  color: var(--ink-mid);
  font-variant-numeric: tabular-nums;
}
.idle-left.soon {
  color: var(--danger);
  font-weight: 600;
}
.idle-empty {
  padding: 18px 0 6px;
}
</style>
