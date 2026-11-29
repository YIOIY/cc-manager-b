import { afterEach, expect, test, vi } from 'vitest'
import { DEFAULT_LOCALE, LOCALE_STORAGE_KEY, getLocale, i18n, setLocale, t } from '../src/i18n'
import { LOCALES } from '../src/i18n/types'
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

function messageKeys(messages: Record<string, unknown>, prefix = ''): string[] {
  return Object.entries(messages).flatMap(([key, value]) => {
    const path = prefix ? `${prefix}.${key}` : key
    if (typeof value === 'string') return [path]
    if (value && typeof value === 'object') return messageKeys(value as Record<string, unknown>, path)
    return []
  })
}

test.each(LOCALES)('%s messages compile without syntax errors', (locale) => {
  setLocale(locale)
  // vue-i18n logs compilation errors in development but throws in production.
  const errors = vi.spyOn(console, 'error').mockImplementation(() => {})
  try {
    const keys = messageKeys(i18n.global.getLocaleMessage(locale))
    expect(keys.length).toBeGreaterThan(0)
    for (const key of keys) {
      t(key)
      expect(errors.mock.calls, `${locale}: ${key}`).toEqual([])
    }
  } finally {
    errors.mockRestore()
  }
})

test.each(LOCALES)('%s displays literal at signs in proxy and username hints', (locale) => {
  setLocale(locale)
  const url = locale === 'zh-CN' ? 'http://用户:密码@主机:端口' : 'http://user:pass@host:port'
  expect(t('components.proxyForm.hostHint')).toContain(url)
  expect(t('components.onboardingProxy.hostHint')).toContain(url)
  expect(t('components.onboardingProxy.addressPlaceholder')).toContain('http://user:pass@host:port')
  expect(t('model.credentialInputs.credential_proxy_url.placeholder')).toBe('http://user:pwd@host:8080')
  expect(t('users.form.usernamePlaceholder')).toContain('. _ @ -')
})
