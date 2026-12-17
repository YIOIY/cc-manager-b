<template>
  <el-dialog
    :model-value="modelValue"
    :title="t('components.copilotGuide.title')"
    width="720px"
    append-to-body
    class="copilot-guide-dialog"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <p class="copilot-guide-subtitle">{{ t('components.copilotGuide.subtitle') }}</p>

    <div class="copilot-guide-body">
      <section class="copilot-guide-section">
        <h3>{{ t('components.copilotGuide.sec1Title') }}</h3>
        <ul class="copilot-guide-list">
          <li v-for="(item, idx) in sec1Items" :key="idx">{{ item }}</li>
        </ul>
      </section>

      <section class="copilot-guide-section">
        <h3>{{ t('components.copilotGuide.sec2Title') }}</h3>
        <div class="copilot-guide-modes">
          <div class="copilot-guide-mode-card">
            <strong>{{ t('components.copilotGuide.modeAName') }}</strong>
            <p>{{ t('components.copilotGuide.modeADesc') }}</p>
          </div>
          <div class="copilot-guide-mode-card">
            <strong>{{ t('components.copilotGuide.modeBName') }}</strong>
            <p>{{ t('components.copilotGuide.modeBDesc') }}</p>
            <div class="copilot-guide-script-actions">
              <a
                class="copilot-download-btn"
                href="/downloads/copilot_auth.py"
                download="copilot_auth.py"
                data-download-copilot-script
              >
                <Download :size="14" />{{ t('components.copilotGuide.downloadScriptBtn') }}
              </a>
            </div>
            <div class="copilot-guide-cmd">
              <span class="copilot-guide-cmd-label">{{ t('components.copilotGuide.cmdLabel') }}</span>
              <div class="copilot-guide-cmd-row">
                <code>{{ scriptCommand }}</code>
                <el-button size="small" @click="copyCommand">
                  <Copy :size="13" />{{
                    cmdCopied ? t('components.copilotGuide.cmdCopied') : t('components.copilotGuide.copyCmd')
                  }}
                </el-button>
              </div>
            </div>
            <ul class="copilot-guide-list">
              <li v-for="(tip, idx) in scriptTips" :key="idx">{{ tip }}</li>
            </ul>
          </div>
        </div>
      </section>

      <section class="copilot-guide-section">
        <h3>{{ t('components.copilotGuide.sec3Title') }}</h3>
        <pre class="copilot-guide-code"><code>{{ authJsonExample }}</code></pre>
        <p class="copilot-guide-warn">{{ t('components.copilotGuide.jsonNote') }}</p>
      </section>

      <section class="copilot-guide-section">
        <h3>{{ t('components.copilotGuide.sec4Title') }}</h3>
        <ul class="copilot-guide-list">
          <li v-for="(rule, idx) in regionRules" :key="idx">{{ rule }}</li>
        </ul>
      </section>

      <section class="copilot-guide-section">
        <h3>{{ t('components.copilotGuide.sec5Title') }}</h3>
        <table class="copilot-guide-table">
          <thead>
            <tr>
              <th>{{ t('components.copilotGuide.tableCols.status') }}</th>
              <th>{{ t('components.copilotGuide.tableCols.meaning') }}</th>
              <th>{{ t('components.copilotGuide.tableCols.action') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(row, idx) in tableRows" :key="idx">
              <td>
                <strong>{{ row.status }}</strong>
              </td>
              <td>{{ row.meaning }}</td>
              <td>{{ row.action }}</td>
            </tr>
          </tbody>
        </table>
      </section>

      <section class="copilot-guide-section">
        <div class="copilot-guide-feedback-head">
          <h3>{{ t('components.copilotGuide.sec6Title') }}</h3>
          <el-button size="small" type="primary" plain data-copy-copilot-feedback @click="copyFeedback">
            <Copy :size="13" />{{
              feedbackCopied ? t('components.copilotGuide.feedbackCopied') : t('components.copilotGuide.copyFeedback')
            }}
          </el-button>
        </div>
        <pre class="copilot-guide-code"><code>{{ feedbackTemplate }}</code></pre>
      </section>
    </div>

    <template #footer>
      <el-button type="primary" @click="emit('update:modelValue', false)">{{
        t('components.copilotGuide.closeBtn')
      }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Copy, Download } from 'lucide-vue-next'
import { copyText } from '../utils/clipboard'

defineProps<{ modelValue: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [value: boolean] }>()

const { t, tm } = useI18n()

const scriptCommand = 'python3 copilot_auth.py demo-hash'
const authJsonExample = `{
  "type": "github_oauth",
  "oauth_token": "ghu_example_replace_with_real_token",
  "expected_login": "demo-hash",
  "expected_plan": "individual_max"
}`

const sec1Items = computed(() => tm('components.copilotGuide.sec1Items') as string[])
const scriptTips = computed(() => tm('components.copilotGuide.scriptTips') as string[])
const regionRules = computed(() => tm('components.copilotGuide.regionRules') as string[])
const tableRows = computed(
  () => tm('components.copilotGuide.tableRows') as Array<{ status: string; meaning: string; action: string }>,
)
const feedbackTemplate = computed(() => t('components.copilotGuide.feedbackTemplate'))

const cmdCopied = ref(false)
const feedbackCopied = ref(false)
let cmdTimer: ReturnType<typeof setTimeout> | undefined
let feedbackTimer: ReturnType<typeof setTimeout> | undefined

async function copyCommand() {
  if (await copyText(scriptCommand)) {
    cmdCopied.value = true
    clearTimeout(cmdTimer)
    cmdTimer = setTimeout(() => (cmdCopied.value = false), 1800)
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
