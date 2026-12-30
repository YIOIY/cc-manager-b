import { expect, test } from '@playwright/test'
import { ADMIN_PASSWORD, login } from './helpers'
import { LOCALES, LOCALE_STORAGE_KEY } from '../src/i18n/types'

const copy = {
  'zh-CN': {
    addProxy: '新增代理',
    newAccount: '新建账号',
    newProxy: '填写新代理',
    host: 'IP 地址',
    username: '用户名',
    password: '密码',
    cancel: '取消',
    urlHint: 'http://用户:密码@主机:端口',
  },
  'en-US': {
    addProxy: 'Add proxy',
    newAccount: 'New account',
    newProxy: 'Enter new proxy',
    host: 'IP address',
    username: 'Username',
    password: 'Password',
    cancel: 'Cancel',
    urlHint: 'http://user:pass@host:port',
  },
}

for (const locale of LOCALES) {
  test(`${locale}: proxy forms render and split pasted URLs in the production build`, async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (error) => errors.push(error.message))
    page.on('console', (message) => {
      if (message.type() === 'error') errors.push(message.text())
    })
    await login(page, 'admin', ADMIN_PASSWORD)
    await page.evaluate(([key, value]) => localStorage.setItem(key!, value!), [LOCALE_STORAGE_KEY, locale])
    const labels = copy[locale]
    const address = 'socks5://fixture-user:fixture-pass@proxy.example.com:18080'

    await page.goto('/proxies')
    await page.getByRole('button', { name: labels.addProxy, exact: true }).first().click()
    const dialog = page.getByRole('dialog', { name: labels.addProxy, exact: true })
    await expect(dialog.getByLabel(labels.host, { exact: true })).toBeVisible()
    await expect(dialog.getByRole('spinbutton')).toBeVisible()
    await expect(dialog.getByRole('combobox')).toBeVisible()
    await expect(dialog.getByLabel(labels.username, { exact: true })).toBeVisible()
    await expect(dialog.getByLabel(labels.password, { exact: true })).toBeVisible()
    await expect(dialog).toContainText(labels.urlHint)
    await dialog.getByLabel(labels.host, { exact: true }).fill(address)
    await expect(dialog.getByLabel(labels.host, { exact: true })).toHaveValue('proxy.example.com')
    await expect(dialog.getByRole('spinbutton')).toHaveValue('18080')
    await expect(dialog.locator('.el-select')).toContainText('socks5')
    await expect(dialog.getByLabel(labels.username, { exact: true })).toHaveValue('fixture-user')
    await expect(dialog.getByLabel(labels.password, { exact: true })).toHaveValue('fixture-pass')
    await dialog.getByRole('button', { name: labels.cancel, exact: true }).click()
    await expect(dialog).toBeHidden()

    await page.goto('/accounts')
    await page.getByRole('button', { name: labels.newAccount, exact: true }).first().click()
    const wizard = page.locator('.account-wizard')
    await wizard.locator('[data-proxy-source="new"]', { hasText: labels.newProxy }).click()
    await expect(wizard.locator('#onboarding-proxy-host')).toBeVisible()
    await expect(wizard.locator('#onboarding-proxy-port')).toBeVisible()
    await expect(wizard.locator('#onboarding-proxy-scheme')).toBeVisible()
    await expect(wizard.locator('#onboarding-proxy-username')).toBeVisible()
    await expect(wizard.locator('#onboarding-proxy-password')).toBeVisible()
    await expect(wizard).toContainText(labels.urlHint)
    await wizard.locator('#onboarding-proxy-host').fill(address)
    await expect(wizard.locator('#onboarding-proxy-host')).toHaveValue('proxy.example.com')
    await expect(wizard.locator('#onboarding-proxy-port')).toHaveValue('18080')
    await expect(wizard.locator('.proxy-inline-create .el-select')).toContainText('socks5')
    await expect(wizard.locator('#onboarding-proxy-username')).toHaveValue('fixture-user')
    await expect(wizard.locator('#onboarding-proxy-password')).toHaveValue('fixture-pass')
    expect(errors).toEqual([])
  })
}
