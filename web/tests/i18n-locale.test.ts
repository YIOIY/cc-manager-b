import { afterEach, expect, test } from 'vitest'
import { DEFAULT_LOCALE, LOCALE_STORAGE_KEY, getLocale, i18n, setLocale, t } from '../src/i18n'
import { localizedErrorMessage } from '../src/errors-i18n'

afterEach(() => {
  setLocale(DEFAULT_LOCALE)
  try {
    localStorage.removeItem(LOCALE_STORAGE_KEY)
  } catch {
    /* ignore */
  }
})

test('default locale is zh-CN and setLocale persists to localStorage', () => {
  expect(getLocale()).toBe('zh-CN')
  expect(t('nav.dashboard')).toBe('仪表盘')
  setLocale('en-US')
  expect(getLocale()).toBe('en-US')
  expect(i18n.global.locale.value).toBe('en-US')
  expect(localStorage.getItem(LOCALE_STORAGE_KEY)).toBe('en-US')
  expect(t('nav.dashboard')).toBe('Dashboard')
  expect(document.documentElement.lang).toBe('en-US')
})

test('localizedErrorMessage follows the active locale', () => {
  expect(localizedErrorMessage('AUTH_REQUIRED')).toMatch(/登录|失效/)
  setLocale('en-US')
  expect(localizedErrorMessage('AUTH_REQUIRED')).toMatch(/sign in|session|logged/i)
  expect(localizedErrorMessage('TIMEOUT')).toMatch(/timed out|timeout/i)
})

test('shell and login keys exist in both locales', () => {
  for (const locale of ['zh-CN', 'en-US'] as const) {
    setLocale(locale)
    expect(t('shell.signOut').length).toBeGreaterThan(0)
    expect(t('login.title').length).toBeGreaterThan(0)
    expect(t('api.timeout').length).toBeGreaterThan(0)
    expect(t('common.refresh').length).toBeGreaterThan(0)
  }
})
