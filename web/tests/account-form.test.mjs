import { test } from 'vitest'
import assert from 'node:assert/strict'
import {
  missingAccountFields,
  accountDateErrors,
  buildCredential,
  buildOnboardPayload,
  buildReauthorizePayload,
  parseDeviceIds,
  applyOAuthResult,
  applyAgyOAuthSummary,
  applyAgyAuthJson,
  parseAgyAuthJson,
  applyCopilotOAuthSummary,
  applyCopilotAuthJson,
  parseCopilotAuthJson,
  completionChecklist,
  firstMissingAnchor,
  fieldAnchors,
  describeTokenExpiry,
  defaultAccountDates,
} from '../src/model/account-form.ts'

const complete = {
  account: 'name@example.com',
  password: 'secret',
  plan: 'claude/cc-max-20x',
  register_location: 'US',
  register_time: '2026-11-01',
  plan_start_time: '2026-11-02',
  plan_end_time: '2026-12-02',
  platform_connection_id: 'conn',
  access_token: 'a',
  refresh_token: 'r',
  credential_email: 'Name@example.com',
  account_uuid: 'u',
  organization_uuid: 'o',
  organization_name: 'org',
  credential_type: 'claude',
  last_refresh: '2026-11-01T00:00:00Z',
  expired: '2026-12-01T00:00:00+08:00',
  credential_proxy_url: 'socks5h://user:pwd@1.2.3.4:1080',
  verification_status: 'not_required',
  claude_device_ids_text: 'dev-1, dev-2\ndev-3',
}

test('a complete form has nothing missing and builds a full payload', () => {
  assert.deepEqual(missingAccountFields(complete), [])
  const payload = buildOnboardPayload(complete)
  assert.equal(payload.platform_connection_id, 'conn')
  assert.deepEqual(payload.auth_json.claude_device_ids, ['dev-1', 'dev-2', 'dev-3'])
  assert.equal(payload.auth_json.email, 'Name@example.com')
  assert.equal(payload.auth_json.id_token, '')
  assert.equal('proxy_id' in payload, false)
})

test('reauthorize payload only carries credentials and always sends proxy_id', () => {
  const withPool = buildReauthorizePayload({ ...complete, proxy_id: 'pool-proxy', credential_proxy_url: '' })
  assert.equal(withPool.proxy_id, 'pool-proxy')
  assert.equal(withPool.auth_json.proxy_url, '')
  assert.equal(withPool.auth_json.access_token, 'a')
  const cleared = buildReauthorizePayload({ ...complete, proxy_id: '' })
  assert.equal(cleared.proxy_id, '')
  assert.equal(cleared.auth_json.proxy_url, 'socks5h://user:pwd@1.2.3.4:1080')
  assert.throws(() => buildReauthorizePayload({ account: 'a@b.co' }), /授权|凭证/)
  const saved = buildReauthorizePayload({
    id: 'acc-1',
    credentials_configured: true,
    proxy_id: 'pool-proxy',
  })
  assert.equal(saved.proxy_id, 'pool-proxy')
  assert.equal('auth_json' in saved, false)
  assert.equal('claude_device_ids' in saved, false)
  const withDevices = buildReauthorizePayload({
    id: 'acc-1',
    credentials_configured: true,
    proxy_id: 'pool-proxy',
    claude_device_ids_text: 'overlay-a, overlay-b',
  })
  assert.equal('auth_json' in withDevices, false)
  assert.deepEqual(withDevices.claude_device_ids, ['overlay-a', 'overlay-b'])
})

test('agy reauthorize payload uses oauth_session_id and skips Claude credentials', () => {
  assert.throws(
    () => buildReauthorizePayload({ vendor: 'agy', proxy_id: 'pool-proxy', replace_credentials: true }),
    /授权|凭证/,
  )
  const payload = buildReauthorizePayload({
    vendor: 'agy',
    proxy_id: 'pool-proxy',
    oauth_session_id: 'agy-sess',
    replace_credentials: true,
  })
  assert.equal(payload.proxy_id, 'pool-proxy')
  assert.equal(payload.oauth_session_id, 'agy-sess')
  assert.equal('auth_json' in payload, false)
  const saved = buildReauthorizePayload({
    id: 'agy-1',
    vendor: 'agy',
    credentials_configured: true,
    proxy_id: 'pool-proxy',
  })
  assert.equal('auth_json' in saved, false)
  assert.equal('claude_device_ids' in saved, false)
  assert.equal(saved.proxy_id, 'pool-proxy')
})

