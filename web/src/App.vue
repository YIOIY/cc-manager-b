<template>
  <el-config-provider :locale="elementLocale">
    <LoginView v-if="checked && !authenticated" />
    <AppShell v-else-if="authenticated" />
    <div v-else class="app-booting" aria-busy="true"></div>
  </el-config-provider>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import zhCn from 'element-plus/es/locale/lang/zh-cn'
import en from 'element-plus/es/locale/lang/en'
import LoginView from './views/LoginView.vue'
import AppShell from './layouts/AppShell.vue'
import { useSession } from './composables/useSession'
import { onRateLimited } from './api'
import { ElMessage } from 'element-plus'
import { useLocaleState } from './i18n'

const { authenticated, checked, check } = useSession()
const { locale } = useLocaleState()
const { t } = useI18n()
const elementLocale = computed(() => (locale.value === 'en-US' ? en : zhCn))

onMounted(() => check().catch(() => undefined))
// One global notice for every 429: the user learns how long to wait without
// each view handling it.
onRateLimited((seconds) => {
  ElMessage.warning(seconds ? t('api.rateLimitedWait', { seconds }) : t('api.rateLimited'))
})
</script>
