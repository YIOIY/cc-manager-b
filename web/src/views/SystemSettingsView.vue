<template>
  <PageHead eyebrow="SYSTEM" :title="t('settings.title')" :description="t('settings.description')">
    <el-button :loading="loading" :disabled="saving" @click="load"
      ><RefreshCw :size="15" />{{ t('common.refresh') }}</el-button
    >
    <el-button v-if="canEdit" type="primary" :loading="saving" :disabled="!dirty || loading || !draft" @click="save">{{
      t('common.save')
    }}</el-button>
  </PageHead>
  <el-alert v-if="error" :title="error" type="error" show-icon :closable="false" />

  <section v-loading="loading" class="sys-panel panel" :aria-label="t('settings.panelAria')">
    <div class="sys-heading">
      <span class="heading-icon small"><SlidersHorizontal :size="18" /></span>
      <div class="sys-title">
        <h2>{{ t('settings.onboardLimits') }}</h2>
        <p>{{ t('settings.onboardLimitsHint') }}</p>
      </div>
      <span v-if="dirty" class="sys-dirty">{{ t('settings.unsavedChanges') }}</span>
    </div>

    <div v-if="saved" class="sys-summary">
      <div class="sys-summary-item">
        <span>{{ t('settings.dailyCap') }}</span>
        <strong>{{
          saved.daily_onboard_max > 0 ? t('common.unitCount', { n: saved.daily_onboard_max }) : t('common.unlimited')
        }}</strong>
      </div>
      <div class="sys-summary-item">
        <span>{{ t('settings.onboardWindow') }}</span>
        <strong>{{
          saved.onboard_window_start && saved.onboard_window_end
            ? saved.onboard_window_start + ' – ' + saved.onboard_window_end
            : t('common.allDay')
        }}</strong>
      </div>
      <div class="sys-summary-item">
        <span>{{ t('settings.timezone') }}</span>
        <strong>Asia/Shanghai</strong>
      </div>
    </div>

    <el-form v-if="draft" class="sys-form" label-position="top" :disabled="!canEdit || saving">
      <div class="sys-blocks">
        <fieldset class="sys-block">
          <legend>{{ t('settings.maxDailyOnboard') }}</legend>
          <div class="sys-block-body">
            <el-input-number
              v-model="draft.daily_onboard_max"
              :min="0"
              :max="100000"
              :step="1"
              controls-position="right"
            />
            <p class="sys-hint">{{ t('settings.maxDailyHint') }}</p>
          </div>
        </fieldset>

        <fieldset class="sys-block">
          <legend>{{ t('settings.dailyWindow') }}</legend>
          <div class="sys-block-body">
            <div class="sys-window-mode" role="group" :aria-label="t('settings.windowModeAria')">
              <button
                type="button"
                class="sys-mode"
                :class="{ 'is-active': !windowEnabled }"
                :disabled="!canEdit || saving"
                @click="windowEnabled = false"
              >
                <strong>{{ t('settings.allDayTitle') }}</strong>
                <small>{{ t('settings.allDaySub') }}</small>
              </button>
              <button
                type="button"
                class="sys-mode"
                :class="{ 'is-active': windowEnabled }"
                :disabled="!canEdit || saving"
                @click="windowEnabled = true"
              >
                <strong>{{ t('settings.windowTitle') }}</strong>
                <small>{{ t('settings.windowSub') }}</small>
              </button>
            </div>

            <div v-if="windowEnabled" class="sys-window-pickers">
              <el-form-item :label="t('common.start')" class="sys-time-item">
                <el-time-select
                  v-model="draft.onboard_window_start"
                  start="00:00"
                  step="00:30"
                  end="23:30"
                  :placeholder="t('common.start')"
                />
              </el-form-item>
              <span class="sys-sep" aria-hidden="true">{{ t('common.to') }}</span>
              <el-form-item :label="t('common.end')" class="sys-time-item">
                <el-time-select
                  v-model="draft.onboard_window_end"
                  start="00:00"
                  step="00:30"
                  end="23:30"
                  :placeholder="t('common.end')"
                />
              </el-form-item>
            </div>
            <p class="sys-hint">{{ t('settings.windowHint') }}</p>
          </div>
        </fieldset>
      </div>
    </el-form>

    <p v-if="!canEdit" class="sys-readonly">{{ t('settings.readonly') }}</p>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RefreshCw, SlidersHorizontal } from 'lucide-vue-next'
import PageHead from '../components/PageHead.vue'
import { api, errorMessage } from '../api'
import { useSession } from '../composables/useSession'
import type { SystemSettings } from '../types/api'

const { t } = useI18n()
const { can } = useSession()
const canEdit = computed(() => can('settings.manage'))

const loading = ref(false)
const saving = ref(false)
const error = ref('')
const saved = ref<SystemSettings | null>(null)
const draft = ref<SystemSettings | null>(null)
const windowEnabled = ref(false)