test('agy onboard may reuse sealed credentials without a fresh oauth session', () => {
  assert.throws(
    () =>
      buildOnboardPayload({
        vendor: 'agy',
        account: 'agy@example.test',
        plan: 'agy/pro',
        register_location: 'US',
        register_time: '2026-01-01',
        plan_start_time: '2026-01-01',
        plan_end_time: '2026-02-01',
        platform_connection_id: 'conn',
        proxy_id: 'pool-proxy',
      }),
    /授权|凭证/,
  )
  const payload = buildOnboardPayload({
    id: 'agy-1',
    vendor: 'agy',
    account: 'agy@example.test',
    plan: 'agy/pro',
    register_location: 'US',
    register_time: '2026-01-01',
    plan_start_time: '2026-01-01',
    plan_end_time: '2026-02-01',
    platform_connection_id: 'conn',
    proxy_id: 'pool-proxy',
    credentials_configured: true,
    tags: ['coding'],
    remark: 'agy note',
  })
  assert.equal(payload.vendor, 'agy')
  assert.equal(payload.proxy_id, 'pool-proxy')
  assert.deepEqual(payload.tags, ['coding'])
  assert.equal(payload.remark, 'agy note')
  assert.equal('oauth_session_id' in payload, false)
  assert.equal('auth_json' in payload, false)
  assert.throws(() => buildOnboardPayload({ ...payload, credentials_configured: true }), /AGY 授权/)
  assert.throws(
    () =>
      buildOnboardPayload({
        ...payload,
        id: 'agy-1',
        credentials_configured: true,
        replace_credentials: true,
      }),
    /AGY 授权/,
  )
  const fresh = { ...payload }
  applyAgyOAuthSummary(fresh, { oauth_session_id: 'agy-session', account: 'agy@example.test' })
  assert.equal(fresh.credentials_configured, undefined)
  assert.deepEqual(missingAccountFields(fresh), [])
  delete fresh.oauth_session_id
  assert.throws(() => buildOnboardPayload(fresh), /AGY 授权/)
})

test('a selected pool proxy satisfies the form without disclosing its password', () => {
  const edit = { ...complete, proxy_id: 'pool-proxy', credential_proxy_url: '' }
  assert.deepEqual(missingAccountFields(edit), [])
  assert.equal(buildOnboardPayload(edit).auth_json.proxy_url, '')
})

test('reauthorization can inherit saved device, account and proxy fields but still requires fresh tokens', () => {
  const edit = {
    ...complete,
    id: 'existing',
    credentials_configured: true,
    replace_credentials: true,
    account_uuid: '',
    organization_name: '',
    credential_proxy_url: '',
    claude_device_ids_text: '',
  }
  const payload = buildReauthorizePayload(edit)
  assert.equal(payload.auth_json.access_token, complete.access_token)
  assert.deepEqual(payload.auth_json.claude_device_ids, [])
  assert.throws(() => buildReauthorizePayload({ ...edit, access_token: '' }), /access_token/)
  assert.throws(() => buildReauthorizePayload({ ...edit, organization_uuid: '' }), /organization_uuid/)
  assert.throws(() => buildOnboardPayload(edit), /凭证缺少/)
  assert.throws(() => buildReauthorizePayload({ ...edit, credentials_configured: false }), /凭证缺少/)
})

test('OAuth fills identity and confirmed profile data without retaining another credential', () => {
  const edit = {
    ...complete,
    account: '',
    password: '',
    plan: '',
    account_uuid: 'old',
    claude_device_ids_text: 'old-device',
  }
  applyOAuthResult(edit, {
    auth_json: {
      access_token: 'new',
      refresh_token: 'new-refresh',
      email: 'new@example.com',
      account_uuid: 'new-id',
      expired: '2026-12-01T00:00:00Z',
    },
    plan: 'claude/cc-max-5x',
    register_time: '2025-02-01',
    warnings: [],
  })
  assert.equal(edit.account, 'new@example.com')
  assert.equal(edit.plan, 'claude/cc-max-5x')
  assert.equal(edit.register_time, '2025-02-01')
  assert.equal(edit.account_uuid, 'new-id')
  assert.equal(edit.claude_device_ids_text, '')
  assert.equal(edit.organization_name, '')
  assert.equal(edit.password, '')
})

test('OAuth refresh preserves the selected delivery plan while replacing credentials', () => {
  const edit = { ...complete, plan: 'claude/cc-Team Premium' }
  applyOAuthResult(edit, {
    auth_json: { ...buildCredential(complete), access_token: 'fresh-access' },
    plan: 'claude/cc-max-5x',
    warnings: [],
  })
  assert.equal(edit.access_token, 'fresh-access')
  assert.equal(edit.plan, 'claude/cc-Team Premium')
  assert.equal(buildOnboardPayload(edit).plan, 'claude/cc-Team Premium')
})

