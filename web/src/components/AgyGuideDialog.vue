<template>
  <el-dialog
    :model-value="modelValue"
    :title="t('components.agyGuide.title')"
    width="740px"
    append-to-body
    class="copilot-guide-dialog agy-guide-dialog"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <p class="copilot-guide-subtitle">{{ t('components.agyGuide.lead') }}</p>

    <div class="copilot-guide-body">
      <section class="copilot-guide-section">
        <h3>{{ t('components.agyGuide.sec1Title') }}</h3>
        <div class="agy-guide-mode-stack">
          <div class="copilot-guide-mode-card">
            <strong>{{ t('components.agyGuide.modeOneClickTitle') }}</strong>
            <p>{{ t('components.agyGuide.modeOneClickDesc') }}</p>
          </div>

          <div class="copilot-guide-mode-card">
            <strong>{{ t('components.agyGuide.modeRtTitle') }}</strong>
            <p>{{ t('components.agyGuide.modeRtDesc') }}</p>
            <div class="copilot-guide-cmd-row">
              <code>{{ rtExample }}</code>
              <el-button size="small" data-copy-agy-rt @click="copyRt">
                <Copy :size="13" />{{ rtCopied ? t('components.agyGuide.rtCopied') : t('components.agyGuide.copyRt') }}
              </el-button>
            </div>
          </div>

          <div class="copilot-guide-mode-card">
            <strong>{{ t('components.agyGuide.modeCliTitle') }}</strong>
            <ul class="copilot-guide-list">
              <li v-for="(step, idx) in cliSteps" :key="idx">{{ step }}</li>
            </ul>
            <pre class="copilot-guide-code agy-guide-json"><code>{{ cliJsonExample }}</code></pre>
          </div>
        </div>
      </section>

      <section class="copilot-guide-section">
        <h3>{{ t('components.agyGuide.sec2Title') }}</h3>
        <p class="agy-guide-lead">{{ t('components.agyGuide.regionLead') }}</p>
        <ul class="copilot-guide-list">
          <li v-for="(rule, idx) in regionRules" :key="idx">{{ rule }}</li>
        </ul>
        <p class="agy-guide-lead agy-guide-proxy-examples">
          {{ t('components.agyGuide.proxyNoAuthLabel') }} <code>{{ proxyExampleNoAuth }}</code
          >，{{ t('components.agyGuide.proxyWithAuthLabel') }}
          <code>{{ proxyExampleWithAuth }}</code>
        </p>
        <p class="copilot-guide-warn">{{ t('components.agyGuide.dateNote') }}</p>
      </section>

      <section class="copilot-guide-section">
        <h3>{{ t('components.agyGuide.sec3Title') }}</h3>
        <p class="agy-guide-lead">{{ t('components.agyGuide.statusLead') }}</p>
        <table class="copilot-guide-table">
          <thead>
            <tr>
              <th>{{ t('components.agyGuide.tableCols.status') }}</th>
              <th>{{ t('components.agyGuide.tableCols.symptom') }}</th>
              <th>{{ t('components.agyGuide.tableCols.action') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(row, idx) in tableRows" :key="idx">
              <td>
                <strong>{{ row.status }}</strong>
              </td>
              <td>{{ row.symptom }}</td>
              <td>{{ row.action }}</td>
            </tr>
          </tbody>
        </table>
      </section>

      <section class="copilot-guide-section">
        <div class="copilot-guide-feedback-head">
          <h3>{{ t('components.agyGuide.sec4Title') }}</h3>
          <el-button size="small" type="primary" plain data-copy-agy-feedback @click="copyFeedback">
            <Copy :size="13" />{{
              feedbackCopied ? t('components.agyGuide.feedbackCopied') : t('components.agyGuide.copyFeedback')
            }}
          </el-button>
        </div>
        <pre class="copilot-guide-code"><code>{{ feedbackTemplate }}</code></pre>
      </section>
    </div>

    <template #footer>
      <el-button type="primary" @click="emit('update:modelValue', false)">{{
        t('components.agyGuide.closeBtn')
      }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Copy } from 'lucide-vue-next'
import { copyText } from '../utils/clipboard'

defineProps<{ modelValue: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [value: boolean] }>()

const { t, tm } = useI18n()

const rtExample = '{"refresh_token":"EXAMPLE_REFRESH_TOKEN"}'
const proxyExampleNoAuth = 'http://proxy.example.com:8080'
const proxyExampleWithAuth = 'socks5://USER:PASS@proxy.example.com:1080'
const cliJsonExample = `{
  "auth_method": "consumer",
  "id_token_email": "demo@example.com",
  "token": {
    "access_token": "EXAMPLE_ACCESS_TOKEN",
    "token_type": "Bearer",
    "refresh_token": "EXAMPLE_REFRESH_TOKEN",
    "expiry": "2026-12-16T09:00:00Z"
  }
}`

const cliSteps = computed(() => tm('components.agyGuide.cliSteps') as string[])
const regionRules = computed(() => tm('components.agyGuide.regionRules') as string[])
const tableRows = computed(
  () => tm('components.agyGuide.tableRows') as Array<{ status: string; symptom: string; action: string }>,
)
const feedbackTemplate = computed(() => t('components.agyGuide.feedbackTemplate'))

const rtCopied = ref(false)
const feedbackCopied = ref(false)
let rtTimer: ReturnType<typeof setTimeout> | undefined
let feedbackTimer: ReturnType<typeof setTimeout> | undefined

async function copyRt() {
  if (await copyText(rtExample)) {
    rtCopied.value = true
    clearTimeout(rtTimer)
    rtTimer = setTimeout(() => (rtCopied.value = false), 1800)
  }
}

async function copyFeedback() {
  if (await copyText(feedbackTemplate.value)) {
    feedbackCopied.value = true
    clearTimeout(feedbackTimer)
    feedbackTimer = setTimeout(() => (feedbackCopied.value = false), 1800)
  }
}
</script>
