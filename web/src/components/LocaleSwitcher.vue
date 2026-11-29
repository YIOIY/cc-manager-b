<template>
  <el-dropdown trigger="click" @command="onCommand">
    <button type="button" class="locale-switch" :title="t('shell.language')" :aria-label="t('shell.language')">
      <Languages :size="15" :stroke-width="1.8" aria-hidden="true" />
      <span>{{ currentLabel }}</span>
    </button>
    <template #dropdown>
      <el-dropdown-menu>
        <el-dropdown-item command="zh-CN" :disabled="locale === 'zh-CN'">{{ t('shell.langZh') }}</el-dropdown-item>
        <el-dropdown-item command="en-US" :disabled="locale === 'en-US'">{{ t('shell.langEn') }}</el-dropdown-item>
      </el-dropdown-menu>
    </template>
  </el-dropdown>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Languages } from 'lucide-vue-next'
import { setLocale, useLocaleState, type AppLocale } from '../i18n'

const { t } = useI18n()
const { locale } = useLocaleState()

const currentLabel = computed(() => (locale.value === 'zh-CN' ? t('shell.langZh') : t('shell.langEn')))

function onCommand(cmd: string | number) {
  if (cmd === 'zh-CN' || cmd === 'en-US') setLocale(cmd as AppLocale)
}
</script>

<style scoped>
.locale-switch {
  display: inline-flex;
  align-items: center;
  gap: 0.35rem;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  font-size: 0.8125rem;
  cursor: pointer;
  padding: 0.25rem 0.4rem;
  border-radius: 0.35rem;
  opacity: 0.85;
}
.locale-switch:hover {
  opacity: 1;
  background: color-mix(in srgb, currentColor 8%, transparent);
}
</style>