test('OAuth cannot overwrite a different account or partially mutate on rejection', () => {
  const edit = { ...complete }
  assert.throws(
    () => applyOAuthResult(edit, { auth_json: { email: 'other@example.com', access_token: 'new' }, warnings: [] }),
    /不一致/,
  )
  assert.deepEqual(edit, complete)
})

test('missing fields are reported by label and date order is checked', () => {
  const missing = missingAccountFields({ ...complete, password: '', register_time: '2026-12-31', access_token: '' })
  assert.ok(missing.includes('密码'))
  assert.ok(missing.includes('注册日期不能晚于套餐开始日期'))
  assert.ok(missing.includes('access_token'))
  assert.throws(() => buildOnboardPayload({ ...complete, password: '' }), /密码不能为空/)
  assert.throws(
    () => buildOnboardPayload({ ...complete, plan_end_time: '2026-01-01' }),
    /套餐结束日期须至少晚于开始日期一天/,
  )
})

test('accountDateErrors reports empty dates, format, and ordering per field', () => {
  assert.deepEqual(accountDateErrors({ register_time: '', plan_start_time: '', plan_end_time: '' }), {
    register_time: '请填写注册日期',
    plan_start_time: '请填写套餐开始日期',
    plan_end_time: '请填写套餐结束日期',
  })
  assert.equal(accountDateErrors({ ...complete, plan_start_time: '' }).plan_start_time, '请填写套餐开始日期')
  assert.equal(
    accountDateErrors({ ...complete, plan_start_time: '2026-12-31', plan_end_time: '2026-01-01' }).plan_end_time,
    '套餐结束日期须至少晚于开始日期一天',
  )
  assert.equal(
    accountDateErrors({ ...complete, plan_start_time: '2026-11-19', plan_end_time: '2026-11-19' }).plan_end_time,
    '套餐结束日期须至少晚于开始日期一天',
  )
  assert.equal(
    accountDateErrors(
      { register_time: '', plan_start_time: '2026-12-31', plan_end_time: '2026-01-01' },
      { requirePresent: false },
    ).plan_end_time,
    '套餐结束日期须至少晚于开始日期一天',
  )
  assert.deepEqual(accountDateErrors(complete), {})
  assert.throws(() => buildOnboardPayload({ ...complete, plan_start_time: '' }), /请填写套餐开始日期/)
})

test('defaultAccountDates helper exists but blank onboard form keeps dates empty', () => {
  const defaults = defaultAccountDates(new Date(Date.UTC(2026, 10, 18)))
  assert.equal(defaults.register_time, '2026-11-18')
  assert.equal(defaults.plan_start_time, '2026-11-18')
  assert.ok(defaults.plan_end_time)
  // Wizard blank() must not merge these defaults (plan: no prefill).
  const empty = { register_time: '', plan_start_time: '', plan_end_time: '' }
  assert.ok(missingAccountFields({ ...complete, ...empty }).some((m) => m.includes('请填写')))
  assert.equal(firstMissingAnchor({ ...complete, ...empty }), fieldAnchors.registerTime)
  assert.equal(firstMissingAnchor({ ...complete, plan_start_time: '', plan_end_time: '' }), fieldAnchors.planStart)
  assert.equal(
    firstMissingAnchor({ ...complete, plan_start_time: '2026-12-31', plan_end_time: '2026-01-01' }),
    fieldAnchors.planEnd,
  )
})

test('saved password and credential are kept when editing', () => {
  const editing = {
    id: 'x',
    password_configured: true,
    credentials_configured: true,
    ...complete,
    password: '',
    access_token: '',
  }
  assert.deepEqual(missingAccountFields(editing), [])
  assert.equal(buildCredential(editing), null)
  const payload = buildOnboardPayload(editing)
  assert.equal('auth_json' in payload, false)
  assert.equal('proxy_id' in payload, false)
  assert.throws(() => buildCredential({ ...editing, replace_credentials: true }), /Claude 凭证缺少/)
})

