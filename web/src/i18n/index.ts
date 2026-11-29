import { createI18n } from 'vue-i18n'
import { computed, ref } from 'vue'
import zhCN from './locales/zh-CN'
import enUS from './locales/en-US'
import { DEFAULT_LOCALE, LOCALE_STORAGE_KEY, isAppLocale, type AppLocale } from './types'

export type { AppLocale } from './types'
export { LOCALES, LOCALE_STORAGE_KEY, DEFAULT_LOCALE, isAppLocale } from './types'

function readStoredLocale(): AppLocale {
  try {
    const raw = localStorage.getItem(LOCALE_STORAGE_KEY)
    if (isAppLocale(raw)) return raw
  } catch {
    /* private mode / SSR */
  }
  // First visit fallback: infer from browser language when no saved preference.
  if (typeof navigator !== 'undefined') {
    const picks = [...(navigator.languages || []), navigator.language].filter(Boolean)
    const hasEnglish = picks.some((item) => String(item).toLowerCase().startsWith('en'))
    if (hasEnglish) return 'en-US'
  }
  return DEFAULT_LOCALE
}

const localeRef = ref<AppLocale>(readStoredLocale())

export const i18n = createI18n({
  legacy: false,
  locale: localeRef.value,
  fallbackLocale: DEFAULT_LOCALE,
  messages: {
    'zh-CN': zhCN,
    'en-US': enUS,
  },
  missingWarn: false,
  fallbackWarn: false,
})

function applyDocumentLang(locale: AppLocale) {
  if (typeof document !== 'undefined') document.documentElement.lang = locale
}

applyDocumentLang(localeRef.value)

export function getLocale(): AppLocale {
  return localeRef.value
}

export function setLocale(next: AppLocale) {
  if (!isAppLocale(next) || next === localeRef.value) {
    if (isAppLocale(next)) {
      localeRef.value = next
      i18n.global.locale.value = next
      applyDocumentLang(next)
    }
    return
  }
  localeRef.value = next
  i18n.global.locale.value = next
  applyDocumentLang(next)
  try {
    localStorage.setItem(LOCALE_STORAGE_KEY, next)
  } catch {
    /* ignore quota / private mode */
  }
}

/** Reactive locale for Element Plus + format helpers. */
export function useLocaleState() {
  return {
    locale: computed(() => localeRef.value),
    setLocale,
    isZh: computed(() => localeRef.value === 'zh-CN'),
  }
}

/** Translate outside setup (api.ts, list-model helpers, etc.). */
export function t(key: string, params?: Record<string, unknown>): string {
  return String(i18n.global.t(key, params as never))
}
