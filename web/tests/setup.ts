import { beforeEach } from 'vitest'
import { config } from '@vue/test-utils'
import { DEFAULT_LOCALE, LOCALE_STORAGE_KEY, i18n, setLocale } from '../src/i18n'

// Unit tests assert zh-CN copy; happy-dom's navigator is English, so pin locale.
setLocale(DEFAULT_LOCALE)
try {
  localStorage.removeItem(LOCALE_STORAGE_KEY)
} catch {
  /* ignore */
}

beforeEach(() => {
  setLocale(DEFAULT_LOCALE)
})

config.global.plugins = [...(config.global.plugins || []), i18n]