test('credential validation rejects malformed values', () => {
  assert.throws(() => buildCredential({ ...complete, credential_email: 'nope' }), /email 格式不正确/)
  assert.throws(() => buildCredential({ ...complete, credential_email: 'other@example.com' }), /必须与账号一致/)
  assert.throws(() => buildCredential({ ...complete, expired: 'yesterday' }), /RFC3339/)
  assert.throws(() => buildCredential({ ...complete, credential_proxy_url: 'ftp://x' }), /proxy_url/)
  const blank = { ...complete, claude_device_ids_text: ' , ' }
  const minted = buildCredential(blank)
  assert.equal(minted.claude_device_ids.length, 1)
  assert.match(minted.claude_device_ids[0], /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i)
  assert.equal(blank.claude_device_ids_text, minted.claude_device_ids[0])
  assert.deepEqual(buildCredential(blank).claude_device_ids, minted.claude_device_ids)
  assert.deepEqual(parseDeviceIds('a，b, c\n\nd'), ['a', 'b', 'c', 'd'])
})

test('pasting a credential JSON fills the form, derives constants and reports gaps', async () => {
  const { applyCredentialJson, defaultAccountDates } = await import('../src/model/account-form.ts')
  const edit = { account: 'name@example.com' }
  const result = applyCredentialJson(
    edit,
    JSON.stringify({
      access_token: 'a',
      refresh_token: 'r',
      account_uuid: 'u',
      organization_uuid: 'o',
      organization_name: 'org',
      expired: '2026-12-01T00:00:00Z',
      proxy_url: 'http://1.2.3.4:8080',
      claude_device_ids: ['dev-1', ' dev-2 ', ''],
    }),
    new Date('2026-11-09T10:00:00Z'),
  )
  assert.equal(edit.access_token, 'a')
  assert.equal(edit.claude_device_ids_text, 'dev-1\ndev-2')
  assert.equal(edit.credential_type, 'claude')
  assert.equal(edit.verification_status, 'not_required')
  assert.equal(edit.last_refresh, '2026-11-09T10:00:00Z')
  assert.equal(edit.credential_email, 'name@example.com')
  assert.deepEqual(result.missing, [])
  assert.equal(result.accountFilled, false)
  assert.deepEqual(missingAccountFields({ ...complete, ...edit }), [])

  // import-style record fills account + password too and reports what is still missing
  const partial = {}
  const r2 = applyCredentialJson(
    partial,
    JSON.stringify({ account: 'x@example.com', password: 'pw', auth_json: { access_token: 'a' } }),
  )
  assert.equal(partial.account, 'x@example.com')
  assert.equal(partial.password, 'pw')
  assert.equal(r2.accountFilled, true)
  assert.ok(r2.missing.includes('refresh_token'))
  assert.equal(r2.missing.includes('claude_device_ids'), false)

  assert.throws(() => applyCredentialJson({}, '{not json'), /JSON/)
  assert.throws(() => applyCredentialJson({}, '"text"'), /对象/)

  const dates = defaultAccountDates(new Date('2026-01-31T12:00:00Z'))
  assert.equal(dates.register_time, '2026-01-31')
  assert.equal(dates.plan_start_time, '2026-01-31')
  assert.equal(dates.plan_end_time, '2026-02-28')
  assert.equal(defaultAccountDates(new Date('2026-11-09T00:00:00Z')).plan_end_time, '2026-12-09')
})

const afterOAuth = {
  account: 'a@b.co',
  register_location: 'US',
  plan: 'claude/cc-pro',
  register_time: '2025-01-01',
  access_token: 'a',
  refresh_token: 'r',
  credential_email: 'a@b.co',
  account_uuid: 'u',
  organization_uuid: 'o',
  organization_name: 'n',
  credential_type: 'claude',
  last_refresh: '2026-11-01T00:00:00Z',
  expired: '2026-12-01T00:00:00Z',
  verification_status: 'not_required',
}

test('completion checklist lists what OAuth cannot provide and tracks progress', () => {
  const items = completionChecklist(afterOAuth, { connection: '平台 A' })
  assert.deepEqual(
    items.map((i) => i.key),
    ['password', 'plan_dates', 'device_ids', 'connection', 'register_location', 'proxy'],
  )
  // US region is already filled; custom proxy is optional for US.
  assert.deepEqual(
    items.map((i) => i.done),
    [false, false, true, false, true, true],
  )
  assert.equal(firstMissingAnchor(afterOAuth), fieldAnchors.password)
  const progressed = {
    ...afterOAuth,
    password: 'p',
    plan_start_time: '2026-01-01',
    plan_end_time: '2026-02-01',
    proxy_id: 'px',
    platform_connection_id: 'c',
  }
  const next = completionChecklist(progressed, { connection: '平台 A', proxy: '印度代理' })
  assert.deepEqual(
    next.filter((i) => !i.done).map((i) => i.key),
    [],
  )
  assert.equal(next.find((i) => i.key === 'proxy').hint, '已选 印度代理')
  assert.equal(next.find((i) => i.key === 'connection').hint, '已选 平台 A')
  assert.equal(next.find((i) => i.key === 'register_location').hint, '已选 US')
  assert.equal(next.find((i) => i.key === 'device_ids').done, true)
  assert.equal(firstMissingAnchor(progressed), null)
})

