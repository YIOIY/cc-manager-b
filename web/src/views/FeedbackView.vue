<template>
  <PageHead
    eyebrow="USER VOICE"
    :title="t('feedback.title')"
    :description="canManage ? t('feedback.descManage') : t('feedback.descSelf')"
  >
    <el-button type="primary" @click="openFeedback()"
      ><MessageSquarePlus :size="15" />{{ t('feedback.submit') }}</el-button
    >
  </PageHead>
  <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" />

  <section class="voice-panel">
    <div class="voice-toolbar">
      <div class="voice-status" role="tablist" :aria-label="t('feedback.ui.filterStatusAria')">
        <button
          type="button"
          role="tab"
          :aria-selected="status === ''"
          :class="{ active: status === '' }"
          data-status=""
          @click="setStatus('')"
        >
          {{ t('common.all') }} <b>{{ totalAll }}</b>
        </button>
        <button
          v-for="s in feedbackStatuses"
          :key="s.value"
          type="button"
          role="tab"
          :aria-selected="status === s.value"
          :class="{ active: status === s.value }"
          :data-status="s.value"
          @click="setStatus(s.value)"
        >
          {{ t(`feedback.statuses.${s.value}`) }} <b>{{ counts[s.value] ?? 0 }}</b>
        </button>
      </div>
      <div class="voice-filters">
        <el-select
          v-model="kind"
          :placeholder="t('feedback.allTypes')"
          clearable
          :aria-label="t('feedback.ui.filterTypeAria')"
          @change="reload"
        >
          <el-option :label="t('feedback.allTypes')" value="" />
          <el-option v-for="k in feedbackKinds" :key="k.value" :label="t(k.labelKey)" :value="k.value" />
        </el-select>
        <el-input
          v-model="keyword"
          clearable
          :placeholder="t('feedback.searchPlaceholder')"
          :aria-label="t('feedback.ui.searchAria')"
          @keyup.enter="reload"
          @clear="reload"
        />
      </div>
    </div>

    <ul v-if="items.length" class="voice-list">
      <li v-for="item in items" :key="item.id" :data-feedback="item.id" :class="'kind-' + item.kind">
        <div class="voice-head">
          <span class="voice-kind">{{ feedbackKindLabel(item.kind) }}</span>
          <strong>{{ item.title }}</strong>
          <el-tag size="small" :type="feedbackStatusOf(item.status).tone">{{
            feedbackStatusOf(item.status).label
          }}</el-tag>
        </div>
        <p class="voice-body">{{ item.body }}</p>
        <div class="voice-meta">
          <span v-if="canManage || !item.mine">{{ item.username }}</span>
          <time :datetime="item.created_at">{{ formatDateTime(item.created_at) }}</time>
          <span v-if="item.page"
            >{{ t('feedback.ui.metaPage') }} <code>{{ item.page }}</code></span
          >
          <span v-if="item.context.error_code"
            >{{ t('feedback.ui.metaErrorCode') }} <code>{{ item.context.error_code }}</code></span
          >
          <span v-if="item.context.request_id"
            >{{ t('feedback.ui.metaRequestId') }} <code>{{ item.context.request_id }}</code></span
          >
          <span v-if="canManage && item.app_version"
            >{{ t('feedback.ui.metaVersion') }} <code>{{ item.app_version }}</code></span
          >
        </div>
        <div v-if="item.reply" class="voice-reply">
          <span
            >{{ t('feedback.ui.adminReply', { name: item.handled_by || t('feedback.ui.adminDefault') })
            }}<template v-if="item.handled_at">，{{ formatDateTime(item.handled_at) }}</template></span
          >
          <p>{{ item.reply }}</p>
        </div>

        <template v-if="canManage">
          <div v-if="editing === item.id" class="voice-handle">
            <label>
              <span>{{ t('feedback.ui.statusLabel') }}</span>
              <el-select v-model="draft.status" :aria-label="t('feedback.ui.statusLabel')">
                <el-option
                  v-for="s in feedbackStatuses"
                  :key="s.value"
                  :label="t(`feedback.statuses.${s.value}`)"
                  :value="s.value"
                />
              </el-select>
            </label>
            <label class="grow">
              <span>{{ t('feedback.ui.replyLabel') }}</span>
              <el-input
                v-model="draft.reply"
                type="textarea"
                :rows="3"
                maxlength="1000"
                show-word-limit
                :placeholder="t('feedback.ui.replyPlaceholder')"
              />
            </label>
            <p v-if="saveError" class="voice-save-error" role="alert">{{ saveError }}</p>
            <div class="voice-handle-actions">
              <el-button :disabled="saving" @click="editing = ''">{{ t('common.cancel') }}</el-button>
              <el-button type="primary" :loading="saving" @click="save(item)">{{
                t('feedback.ui.saveResult')
              }}</el-button>
            </div>
          </div>
          <el-button v-else text type="primary" class="voice-handle-open" data-handle @click="startHandling(item)">
            {{ item.reply || item.status !== 'open' ? t('feedback.ui.editHandle') : t('feedback.ui.handle') }}
          </el-button>
        </template>
      </li>
    </ul>
    <div v-else-if="!error" class="voice-empty">
      <template v-if="loading">{{ t('common.loadingRead') }}</template>
      <template v-else-if="filtered">{{ t('feedback.ui.noMatch') }}</template>
      <template v-else>
        <strong>{{ t('feedback.ui.emptyTitle') }}</strong>
        <span>{{ t('feedback.ui.emptyHint') }}</span>
      </template>
    </div>

    <el-pagination
      v-if="total > pageSize"
      class="voice-pager"
      layout="prev, pager, next"
      :total="total"
      :page-size="pageSize"
      :current-page="page"
      @current-change="goToPage"
    />
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessageSquarePlus } from 'lucide-vue-next'
import PageHead from '../components/PageHead.vue'
import { api, errorMessage } from '../api'
import type { Feedback, FeedbackList, FeedbackStatus } from '../types/api'
import { feedbackChanged, openFeedback, refreshFeedbackSummary } from '../composables/useFeedback'
import { feedbackKindLabel, feedbackKinds, feedbackStatusOf, feedbackStatuses } from '../model/feedback'
import { formatDateTime } from '../utils/format'