const dirty = computed(() => {
  if (!saved.value || !draft.value) return false
  const s = saved.value
  const d = draft.value
  return (
    s.daily_onboard_max !== d.daily_onboard_max ||
    s.onboard_window_start !== d.onboard_window_start ||
    s.onboard_window_end !== d.onboard_window_end
  )
})

watch(windowEnabled, (on) => {
  if (!draft.value) return
  if (!on) {
    draft.value.onboard_window_start = ''
    draft.value.onboard_window_end = ''
    return
  }
  if (!draft.value.onboard_window_start) draft.value.onboard_window_start = '09:00'
  if (!draft.value.onboard_window_end) draft.value.onboard_window_end = '18:00'
})

async function load() {
  loading.value = true
  error.value = ''
  try {
    const res = await api<SystemSettings>('/system-settings')
    saved.value = { ...res.data }
    draft.value = { ...res.data }
    windowEnabled.value = !!(res.data.onboard_window_start && res.data.onboard_window_end)
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    loading.value = false
  }
}

async function save() {
  if (!draft.value || !canEdit.value || saving.value) return
  if (windowEnabled.value && (!draft.value.onboard_window_start || !draft.value.onboard_window_end)) {
    error.value = t('settings.windowIncomplete')
    return
  }
  saving.value = true
  error.value = ''
  try {
    const payload: SystemSettings = {
      ...draft.value,
      onboard_window_start: windowEnabled.value ? draft.value.onboard_window_start : '',
      onboard_window_end: windowEnabled.value ? draft.value.onboard_window_end : '',
    }
    const res = await api<SystemSettings>('/system-settings', {
      method: 'PUT',
      body: JSON.stringify(payload),
    })
    saved.value = { ...res.data }
    draft.value = { ...res.data }
    windowEnabled.value = !!(res.data.onboard_window_start && res.data.onboard_window_end)
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.sys-panel {
  padding: 18px 20px 20px;
  max-width: 720px;
}
.sys-heading {
  display: flex;
  align-items: center;
  gap: 12px;
}
.sys-title {
  flex: 1;
  min-width: 0;
}
.sys-title h2 {
  margin: 0;
  font-size: 15px;
  font-weight: 700;
  color: var(--ink);
}
.sys-title p {
  margin: 3px 0 0;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.5;
}
.sys-dirty {
  flex: none;
  padding: 3px 8px;
  border-radius: 6px;
  background: #fff6e5;
  color: #a56a12;
  font-size: 12px;
  font-weight: 600;
}
.sys-summary {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
  margin-top: 14px;
}
.sys-summary-item {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 12px 14px;
  border: 1px solid var(--line);
  border-radius: 10px;
  background: #fafbfc;
}
.sys-summary-item span {
  color: var(--muted);
  font-size: 11px;
}
.sys-summary-item strong {
  font-size: 16px;
  font-weight: 700;
  color: var(--ink);
  letter-spacing: 0.01em;
}
.sys-form {
  margin-top: 16px;
}
.sys-blocks {
  display: grid;
  gap: 12px;
}
.sys-block {
  margin: 0;
  padding: 0;
  border: 1px solid var(--line);
  border-radius: 10px;
  min-width: 0;
}
.sys-block legend {
  margin-left: 12px;
  padding: 0 6px;
  font-size: 13px;
  font-weight: 700;
  color: var(--ink);
}
.sys-block-body {
  padding: 12px 14px 14px;
}
.sys-hint {
  margin: 10px 0 0;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.5;
}
.sys-window-mode {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
}
.sys-mode {
  display: grid;
  gap: 2px;
  padding: 10px 12px;
  text-align: left;
  border: 1px solid var(--line);
  border-radius: 9px;
  background: var(--surface);
  font: inherit;
  cursor: pointer;
  transition:
    border-color 0.15s,
    background 0.15s;
}
.sys-mode:hover:not(:disabled) {
  border-color: #b9c3d2;
}
.sys-mode:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}
.sys-mode.is-active {
  border-color: var(--accent);
  background: var(--tint-50, #eef6ff);
}
.sys-mode strong {
  font-size: 13px;
  color: var(--ink);
}
.sys-mode small {
  font-size: 11.5px;
  color: var(--muted);
}
.sys-window-pickers {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: 10px 12px;
  margin-top: 12px;
}
.sys-time-item {
  margin-bottom: 0;
  flex: 1 1 140px;
  max-width: 200px;
}
.sys-sep {
  color: var(--muted);
  font-size: 13px;
  padding-bottom: 8px;
}
.sys-readonly {
  margin: 14px 0 0;
  color: var(--muted);
  font-size: 12px;
}
@media (max-width: 700px) {
  .sys-summary {
    grid-template-columns: 1fr;
  }
  .sys-window-mode {
    grid-template-columns: 1fr;
  }
}
</style>