test('conditional checklist items appear only while missing; saved credentials count as done', () => {
  const bare = completionChecklist({})
  assert.deepEqual(
    bare.slice(0, 3).map((i) => i.key),
    ['account', 'plan', 'register_time'],
  )
  const editing = completionChecklist({
    id: 'x',
    credentials_configured: true,
    password_configured: true,
    account: 'a@b.co',
    plan: 'p',
    register_time: '2025-01-01',
    platform_connection_id: 'c',
  })
  assert.deepEqual(
    editing.filter((i) => !i.done).map((i) => i.key),
    ['plan_dates', 'register_location'],
  )
  assert.equal(
    firstMissingAnchor({
      account: 'a@b.co',
      password: 'p',
      plan: 'p',
      register_location: 'US',
      register_time: '2025-01-01',
      plan_start_time: '2026-01-01',
      plan_end_time: '2026-02-01',
      platform_connection_id: 'c',
      proxy_id: 'px',
      claude_device_ids_text: 'd',
    }),
    fieldAnchors.credentials,
  )
})

test('token expiry is described safely', () => {
  const now = new Date('2026-11-09T12:00:00Z')
  assert.equal(describeTokenExpiry('2026-11-09T20:00:00Z', now), '令牌 8 小时后到期')
  assert.equal(describeTokenExpiry('2026-11-09T12:30:00Z', now), '令牌 30 分钟后到期')
  assert.equal(describeTokenExpiry('2026-11-12T12:00:00Z', now), '令牌 3 天后到期')
  assert.equal(describeTokenExpiry('2026-11-09T11:00:00Z', now), '令牌已过期')
  assert.equal(describeTokenExpiry('nope', now), '')
  assert.equal(describeTokenExpiry(undefined, now), '')
})

test('missing credential fields surface as one checklist item and date-order errors anchor to the dates', () => {
  const pasted = {
    account: 'a@b.co',
    password: 'p',
    plan: 'p',
    register_location: 'US',
    register_time: '2025-01-01',
    plan_start_time: '2026-01-01',
    plan_end_time: '2026-02-01',
    platform_connection_id: 'c',
    proxy_id: 'px',
    claude_device_ids_text: 'd',
    access_token: 'a',
    refresh_token: 'r',
  }
  const items = completionChecklist(pasted)
  const creds = items.find((i) => i.key === 'credentials')
  assert.ok(creds, 'credentials item present')
  assert.equal(creds.done, false)
  assert.equal(creds.anchor, fieldAnchors.credentials)
  assert.match(creds.hint, /organization_name/)
  assert.equal(firstMissingAnchor(pasted), fieldAnchors.credentials)
  // once the credential is complete the item disappears
  assert.equal(
    completionChecklist(complete).some((i) => i.key === 'credentials'),
    false,
  )
  // saved credentials never ask for credential fields
  assert.equal(
    completionChecklist({ id: 'x', credentials_configured: true }).some((i) => i.key === 'credentials'),
    false,
  )
  // only a date-ordering problem left → point at the end date field, not the credential grid
  const misordered = { ...complete, plan_start_time: '2026-12-01', plan_end_time: '2026-11-15' }
  assert.deepEqual(missingAccountFields(misordered), ['套餐结束日期须至少晚于开始日期一天'])
  assert.equal(firstMissingAnchor(misordered), fieldAnchors.planEnd)
})

test('a hand-written proxy_url is acknowledged in the proxy row', () => {
  const items = completionChecklist({ ...complete, proxy_id: '' })
  const proxy = items.find((i) => i.key === 'proxy')
  assert.equal(proxy.done, true)
  assert.equal(proxy.hint, '已填写 proxy_url')
})

test('OAuth session proof survives form fill and both submission payloads', () => {
  const edit = { ...complete }
  applyOAuthResult(edit, {
    auth_json: buildCredential(complete),
    warnings: [],
    oauth_session_id: 'retained-session',
  })
  assert.equal(edit.oauth_session_id, 'retained-session')
  assert.equal(buildOnboardPayload(edit).oauth_session_id, 'retained-session')
  assert.equal(buildReauthorizePayload(edit).oauth_session_id, 'retained-session')
})

