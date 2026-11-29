<template>
  <el-dialog v-model="open" :title="t('feedback.dialog.title')" width="560px" destroy-on-close append-to-body>
    <template v-if="!sent">
      <ErrorNotice :error="notice" compact closable @close="notice = null" />
      <el-form label-position="top" @submit.prevent="submit">
        <el-form-item :label="t('feedback.dialog.type')">
          <div class="feedback-kinds">
            <el-radio-group v-model="form.kind">
              <el-radio-button v-for="k in feedbackKinds" :key="k.value" :value="k.value">{{
                t(k.labelKey)
              }}</el-radio-button>
            </el-radio-group>
          </div>
        </el-form-item>
        <el-form-item :label="t('feedback.dialog.description')" required :error="fieldErrors.body">
          <el-input
            v-model="form.body"
            type="textarea"
            :rows="5"
            maxlength="2000"
            show-word-limit
            :placeholder="t('feedback.dialog.descriptionPlaceholder')"
          />
        </el-form-item>
        <el-form-item :label="t('feedback.dialog.titleField')" :error="fieldErrors.title">
          <el-input v-model="form.title" maxlength="80" :placeholder="t('feedback.dialog.titlePlaceholder')" />
        </el-form-item>
      </el-form>
      <div class="feedback-context">
        <span>{{ t('feedback.dialog.contextIntro') }}</span>
        <ul>
          <li>
            {{ t('feedback.dialog.currentPage') }} <code>{{ page }}</code>
          </li>
          <li v-if="prefill?.errorCode">
            {{ t('feedback.dialog.errorCode') }} <code>{{ prefill.errorCode }}</code>
          </li>
          <li v-if="prefill?.requestId">
            {{ t('feedback.dialog.requestId') }} <code>{{ prefill.requestId }}</code>
          </li>
          <li>{{ t('feedback.dialog.browserInfo') }}</li>
        </ul>
        <small>{{ t('feedback.dialog.privacyNote') }}</small>
      </div>
    </template>
    <div v-else class="feedback-sent" role="status">
      <CircleCheck :size="30" />
      <strong>{{ t('feedback.dialog.sentTitle') }}</strong>
      <p>{{ t('feedback.dialog.sentBody') }}</p>
    </div>
    <template #footer>
      <template v-if="!sent">
        <el-button :disabled="saving" @click="open = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="saving" @click="submit">{{ t('feedback.dialog.submit') }}</el-button>
      </template>
      <template v-else>
        <el-button @click="open = false">{{ t('common.close') }}</el-button>
        <el-button type="primary" @click="goToList">{{ t('feedback.dialog.viewMine') }}</el-button>
      </template>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { CircleCheck } from 'lucide-vue-next'
import { api, ApiError } from '../api'
import { applyFieldErrors } from '../errors'
import ErrorNotice from './ErrorNotice.vue'
import { feedbackChanged, refreshFeedbackSummary, useFeedbackDialog } from '../composables/useFeedback'
import { feedbackKinds } from '../model/feedback'
import type { FeedbackKind } from '../types/api'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const { open, prefill } = useFeedbackDialog()

const blank = () => ({ kind: 'problem' as FeedbackKind, title: '', body: '' })
const form = ref(blank())
const saving = ref(false)
const sent = ref(false)
const notice = ref<unknown | null>(null)
const fieldErrors = ref<Record<string, string>>({})

// Only the path: a query string can hold search terms such as an account email.
const page = computed(() => route.path || '/')

watch(open, (isOpen) => {
  if (!isOpen) return
  form.value = { ...blank(), title: prefill.value?.title ?? '' }
  sent.value = false
  notice.value = null
  fieldErrors.value = {}
})

async function submit() {
  if (saving.value) return
  fieldErrors.value = {}
  notice.value = null
  const body = form.value.body.trim()
  if (!body) {
    fieldErrors.value = { body: t('feedback.dialog.bodyRequired') }
    return
  }
  const context: Record<string, string> = {}
  if (prefill.value?.errorCode) context.error_code = prefill.value.errorCode
  if (prefill.value?.requestId) context.request_id = prefill.value.requestId
  if (typeof navigator !== 'undefined' && navigator.userAgent) context.user_agent = navigator.userAgent
  if (typeof window !== 'undefined') context.viewport = `${window.innerWidth}x${window.innerHeight}`
  saving.value = true
  try {
    await api('/feedback', {
      method: 'POST',
      body: JSON.stringify({ kind: form.value.kind, title: form.value.title.trim(), body, page: page.value, context }),
    })
    sent.value = true
    feedbackChanged.value++
    void refreshFeedbackSummary()
  } catch (e) {
    notice.value = e
    if (e instanceof ApiError && e.fields.length) fieldErrors.value = applyFieldErrors(e.fields)
  } finally {
    saving.value = false
  }
}
function goToList() {
  open.value = false
  router.push({ name: 'feedback' })
}
</script>

<style scoped>
/* The chosen kind uses the app's own accent instead of the library's blue. */
.feedback-kinds :deep(.el-radio-button__original-radio:checked + .el-radio-button__inner) {
  background-color: var(--accent, #0077fa);
  border-color: var(--accent, #0077fa);
  box-shadow: -1px 0 0 0 var(--accent, #0077fa);
}
.feedback-kinds :deep(.el-radio-button__original-radio:checked + .el-radio-button__inner:hover) {
  color: var(--accent-deep, #0062d6);
}
.feedback-kinds :deep(.el-radio-button__original-radio:checked + .el-radio-button__inner:hover) {
  color: #fff;
}
.feedback-context {
  padding: 11px 14px;
  border-radius: 10px;
  background: var(--surface-soft, #fafbfc);
  border: 1px solid var(--line-soft, #f0f1f2);
  color: var(--muted-strong, #55595e);
  font-size: 12.5px;
  line-height: 1.7;
}
.feedback-context ul {
  margin: 4px 0 6px;
  padding-left: 18px;
}
.feedback-context code {
  padding: 0 5px;
  border-radius: 4px;
  background: #d6eaff;
  color: var(--ink-soft, #1c1f23);
  font:
    12px 'ui-monospace',
    ui-monospace,
    monospace;
}
.feedback-context small {
  color: var(--muted-soft, #888d92);
}
.feedback-sent {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  padding: 18px 0 8px;
  color: var(--accent-deep, #0062d6);
  text-align: center;
}
.feedback-sent strong {
  color: var(--ink-soft, #1c1f23);
  font-size: 17px;
}
.feedback-sent p {
  margin: 0;
  color: var(--muted-strong, #55595e);
  font-size: 13px;
}
</style>
