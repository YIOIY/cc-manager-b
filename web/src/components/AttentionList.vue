<template>
  <section class="dashboard-panel attention-panel">
    <div class="dashboard-panel-head">
      <div>
        <h2>{{ t('dashboard.attention.title') }}</h2>
        <p class="panel-sub">{{ t('dashboard.attention.sub') }}</p>
      </div>
      <el-button v-if="items.length" text type="primary" @click="emit('all')"
        >{{ t('dashboard.attention.viewAll') }} <ArrowUpRight :size="14"
      /></el-button>
    </div>
    <div v-if="summary.length" class="attention-summary">
      <span v-for="s in summary" :key="s.kind"
        >{{ s.label }} <b>{{ s.count }}</b></span
      >
    </div>
    <ul v-if="items.length" class="attention-list">
      <li
        v-for="item in items"
        :key="item.kind + ':' + item.upstream_id + ':' + item.account_id"
        :data-attention="item.upstream_id || item.account_id"
        :class="'severity-' + item.severity"
        role="button"
        tabindex="0"
        @click="emit('open', item)"
        @keyup.enter="emit('open', item)"
      >
        <i class="attention-dot"></i>
        <div class="attention-account">
          <strong :title="item.account">{{ item.account || aliasOf(item) || item.upstream_id }}</strong>
          <small v-if="aliasOf(item) && aliasOf(item) !== item.account" :title="item.alias">{{ aliasOf(item) }}</small>
        </div>
        <div class="attention-what">
          <span class="attention-label">{{ attentionLabel(item) }}</span>
          <small v-if="item.detail" :title="item.detail">{{ item.detail }}</small>
        </div>
        <ArrowUpRight :size="14" class="attention-arrow" />
      </li>
    </ul>
    <div v-else class="dashboard-muted attention-empty">
      {{
        failed
          ? t('dashboard.attention.loadFailed')
          : loading
            ? t('common.loadingRead')
            : t('dashboard.attention.empty')
      }}
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowUpRight } from 'lucide-vue-next'
import type { AttentionItem, AttentionKind } from '../types/api'
import { attentionLabel } from '../model/dashboard'
import { shortPlatformAlias } from '../model/platform-card'

const { t } = useI18n()

function aliasOf(item: AttentionItem) {
  return shortPlatformAlias(item.alias)
}

const props = defineProps<{
  items: AttentionItem[]
  counts: Partial<Record<AttentionKind, number>>
  failed?: boolean
  loading: boolean
}>()
const emit = defineEmits<{ open: [item: AttentionItem]; all: [] }>()

const kindLabels = computed((): Record<AttentionKind, string> => ({
  near_limit: t('dashboard.attention.kinds.near_limit'),
  banned: t('dashboard.attention.kinds.banned'),
  expiring: t('dashboard.attention.kinds.expiring'),
  missing: t('dashboard.attention.kinds.missing'),
  profile_diff: t('dashboard.attention.kinds.profile_diff'),
}))
const summary = computed(() =>
  (Object.keys(kindLabels.value) as AttentionKind[])
    .map((kind) => ({ kind, label: kindLabels.value[kind], count: props.counts[kind] || 0 }))
    .filter((s) => s.count > 0),
)
</script>

<style scoped>
.attention-summary {
  display: flex;
  flex-wrap: wrap;
  gap: 14px;
  margin-bottom: 12px;
  font-size: 12px;
  color: var(--text-secondary, #606266);
}
.attention-summary b {
  margin-left: 2px;
  color: var(--text-primary, #303133);
}
.attention-list {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
}
.attention-list li {
  display: grid;
  grid-template-columns: 10px minmax(0, 1.1fr) minmax(0, 1fr) 16px;
  align-items: center;
  gap: 12px;
  padding: 10px 6px;
  border-top: 1px solid var(--line-tint, #eef2f2);
  cursor: pointer;
  border-radius: 8px;
}
.attention-list li:first-child {
  border-top: 0;
}
.attention-list li:hover {
  background: var(--tint-50);
}
.attention-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: #93a3ab;
}
.severity-danger .attention-dot {
  background: var(--el-color-danger);
}
.severity-warn .attention-dot {
  background: var(--el-color-warning);
}
.attention-account,
.attention-what {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.attention-account strong,
.attention-account small,
.attention-what small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.attention-account strong {
  font-size: 13px;
  font-weight: 500;
  font-family: inherit;
}
.attention-account small,
.attention-what small {
  font-size: 11px;
  color: var(--text-tertiary, #909399);
}
.attention-label {
  font-size: 13px;
}
.severity-danger .attention-label {
  color: var(--el-color-danger);
  font-weight: 600;
}
.severity-warn .attention-label {
  color: #b06b1d;
}
.attention-arrow {
  color: #93a3ab;
}
.attention-empty {
  padding: 18px 0 6px;
}
</style>