test('parseCopilotAuthJson validates 4 required fields, strips proxy_url, and rejects free plan', () => {
  const valid = parseCopilotAuthJson(
    JSON.stringify({
      type: 'github_oauth',
      oauth_token: 'ghu_test_token',
      expected_login: 'demo-hash',
      expected_plan: 'individual_max',
      proxy_url: 'http://should-be-stripped:8080',
    }),
  )
  assert.deepEqual(valid, {
    type: 'github_oauth',
    oauth_token: 'ghu_test_token',
    expected_login: 'demo-hash',
    expected_plan: 'individual_max',
  })
  assert.equal('proxy_url' in valid, false)

  assert.throws(
    () =>
      parseCopilotAuthJson(
        JSON.stringify({
          type: 'github_oauth',
          oauth_token: 'ghu_x',
          expected_login: 'demo-hash',
          expected_plan: 'free',
        }),
      ),
    /free/i,
  )
  assert.throws(
    () =>
      parseCopilotAuthJson(
        JSON.stringify({
          type: 'github_oauth',
          oauth_token: 'ghu_x',
          expected_login: 'user@example.com',
          expected_plan: 'individual_max',
        }),
      ),
    /用户名/,
  )
  assert.throws(
    () =>
      parseCopilotAuthJson(
        JSON.stringify({
          type: 'github_oauth',
          oauth_token: 'ghu_x',
        }),
      ),
    /expected_login/,
  )
})

test('Copilot onboarding payload enforces password, GitHub username, and mode-specific proxy rules', () => {
  const baseCopilot = {
    vendor: 'copilot',
    account: 'demo-hash',
    password: 'copilot-password',
    plan: 'copilot/individual_max',
    register_location: 'US',
    register_time: '2026-11-01',
    plan_start_time: '2026-11-02',
    plan_end_time: '2026-12-02',
    platform_connection_id: 'conn',
  }

  // Manual auth_json + US allows omitting proxy_id.
  const usManual = { ...baseCopilot }
  applyCopilotAuthJson(
    usManual,
    JSON.stringify({
      type: 'github_oauth',
      oauth_token: 'ghu_manual',
      expected_login: 'demo-hash',
      expected_plan: 'individual_max',
    }),
  )
  assert.deepEqual(missingAccountFields(usManual), [])
  const usManualPayload = buildOnboardPayload(usManual)
  assert.equal(usManualPayload.vendor, 'copilot')
  assert.equal(usManualPayload.password, 'copilot-password')
  assert.equal(usManualPayload.proxy_id, undefined)
  assert.deepEqual(usManualPayload.auth_json, {
    type: 'github_oauth',
    oauth_token: 'ghu_manual',
    expected_login: 'demo-hash',
    expected_plan: 'individual_max',
  })

  // Manual auth_json + non-US requires proxy_id.
  const jpManual = { ...usManual, register_location: 'JP' }
  assert.ok(missingAccountFields(jpManual).length > 0)
  assert.throws(() => buildOnboardPayload(jpManual), /proxy_id/)

  // One-click OAuth + US STILL requires proxy_id.
  const usOAuth = { ...baseCopilot }
  applyCopilotOAuthSummary(usOAuth, {
    oauth_session_id: 'copilot-sess-1',
    account: 'demo-hash',
    expected_plan: 'individual_max',
    suggested_plan: 'copilot/individual_max',
  })
  assert.ok(missingAccountFields(usOAuth).length > 0)
  assert.throws(() => buildOnboardPayload(usOAuth), /proxy_id/)

  const usOAuthWithProxy = { ...usOAuth, proxy_id: 'px-us' }
  const oauthPayload = buildOnboardPayload(usOAuthWithProxy)
  assert.equal(oauthPayload.vendor, 'copilot')
  assert.equal(oauthPayload.oauth_session_id, 'copilot-sess-1')
  assert.equal(oauthPayload.proxy_id, 'px-us')
  assert.equal(oauthPayload.auth_json, undefined)

  // Copilot requires password (unlike AGY).
  assert.throws(() => buildOnboardPayload({ ...usManual, password: '' }), /密码/)

  // Copilot keeps only remark among optional metadata fields and omits Claude/AGY extras.
  const withExtras = buildOnboardPayload({
    ...usManual,
    balance: 50,
    tags: ['coding'],
    payment_method: 'paypal',
    register_device: 'Mac',
    recharge_time: '2026-11-01',
    warranty_period: 30,
    remark: 'keep-me',
  })
  assert.equal(withExtras.remark, 'keep-me')
  assert.equal(withExtras.balance, undefined)
  assert.equal(withExtras.tags, undefined)
  assert.equal(withExtras.payment_method, undefined)
  assert.equal(withExtras.register_device, undefined)
  assert.equal(withExtras.recharge_time, undefined)
  assert.equal(withExtras.warranty_period, undefined)

  // Copilot allows email account independent of auth_json.expected_login and preserves extra auth_json keys.
  const emailCopilot = { ...baseCopilot, account: 'user@example.com', plan: 'copilot/pro' }
  applyCopilotAuthJson(
    emailCopilot,
    JSON.stringify({
      type: 'github_oauth',
      oauth_token: 'ghu_extra',
      expected_login: 'example-user',
      expected_plan: 'individual_max',
      extra_flag: 'keep-downstream',
      proxy_url: 'http://strip-me:8080',
    }),
  )
  const emailPayload = buildOnboardPayload(emailCopilot)
  assert.equal(emailPayload.account, 'user@example.com')
  assert.equal(emailPayload.plan, 'copilot/pro')
  assert.deepEqual(emailPayload.auth_json, {
    type: 'github_oauth',
    oauth_token: 'ghu_extra',
    expected_login: 'example-user',
    expected_plan: 'individual_max',
    extra_flag: 'keep-downstream',
  })

  // Reauthorize payload supports both OAuth session and manual auth_json.
  assert.deepEqual(buildReauthorizePayload({ ...usOAuthWithProxy }), {
    proxy_id: 'px-us',
    oauth_session_id: 'copilot-sess-1',
  })
  assert.deepEqual(buildReauthorizePayload({ ...usManual }), {
    proxy_id: '',
    auth_json: usManual.copilot_auth_json,
  })
})

