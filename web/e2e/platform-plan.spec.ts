import { expect, test } from '@playwright/test'
import { ADMIN_PASSWORD, api, login } from './helpers'
import type { Account, PlatformInfo } from '../src/types/api'

test('管理员通过修改平台资料修改他人账号套餐，核对提交后刷新卡片', async ({ page }, testInfo) => {
  await login(page, 'admin', ADMIN_PASSWORD)
  const connection = await api<{ id: string }>(page, 'POST', '/platform-connections', {
    name: '套餐编辑测试平台',
    base_url: 'https://supplier.example.com',
    token: 'fixture-token',
    timezone: 'UTC',
  })
  // Retries reuse the same e2e DB; keep the email unique across attempts.
  const email = `plan-edit-r${testInfo.retry}-${Date.now()}@example.test`
  const account = await api<{ id: string }>(page, 'POST', '/accounts', {
    account: email,
    plan: 'claude/cc-max-5x',
  })
  let plan = 'claude/cc-max-5x'
  let submissions = 0
  const platform = (): PlatformInfo => ({
    status: 'using',
    status_raw: 'using',
    locked: false,
    reason_kind: '',
    reason_text: '',
    reason_fetched_at: '',
    status_changed_at: '',
    observed_at: '2026-11-30T00:00:00Z',
    aid: 'fixture-aid',
    upstream_id: 'fixture-upstream',
    alias: '套餐编辑测试账号',
    provider: 'claude',
    model: plan,
    models_usable: true,
    remote_created_at: '2026-11-29 12:00',
    missing_since: '',
    auto_created: false,
    source_channel: 'web',
    remark: '',
    web_channel: { configured: true, suspended: false },
    usd_cny_rate: 7.2,
    profile: {
      plan,
      register_time: '2026-11-29',
      plan_start_time: '2026-11-29',
      plan_end_time: '2026-12-29',
      register_location: 'US',
      balance: '',
      payment_method: '',
      register_device: '',
      recharge_time: '',
      warranty_period: '',
      tags: [],
    },
    usage: null,
  })
  // Simulate the supplier snapshot and profile write; no supplier is contacted.
  await page.route(/\/api\/v1\/accounts(?:\?|$)/, async (route) => {
    const response = await route.fetch()
    const envelope = await response.json()
    const rows = (Array.isArray(envelope.data) ? envelope.data : envelope.data.items) as Account[]
    const row = rows.find((item) => item.id === account.id)!
    Object.assign(row, {
      plan,
      onboarding_state: 'linked',
      platform_status: 'using',
      platform: platform(),
      created_by_user_id: 'fixture-other-owner',
      platform_links: [{ connection_id: connection.id, ingestion_state: 'accepted' }],
    })
    await route.fulfill({ response, json: envelope })
  })
  await page.route(`**/platform-connections/${connection.id}/models`, (route) =>
    route.fulfill({
      json: { data: ['claude/cc-max-5x', 'claude/cc-Team Premium'].map((value) => ({ label: value, value })) },
    }),
  )
  await page.route(`**/accounts/${account.id}/platform-profile`, async (route) => {
    expect(route.request().postDataJSON()).toMatchObject({
      changes: { plan: 'claude/cc-Team Premium' },
      base: { plan: 'claude/cc-max-5x' },
    })
    submissions++
    plan = 'claude/cc-Team Premium'
    await route.fulfill({ json: { data: { verified: true, changed: ['plan'], platform: platform() } } })
  })
  await page.goto('/accounts')
  const card = page.locator('article').filter({ hasText: email })
  await card.getByRole('button', { name: '修改平台资料', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: /修改平台资料/ })
  await expect(dialog.getByText('套餐开始日期', { exact: true })).toBeVisible()
  await dialog.getByRole('combobox', { name: '套餐', exact: true }).click()
  await page.getByRole('option', { name: 'claude/cc-Team Premium', exact: true }).click()
  await dialog.getByRole('button', { name: '下一步', exact: true }).click()
  await expect(dialog.locator('[data-compare="plan"]')).toContainText('claude/cc-max-5x')
  await expect(dialog.locator('[data-compare="plan"]')).toContainText('claude/cc-Team Premium')
  expect(submissions).toBe(0)
  await dialog.getByRole('button', { name: '提交到平台', exact: true }).click()
  await expect(dialog).toBeHidden()
  await expect(card.locator('.mini-badge.yellow')).toContainText('Team Premium')
  expect(submissions).toBe(1)
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(card.getByRole('button', { name: '修改平台资料', exact: true })).toBeVisible()
  expect(await card.evaluate((el) => el.scrollWidth > el.clientWidth + 1)).toBe(false)
})