const { t } = useI18n()
const pageSize = 20
const items = ref<Feedback[]>([])
const counts = ref<Partial<Record<FeedbackStatus, number>>>({})
const total = ref(0)
const canManage = ref(false)
const loading = ref(false)
const error = ref('')
const status = ref<FeedbackStatus | ''>('')
const kind = ref('')
const keyword = ref('')
const page = ref(1)

const totalAll = computed(() => Object.values(counts.value).reduce((n, c) => n + (c || 0), 0))
const filtered = computed(() => !!status.value || !!kind.value || !!keyword.value.trim())

async function load() {
  loading.value = true
  const params = new URLSearchParams({ page: String(page.value), page_size: String(pageSize) })
  if (status.value) params.set('status', status.value)
  if (kind.value) params.set('kind', kind.value)
  if (keyword.value.trim()) params.set('q', keyword.value.trim())
  try {
    const data = (await api<FeedbackList>('/feedback?' + params.toString())).data
    items.value = data.items
    counts.value = data.counts
    total.value = data.pagination.total
    canManage.value = data.can_manage
    error.value = ''
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    loading.value = false
  }
}
function reload() {
  page.value = 1
  void load()
}
function setStatus(next: FeedbackStatus | '') {
  status.value = next
  reload()
}
function goToPage(next: number) {
  page.value = next
  void load()
}

// Handling one item at a time, inline.
const editing = ref('')
const draft = ref<{ status: FeedbackStatus; reply: string }>({ status: 'open', reply: '' })
const saving = ref(false)
const saveError = ref('')
function startHandling(item: Feedback) {
  editing.value = item.id
  draft.value = { status: item.status, reply: item.reply }
  saveError.value = ''
}
async function save(item: Feedback) {
  if (saving.value) return
  saving.value = true
  saveError.value = ''
  try {
    await api('/feedback/' + item.id, {
      method: 'PATCH',
      body: JSON.stringify({
        status: draft.value.status,
        reply: draft.value.reply.trim(),
        expected_version: item.version,
      }),
    })
    editing.value = ''
    await load()
    void refreshFeedbackSummary()
  } catch (e) {
    saveError.value = errorMessage(e)
  } finally {
    saving.value = false
  }
}

watch(feedbackChanged, reload)
onMounted(load)
</script>