test('parseAgyAuthJson supports RT shorthand and full Antigravity CLI JSON while stripping proxy_url', () => {
  const rt = parseAgyAuthJson(JSON.stringify({ refresh_token: '1//example-rt', proxy_url: 'http://strip:8080' }))
  assert.equal(rt.mode, 'rt')
  assert.deepEqual(rt.auth, { refresh_token: '1//example-rt' })

  const cli = parseAgyAuthJson(
    JSON.stringify({
      auth_method: 'consumer',
      id_token_email: 'demo@example.com',
      proxy_url: 'http://strip:8080',
      token: {
        access_token: 'at',
        token_type: 'Bearer',
        refresh_token: '1//cli-rt',
        expiry: '2026-12-16T09:00:00Z',
      },
    }),
  )
  assert.equal(cli.mode, 'cli')
  assert.equal(cli.email, 'demo@example.com')
  assert.equal('proxy_url' in cli.auth, false)

  assert.throws(() => parseAgyAuthJson(JSON.stringify({ refresh_token: '  ' })), /refresh_token/)
  assert.throws(() => parseAgyAuthJson(JSON.stringify({ auth_method: 'consumer' })), /id_token_email/)
})

test('AGY onboarding payload enforces mode-specific proxy rules (one-click needs proxy; manual US optional)', () => {
  const baseAgy = {
    vendor: 'agy',
    account: 'demo@example.com',
    plan: 'agy/pro',
    register_location: 'US',
    register_time: '2026-11-01',
    plan_start_time: '2026-11-02',
    plan_end_time: '2026-12-02',
    platform_connection_id: 'conn',
  }

  // Manual RT + US allows omitting proxy_id and password.
  const usRt = { ...baseAgy }
  applyAgyAuthJson(usRt, JSON.stringify({ refresh_token: '1//us-rt' }))
  assert.deepEqual(missingAccountFields(usRt), [])
  const usRtPayload = buildOnboardPayload(usRt)
  assert.equal(usRtPayload.vendor, 'agy')
  assert.equal(usRtPayload.password, undefined)
  assert.equal(usRtPayload.proxy_id, undefined)
  assert.deepEqual(usRtPayload.auth_json, { refresh_token: '1//us-rt' })

  // Manual RT + non-US requires proxy_id.
  const jpRt = { ...usRt, register_location: 'JP' }
  assert.ok(missingAccountFields(jpRt).length > 0)
  assert.throws(() => buildOnboardPayload(jpRt), /proxy_id/)

  // One-click OAuth + US STILL requires proxy_id.
  const usOAuth = { ...baseAgy }
  applyAgyOAuthSummary(usOAuth, { oauth_session_id: 'agy-sess-1', account: 'demo@example.com' })
  assert.ok(missingAccountFields(usOAuth).length > 0)
  assert.throws(() => buildOnboardPayload(usOAuth), /proxy_id/)

  const usOAuthPayload = buildOnboardPayload({ ...usOAuth, proxy_id: 'px-agy' })
  assert.equal(usOAuthPayload.oauth_session_id, 'agy-sess-1')
  assert.equal(usOAuthPayload.proxy_id, 'px-agy')
  assert.equal(usOAuthPayload.auth_json, undefined)

  // Reauthorize payload supports manual AGY auth_json too.
  assert.deepEqual(buildReauthorizePayload({ ...usRt }), {
    proxy_id: '',
    auth_json: { refresh_token: '1//us-rt' },
  })
})

