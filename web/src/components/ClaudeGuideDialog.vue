<template>
  <el-dialog
    :model-value="modelValue"
    :title="t('components.claudeGuide.title')"
    width="740px"
    append-to-body
    class="copilot-guide-dialog claude-guide-dialog"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <p class="copilot-guide-subtitle">{{ t('components.claudeGuide.subtitle') }}</p>

    <div class="copilot-guide-body">
      <section class="copilot-guide-section">
        <h3>{{ t('components.claudeGuide.sec1Title') }}</h3>
        <ul class="copilot-guide-list">
          <li v-for="(item, idx) in sec1Items" :key="idx">{{ item }}</li>
        </ul>
      </section>

      <section class="copilot-guide-section">
        <h3>{{ t('components.claudeGuide.sec2Title') }}</h3>
        <div class="copilot-guide-modes">
          <div class="copilot-guide-mode-card">
            <strong>{{ t('components.claudeGuide.modeAName') }}</strong>
            <p>{{ t('components.claudeGuide.modeADesc') }}</p>
          </div>
          <div class="copilot-guide-mode-card">
            <strong>{{ t('components.claudeGuide.modeBName') }}</strong>
            <p>{{ t('components.claudeGuide.modeBDesc') }}</p>
            <div class="copilot-guide-script-actions">
              <a
                class="copilot-download-btn"
                href="/downloads/claude_oauth.py"
                download="claude_oauth.py"
                data-download-claude-script
              >
                <Download :size="14" />{{ t('components.claudeGuide.downloadScriptBtn') }}
              </a>
            </div>
            <ol class="copilot-guide-list claude-guide-steps">
              <li>
                {{ scriptSteps[0] }}
                <div class="copilot-guide-cmd">
                  <div class="copilot-guide-cmd-row">
                    <code>{{ scriptCommand }}</code>
                    <el-button size="small" data-copy-claude-cmd @click="copyCommand">
                      <Copy :size="13" />{{
                        cmdCopied ? t('components.claudeGuide.cmdCopied') : t('components.claudeGuide.copyCmd')
                      }}
                    </el-button>
                  </div>
                </div>
              </li>
              <li v-for="(step, idx) in scriptSteps.slice(1)" :key="idx">{{ step }}</li>
            </ol>
          </div>
        </div>
      </section>

      <section class="copilot-guide-section">
        <h3>{{ t('components.claudeGuide.sec3Title') }}</h3>
        <p class="copilot-guide-warn">{{ t('components.claudeGuide.jsonNote') }}</p>
        <pre class="copilot-guide-code"><code>{{ authJsonExample }}</code></pre>
      </section>

      <section class="copilot-guide-section">
        <h3>{{ t('components.claudeGuide.sec4Title') }}</h3>
        <p class="agy-guide-lead">{{ t('components.claudeGuide.regionLead') }}</p>
        <ul class="copilot-guide-list">
          <li>{{ t('components.claudeGuide.proxySchemes') }}</li>
          <li>
            {{ t('components.claudeGuide.proxyNoAuthLabel') }} <code>{{ proxyExampleNoAuth }}</code>
          </li>
          <li>
            {{ t('components.claudeGuide.proxyWithAuthLabel') }} <code>{{ proxyExampleWithAuth }}</code>
          </li>
        </ul>
        <p class="copilot-guide-warn">{{ t('components.claudeGuide.dateNote') }}</p>
      </section>

      <section class="copilot-guide-section">
        <h3>{{ t('components.claudeGuide.sec5Title') }}</h3>
        <p class="agy-guide-lead">{{ t('components.claudeGuide.statusLead') }}</p>
        <p class="agy-guide-lead">{{ t('components.claudeGuide.reasonLead') }}</p>
        <table class="copilot-guide-table">
          <thead>
            <tr>
              <th>{{ t('components.claudeGuide.tableCols.status') }}</th>
              <th>{{ t('components.claudeGuide.tableCols.symptom') }}</th>
              <th>{{ t('components.claudeGuide.tableCols.action') }}</th>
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
          <h3>{{ t('components.claudeGuide.sec6Title') }}</h3>
          <el-button size="small" type="primary" plain data-copy-claude-feedback @click="copyFeedback">
            <Copy :size="13" />{{
              feedbackCopied ? t('components.claudeGuide.feedbackCopied') : t('components.claudeGuide.copyFeedback')
            }}
          </el-button>
        </div>
        <p class="agy-guide-lead">{{ t('components.claudeGuide.feedbackLead') }}</p>
        <pre class="copilot-guide-code"><code>{{ feedbackTemplate }}</code></pre>
      </section>
    </div>

    <template #footer>
      <el-button type="primary" @click="emit('update:modelValue', false)">{{
        t('components.claudeGuide.closeBtn')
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

const scriptCommand = 'read -rs PROXY && echo && python3 claude_oauth.py --proxy "$PROXY"'
const proxyExampleNoAuth = 'http://proxy.example.com:8080'
const proxyExampleWithAuth = 'http://USER:PASS@proxy.example.com:8080'
const authJsonExample = `{
  "id_token": "",
  "access_token": "sk-ant-oat01-EXAMPLE",
  "refresh_token": "sk-ant-ort01-EXAMPLE",
  "last_refresh": "2026-12-16T08:00:00Z",
  "email": "demo@example.com",
  "account_uuid": "11111111-1111-4111-8111-111111111111",
  "organization_uuid": "22222222-2222-4222-8222-222222222222",
  "organization_name": "Example",
  "claude_device_ids": ["EXAMPLE_DEVICE_ID"],
  "type": "claude",
  "expired": "2026-12-16T16:00:00Z",
  "proxy_url": "http://USER:PASS@proxy.example.com:8080",
  "verification_status": "verified"
}`

const sec1Items = computed(() => tm('components.claudeGuide.sec1Items') as string[])
const scriptSteps = computed(() => tm('components.claudeGuide.scriptSteps') as string[])
const tableRows = computed(
  () => tm('components.claudeGuide.tableRows') as Array<{ status: string; symptom: string; action: string }>,
)
const feedbackTemplate = computed(() => t('components.claudeGuide.feedbackTemplate'))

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