<style scoped>
.voice-panel {
  margin-top: 8px;
  padding: 18px 22px 22px;
  background: var(--surface);
  border: 1px solid var(--line-tint);
  border-radius: 14px;
}
.voice-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding-bottom: 14px;
  border-bottom: 1px solid var(--line-soft);
}
.voice-status {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.voice-status button {
  padding: 6px 12px;
  border: 1px solid transparent;
  border-radius: 99px;
  background: transparent;
  color: var(--muted-strong);
  font: inherit;
  font-size: 13px;
  cursor: pointer;
}
.voice-status button b {
  margin-left: 3px;
  color: var(--ink-mid);
  font-family: 'ui-monospace', ui-monospace, monospace;
}
.voice-status button:hover,
.voice-status button:focus-visible {
  background: #eaf5ff;
  outline: none;
}
.voice-status button.active {
  border-color: #cfe6df;
  background: #d6eaff;
  color: var(--accent-deep);
  font-weight: 600;
}
.voice-filters {
  display: flex;
  gap: 8px;
}
.voice-filters :deep(.el-select) {
  width: 130px;
}
.voice-filters :deep(.el-input) {
  width: 230px;
}
.voice-list {
  list-style: none;
  margin: 0;
  padding: 0;
}
.voice-list li {
  padding: 16px 4px 16px 16px;
  border-bottom: 1px solid var(--line-soft);
  border-left: 3px solid transparent;
}
.voice-list li:last-child {
  border-bottom: 0;
}
/* The left rule tells the kinds apart without reading the label. */
.voice-list li.kind-problem {
  border-left-color: #e0a030;
}
.voice-list li.kind-suggestion {
  border-left-color: var(--accent);
}
.voice-list li.kind-other {
  border-left-color: #c9d3d6;
}
.voice-head {
  display: flex;
  align-items: center;
  gap: 10px;
}
.voice-kind {
  flex: none;
  color: var(--muted-strong);
  font-size: 12px;
}
.voice-head strong {
  flex: 1;
  min-width: 0;
  color: var(--ink-soft);
  font-size: 15px;
  overflow-wrap: anywhere;
}
.voice-body {
  max-width: 820px;
  margin: 8px 0 10px;
  color: #33474f;
  font-size: 14px;
  line-height: 1.75;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.voice-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 16px;
  color: var(--muted-soft);
  font-size: 12px;
}
.voice-meta code {
  color: var(--muted-strong);
  font:
    11.5px 'ui-monospace',
    ui-monospace,
    monospace;
}
.voice-reply {
  max-width: 820px;
  margin-top: 12px;
  padding: 11px 14px;
  border-radius: 10px;
  background: #eaf5ff;
  border: 1px solid #d6eaff;
}
.voice-reply span {
  color: #4d7a70;
  font-size: 12px;
}
.voice-reply p {
  margin: 4px 0 0;
  color: #24453d;
  font-size: 14px;
  line-height: 1.7;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.voice-handle-open {
  margin-top: 6px;
  padding-left: 0;
}
.voice-handle {
  display: flex;
  flex-wrap: wrap;
  gap: 12px 16px;
  max-width: 820px;
  margin-top: 12px;
  padding: 14px;
  border: 1px dashed var(--line-tint);
  border-radius: 10px;
}
.voice-handle label {
  display: flex;
  flex-direction: column;
  gap: 6px;
  color: var(--muted-strong);
  font-size: 12px;
}
.voice-handle label :deep(.el-select) {
  width: 140px;
}
.voice-handle label.grow {
  flex: 1;
  min-width: 260px;
}
.voice-save-error {
  flex-basis: 100%;
  margin: 0;
  color: var(--danger);
  font-size: 12.5px;
}
.voice-handle-actions {
  flex-basis: 100%;
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}
.voice-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  padding: 46px 0 34px;
  color: var(--muted-strong);
  font-size: 13px;
  text-align: center;
}
.voice-empty strong {
  color: var(--ink-soft);
  font-size: 16px;
}
.voice-pager {
  justify-content: center;
  margin-top: 16px;
}
@media (max-width: 760px) {
  .voice-filters {
    width: 100%;
  }
  .voice-filters :deep(.el-input) {
    flex: 1;
    width: auto;
  }
  .voice-head {
    flex-wrap: wrap;
  }
}
</style>