test('Copilot reauthorization preserves the delivery email', () => {
  const edit = { id: 'existing', vendor: 'copilot', account: 'user@example.com' }
  applyCopilotOAuthSummary(edit, { oauth_session_id: 'renewed', account: 'manual-user' })
  assert.equal(edit.account, 'user@example.com')
  assert.equal(edit.oauth_session_id, 'renewed')
})

test('REGISTER_LOCATIONS follows the documented region list', async () => {
  const { REGISTER_LOCATIONS, isSupportedRegisterLocation } = await import('../src/model/register-location.ts')
  for (const code of ['US', 'TR', 'AT', 'CH', 'SE', 'RU', 'AR', 'AF', 'AM', 'AZ', 'EG', 'ET', 'FJ']) {
    assert.equal(isSupportedRegisterLocation(code), true, `${code} should be supported`)
    assert.ok(REGISTER_LOCATIONS.includes(code), `${code} should be in REGISTER_LOCATIONS`)
  }
  for (const code of ['AI', 'CN', 'MO', 'PR']) {
    assert.equal(isSupportedRegisterLocation(code), false, `${code} should be rejected`)
  }
  assert.equal(REGISTER_LOCATIONS.length, 196)
})

test('AGY manual import distinguishes malformed JSON from an unknown wrapper and preserves extra fields', () => {
  const auth = {
    token: {
      access_token: 'access',
      refresh_token: 'refresh',
      expiry: '2026-12-12T18:51:37.764653897+08:00',
      token_type: 'Bearer',
    },
    auth_method: 'consumer',
    id_token_email: 'demo@example.com',
    data: { writer_id: 'test' },
    unified: true,
  }
  assert.deepEqual(parseAgyAuthJson(JSON.stringify(auth)).auth, auth)
  assert.throws(() => parseAgyAuthJson(JSON.stringify({ auth_json: '{"bad":' })), /合法的 JSON/)
  assert.throws(() => parseAgyAuthJson(JSON.stringify({ other: auth })), /未识别到 AGY/)
  assert.throws(() => parseAgyAuthJson(JSON.stringify([auth, auth])), /JSON 对象/)
})

test('Copilot accepts wrapped credentials without changing extra fields or exposing invalid JSON', () => {
  const auth = {
    type: 'github_oauth',
    oauth_token: 'test-token',
    expected_login: 'demo-user',
    expected_plan: 'individual_max',
    data: { writer_id: 'keep' },
  }
  for (const input of [
    auth,
    [auth],
    { auth_json: auth },
    { data: auth },
    { data: { auth_json: JSON.stringify(auth) } },
    JSON.stringify(auth),
  ]) {
    assert.deepEqual(parseCopilotAuthJson(JSON.stringify(input)), auth)
  }
  assert.throws(() => parseCopilotAuthJson(JSON.stringify({ auth_json: '{"private":' })), /合法的 JSON/)
  assert.throws(() => parseCopilotAuthJson(JSON.stringify([auth, auth])), /一份/)
  assert.throws(() => parseCopilotAuthJson(JSON.stringify({ ...auth, oauth_token: {} })), /oauth_token/)
  assert.throws(() => parseCopilotAuthJson(JSON.stringify({ other: auth })), /未识别到 Copilot/)
})

test('AGY parses stringified credentials and preserves optional token fields exactly', () => {
  const auth = {
    auth_method: 'consumer',
    id_token_email: 'demo@example.com',
    token: { access_token: 'access', refresh_token: 'refresh', expiry: '2026-12-03T12:00:00Z', expires_in: 3599 },
    writer_id: 'writer',
  }
  assert.deepEqual(parseAgyAuthJson(JSON.stringify(JSON.stringify(auth))).auth, auth)
  assert.throws(() => parseAgyAuthJson('{"refresh_token":{}}'), /refresh_token/)
  assert.throws(
    () => parseAgyAuthJson(JSON.stringify({ ...auth, token: { ...auth.token, access_token: [] } })),
    /access_token/,
  )
})
