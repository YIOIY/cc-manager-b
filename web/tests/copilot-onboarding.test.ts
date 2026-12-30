import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent } from 'vue'
import AccountFormDialog from '../src/components/AccountFormDialog.vue'
import { session } from '../src/api'

const { confirm } = vi.hoisted(() => ({ confirm: vi.fn().mockResolvedValue(undefined) }))
vi.mock('element-plus', () => ({ ElMessageBox: { confirm } }))
vi.mock('../src/composables/useSession', () => ({
  can: () => true,
  canOnboard: () => true,
  onboardAllowed: () => true,
  onboardBlockedMessage: () => 'blocked',
  useSession: () => ({
    check: async () => {},
    onboardAllowed: () => true,
    onboardBlockedMessage: () => 'blocked',
    canOnboard: () => true,
    can: () => true,
    owns: () => true,
    user: { value: { id: 'me', is_admin: true, permissions: [], can_onboard: true } },
  }),
}))

const fetchMock = vi.fn()
const wrappers: VueWrapper[] = []
const copilotPlans = [
  { label: 'copilot/individual_max', value: 'copilot/individual_max' },
  { label: 'copilot/business', value: 'copilot/business' },
]

const jsonResp = (data: unknown, status = 200) => new Response(JSON.stringify({ data }), { status })

const inputStub = {
  template:
    '<input :value="modelValue" :placeholder="placeholder" :disabled="disabled" @input="$emit(\'update:modelValue\', $event.target.value)" />',
  props: ['modelValue', 'placeholder', 'disabled', 'type'],
}

const radioGroupStub = defineComponent({
  name: 'ElRadioGroupStub',
  props: { modelValue: { type: String, default: '' }, disabled: Boolean },
  emits: ['update:modelValue'],
  template: '<div class="stub-radio-group"><slot /></div>',
})

const stubs = {
  'el-dialog': {
    props: ['modelValue', 'title'],
    template:
      '<div v-if="modelValue" class="stub-dialog" :data-dialog-title="title"><slot name="header" /><slot /><slot name="footer" /></div>',
  },
  'el-form': { template: '<form @submit.prevent><slot /></form>' },
  'el-form-item': {
    template:
      '<div class="stub-form-item"><label>{{ label }}</label><slot name="label" /><slot /><span class="stub-error">{{ error }}</span></div>',
    props: ['label', 'error', 'required'],
  },
  'el-input': inputStub,
  'el-date-picker': inputStub,
  'el-input-number': inputStub,
  'el-select': {
    template:
      '<select :value="modelValue" :disabled="disabled" @change="$emit(\'update:modelValue\', $event.target.value)"><slot /></select>',
    props: ['modelValue', 'disabled'],
  },
  'el-option': {
    template: '<option :value="value" :disabled="disabled">{{ label }}</option>',
    props: ['value', 'label', 'disabled'],
  },
  'el-radio-group': radioGroupStub,
  'el-radio': {
    props: ['value', 'disabled'],
    template:
      '<button type="button" :disabled="disabled" :data-vendor-radio="value" @click="$parent.$emit(\'update:modelValue\', value)"><slot /></button>',
  },
  'el-button': {
    props: ['disabled', 'loading'],
    template: '<button type="button" :disabled="disabled" @click="$emit(\'click\', $event)"><slot /></button>',
  },
  'el-alert': {
    props: ['title', 'type'],
    template: '<div role="alert" class="stub-alert">{{ title }}</div>',
  },
  OnboardingProxyPicker: {
    props: ['modelValue', 'proxies', 'disabled'],
    emits: ['update:modelValue', 'created', 'busy', 'dirty', 'pending'],
    template:
      '<select data-proxy-picker :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"><option value="">none</option><option v-for="p in proxies" :key="p.id" :value="p.id">{{ p.name }}</option></select>',
  },
  ClaudeOAuthPanel: { template: '<div data-claude-panel />' },
}

const defaultConnections = [
  { id: 'conn-1', name: 'Platform A', base_url: 'https://plat.example', enabled: true, timezone: 'UTC' },
]
const defaultProxies = [{ id: 'px-1', name: 'US Proxy', scheme: 'http', host: '1.2.3.4', port: 8080, enabled: true }]

beforeEach(() => {
  vi.useFakeTimers()
  session.value = { authenticated: true, csrf_token: 'csrf' }
  vi.stubGlobal('fetch', fetchMock)
  localStorage.clear()
  fetchMock.mockImplementation((url: RequestInfo) => {
    const u = String(url)
    if (u.includes('/models?vendor=copilot')) return Promise.resolve(jsonResp(copilotPlans))
    if (u.includes('/models')) return Promise.resolve(jsonResp([]))
    return Promise.resolve(jsonResp({}))
  })
})

afterEach(() => {
  wrappers.splice(0).forEach((w) => w.unmount())
  vi.useRealTimers()
  vi.unstubAllGlobals()
  fetchMock.mockReset()
  confirm.mockClear()
})

function mountDialog(proxies = defaultProxies) {
  const wrapper = mount(AccountFormDialog, {
    props: {
      modelValue: true,
      account: null,
      connections: defaultConnections,
      proxies,
    },
    global: { stubs },
  })
  wrappers.push(wrapper)
  return wrapper
}

test('selecting Copilot shows guide entry button and opens CopilotGuideDialog with download link', async () => {
  const wrapper = mountDialog()
  await flushPromises()

  // Before selecting Copilot, guide button is hidden.
  expect(wrapper.find('[data-copilot-guide-btn]').exists()).toBe(false)

  expect(wrapper.find('[data-vendor-radio="copilot"]').exists()).toBe(false)
  wrapper.getComponent({ name: 'ElRadioGroupStub' }).vm.$emit('update:modelValue', 'copilot')
  await flushPromises()
  await flushPromises()

  const guideBtn = wrapper.find('[data-copilot-guide-btn]')
  expect(guideBtn.exists()).toBe(true)

  await guideBtn.trigger('click')
  await flushPromises()

  const downloadLink = wrapper.find('[data-download-copilot-script]')
  expect(downloadLink.exists()).toBe(true)
  expect(downloadLink.attributes('href')).toBe('/downloads/copilot_auth.py')
  expect(wrapper.text()).toContain('python3 copilot_auth.py demo-hash')
  expect(wrapper.text()).toContain('expected_plan')
  expect(wrapper.find('[data-copy-copilot-feedback]').exists()).toBe(true)
})

test('Copilot one-click mode requires proxy even for US; manual mode allows US without proxy and rejects free plan', async () => {
  const wrapper = mountDialog([])
  await flushPromises()

  wrapper.getComponent({ name: 'ElRadioGroupStub' }).vm.$emit('update:modelValue', 'copilot')
  await flushPromises()
  await flushPromises()

  // The system proxy keeps manual mode and locks one-click authorization.
  expect(wrapper.get('[data-copilot-mode="manual"]').classes()).toContain('is-active')
  expect(wrapper.get('[data-copilot-mode="oauth"]').attributes('disabled')).toBeDefined()
  expect(wrapper.find('[data-system-proxy-hint]').exists()).toBe(true)
  expect(wrapper.find('[data-copilot-start]').exists()).toBe(false)

  // Free plan is rejected immediately with clear alert.
  const manualInput = wrapper.find('[data-copilot-manual-input]')
  await manualInput.setValue(
    JSON.stringify({
      type: 'github_oauth',
      oauth_token: 'ghu_free',
      expected_login: 'demo-hash',
      expected_plan: 'free',
    }),
  )
  await wrapper.find('[data-copilot-manual-parse]').trigger('click')
  await flushPromises()
  expect(wrapper.find('.stub-alert').text()).toMatch(/free/i)
  expect(wrapper.find('[data-copilot-manual-done]').exists()).toBe(false)

  // Valid 4-field JSON succeeds without proxy for US.
  await manualInput.setValue(
    JSON.stringify({
      type: 'github_oauth',
      oauth_token: 'ghu_paid',
      expected_login: 'demo-hash',
      expected_plan: 'individual_max',
    }),
  )
  await wrapper.find('[data-copilot-manual-parse]').trigger('click')
  await flushPromises()
  expect(wrapper.find('[data-copilot-manual-done]').exists()).toBe(true)

  // Advance to Step 2 without a proxy on US -> succeeds!
  await wrapper.find('[data-next]').trigger('click')
  await flushPromises()
  expect(wrapper.text()).toContain('GitHub 用户名')
  expect(wrapper.text()).toContain('交付密码')
  expect(wrapper.find('#field-device-ids').exists()).toBe(false)
})

test('Copilot one-click Device Flow starts, polls until ready, and submits vendor=copilot with oauth_session_id', async () => {
  let pollCount = 0
  let onboardBody: Record<string, unknown> | undefined
  fetchMock.mockImplementation((url: RequestInfo, init?: RequestInit) => {
    const u = String(url)
    if (u.includes('/models?vendor=copilot')) return Promise.resolve(jsonResp(copilotPlans))
    if (u.endsWith('/copilot-oauth/sessions') && init?.method === 'POST') {
      return Promise.resolve(
        jsonResp({
          id: 'cop-sess-1',
          verification_uri: 'https://github.com/login/device',
          user_code: 'ABCD-1234',
          interval: 2,
          expires_at: '2099-01-01T00:00:00Z',
          account: 'demo-hash',
          proxy_id: 'px-1',
        }),
      )
    }
    if (u.endsWith('/copilot-oauth/sessions/cop-sess-1/poll')) {
      pollCount++
      if (pollCount === 1) {
        return Promise.resolve(jsonResp({ status: 'pending', interval: 2, expires_at: '2099-01-01T00:00:00Z' }))
      }
      return Promise.resolve(
        jsonResp({
          status: 'ready',
          oauth_session_id: 'cop-sess-1',
          vendor: 'copilot',
          account: 'demo-hash',
          expected_plan: 'individual_max',
          suggested_plan: 'copilot/individual_max',
          credential_status: 'verified',
        }),
      )
    }
    if (u.endsWith('/accounts/onboard') && init?.method === 'POST') {
      onboardBody = JSON.parse(String(init.body || '{}'))
      return Promise.resolve(jsonResp({ account: { id: 'acc-1', account: 'demo-hash' } }))
    }
    return Promise.resolve(jsonResp({}))
  })

  const wrapper = mountDialog()
  await flushPromises()

  // Select proxy and Copilot vendor.
  await wrapper.find('[data-proxy-picker]').setValue('px-1')
  wrapper.getComponent({ name: 'ElRadioGroupStub' }).vm.$emit('update:modelValue', 'copilot')
  await flushPromises()
  await flushPromises()

  // Enter GitHub username and start Device Flow.
  await wrapper.find('[data-copilot-mode="oauth"]').trigger('click')
  await wrapper.find('[data-copilot-login-input]').setValue('demo-hash')
  await wrapper.find('[data-copilot-start]').trigger('click')
  await flushPromises()

  expect(wrapper.find('[data-copilot-user-code]').text()).toBe('ABCD-1234')

  // First poll -> pending, second poll -> ready.
  await vi.advanceTimersByTimeAsync(2000)
  await flushPromises()
  expect(pollCount).toBe(1)
  expect(wrapper.find('[data-copilot-oauth-done]').exists()).toBe(false)

  await vi.advanceTimersByTimeAsync(2000)
  await flushPromises()
  expect(pollCount).toBe(2)
  expect(wrapper.find('[data-copilot-oauth-done]').exists()).toBe(true)

  // Step 1 -> Step 2 (profile).
  await wrapper.find('[data-next]').trigger('click')
  await flushPromises()

  // Copilot Step 2 renders only a single remark input, not the collapsible optional fields (balance/tags/payment).
  expect(wrapper.find('.account-optional-section').exists()).toBe(false)
  expect(wrapper.find('[data-copilot-remark]').exists()).toBe(true)
  await wrapper.find('[data-copilot-remark] input').setValue('copilot-only-remark')

  // Copilot plan dropdown must contain only copilot/* plans (no agy/* leakage).
  const planOptions = wrapper.findAll('#field-plan option').map((o) => o.element.getAttribute('value'))
  expect(planOptions).toEqual(['copilot/individual_max', 'copilot/business'])

  // Fill required password and dates on Step 2.
  const inputs = wrapper.findAll(
    '#field-register-time input, #field-password input, #field-plan-start input, #field-plan-end input',
  )
  expect(inputs.length).toBe(4)
  await wrapper.find('#field-register-time input').setValue('2026-11-01')
  await wrapper.find('#field-password input').setValue('my-gh-password')
  await wrapper.find('#field-plan-start input').setValue('2026-11-02')
  await wrapper.find('#field-plan-end input').setValue('2026-12-02')
  await flushPromises()

  // Step 2 -> Step 3 (review) -> Submit.
  await wrapper.find('[data-next]').trigger('click')
  await flushPromises()
  expect(wrapper.find('[data-review]').exists()).toBe(true)

  await wrapper.find('[data-submit]').trigger('click')
  await flushPromises()

  expect(onboardBody).toBeDefined()
  const submitted = onboardBody as Record<string, unknown>
  expect(submitted.vendor).toBe('copilot')
  expect(submitted.account).toBe('demo-hash')
  expect(submitted.password).toBe('my-gh-password')
  expect(submitted.oauth_session_id).toBe('cop-sess-1')
  expect(submitted.proxy_id).toBe('px-1')
  expect(submitted.plan).toBe('copilot/individual_max')
  expect(submitted.remark).toBe('copilot-only-remark')
  expect(submitted.balance).toBeUndefined()
  expect(submitted.tags).toBeUndefined()
  expect(submitted.payment_method).toBeUndefined()
  expect(submitted.auth_json).toBeUndefined()

  // Continue adding without waiting for the parent's lookup refresh.
  await wrapper.get('[data-add-another]').trigger('click')
  await flushPromises()
  expect(wrapper.find('[data-copilot-start]').exists()).toBe(true)
  expect((wrapper.get('[data-proxy-picker]').element as HTMLSelectElement).value).toBe('px-1')
  await wrapper.setProps({ proxies: [{ ...defaultProxies[0]!, copilot_shared_count: 1 }] })
  await wrapper.find('[data-vendor-radio="claude"]').trigger('click')
  await flushPromises()
  expect(wrapper.find('[data-proxy-picker] option[value="px-1"]').exists()).toBe(false)
  // Once the server has confirmed the binding, later lookup changes win.
  await wrapper.setProps({ proxies: defaultProxies })
  await flushPromises()
  expect(wrapper.find('[data-proxy-picker] option[value="px-1"]').exists()).toBe(true)
})

test('Switching from AGY (with an AGY plan) to Copilot clears AGY plans and never mixes them into Copilot dropdown', async () => {
  const agyPlans = [
    { label: 'agy/pro', value: 'agy/pro' },
    { label: 'agy/ultra-20x', value: 'agy/ultra-20x' },
  ]
  const copilotPlans = [
    { label: 'copilot/individual_max', value: 'copilot/individual_max' },
    { label: 'copilot/business', value: 'copilot/business' },
  ]
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string) => {
      const u = String(url)
      if (u.includes('/models?vendor=agy')) return Promise.resolve(jsonResp(agyPlans))
      if (u.includes('/models?vendor=copilot')) return Promise.resolve(jsonResp(copilotPlans))
      return Promise.resolve(jsonResp([]))
    }),
  )

  const wrapper = mountDialog()
  await flushPromises()

  // First configure AGY manual RT and advance to Step 2, picking an AGY plan.
  await wrapper.find('[data-vendor-radio="agy"]').trigger('click')
  await flushPromises()
  await wrapper.find('[data-agy-mode="manual"]').trigger('click')
  await wrapper.find('[data-agy-manual-input]').setValue(JSON.stringify({ refresh_token: '1//rt-switch' }))
  await wrapper.find('[data-agy-manual-parse]').trigger('click')
  await flushPromises()
  await wrapper.find('[data-next]').trigger('click')
  await flushPromises()
  await wrapper.find('#field-plan select').setValue('agy/pro')
  await flushPromises()

  // Go back to Step 1, switch vendor to Copilot, parse Copilot manual JSON, and enter Step 2.
  await wrapper.find('[data-back]').trigger('click')
  await flushPromises()
  wrapper.getComponent({ name: 'ElRadioGroupStub' }).vm.$emit('update:modelValue', 'copilot')
  await flushPromises()
  await flushPromises()
  await wrapper.find('[data-copilot-mode="manual"]').trigger('click')
  await wrapper.find('[data-copilot-manual-input]').setValue(
    JSON.stringify({
      type: 'github_oauth',
      oauth_token: 'ghu_switch',
      expected_login: 'switch-user',
      expected_plan: 'business',
    }),
  )
  await wrapper.find('[data-copilot-manual-parse]').trigger('click')
  await flushPromises()
  await wrapper.find('[data-next]').trigger('click')
  await flushPromises()

  const planOptions = wrapper.findAll('#field-plan option').map((o) => o.element.getAttribute('value'))
  expect(planOptions).toEqual(['copilot/individual_max', 'copilot/business'])
  expect(planOptions.some((p) => String(p).startsWith('agy/'))).toBe(false)
})

test.each(['manual', 'restart'])('Copilot clears the authorization when switching to %s', async (action) => {
  let resolvePoll!: (response: Response) => void
  const poll = new Promise<Response>((resolve) => {
    resolvePoll = resolve
  })
  fetchMock.mockImplementation((url: RequestInfo) => {
    const u = String(url)
    if (u.endsWith('/copilot-oauth/sessions')) {
      return Promise.resolve(jsonResp({ id: 'late', interval: 5, user_code: 'ABCD-1234' }))
    }
    if (u.endsWith('/late/poll')) return poll
    return Promise.resolve(jsonResp({}))
  })
  const wrapper = mountDialog()
  await flushPromises()
  await wrapper.find('[data-proxy-picker]').setValue('px-1')
  wrapper.getComponent({ name: 'ElRadioGroupStub' }).vm.$emit('update:modelValue', 'copilot')
  await flushPromises()
  await flushPromises()
  await wrapper.find('[data-copilot-mode="oauth"]').trigger('click')
  await wrapper.find('[data-copilot-login-input]').setValue('demo-hash')
  await wrapper.find('[data-copilot-start]').trigger('click')
  await flushPromises()
  await vi.advanceTimersByTimeAsync(5000)
  expect(fetchMock.mock.calls.some(([url]) => String(url).endsWith('/late/poll'))).toBe(true)
  if (action === 'manual') await wrapper.find('[data-copilot-mode="manual"]').trigger('click')
  resolvePoll(jsonResp({ status: 'ready', oauth_session_id: 'late', account: 'demo-hash', expected_plan: 'business' }))
  await flushPromises()
  if (action === 'restart') {
    expect(wrapper.find('[data-next]').attributes('disabled')).toBeUndefined()
    await wrapper.find('[data-copilot-oauth-done] button').trigger('click')
    await flushPromises()
  } else {
    await wrapper.find('[data-copilot-mode="oauth"]').trigger('click')
  }
  expect(wrapper.find('[data-next]').attributes('disabled')).toBeDefined()
  expect(wrapper.find('[data-copilot-oauth-done]').exists()).toBe(false)
})

test.each(['paste', 'file'])('Copilot manual import reads nested JSON via %s', async (source) => {
  const wrapper = mountDialog([])
  await flushPromises()
  wrapper.getComponent({ name: 'ElRadioGroupStub' }).vm.$emit('update:modelValue', 'copilot')
  await flushPromises()
  await wrapper.get('[data-copilot-mode="manual"]').trigger('click')
  const auth = { type: 'github_oauth', oauth_token: 'test', expected_login: 'demo-hash', expected_plan: 'business' }
  const text = JSON.stringify({ data: { auth_json: JSON.stringify(auth) } })
  if (source === 'file') {
    const picker = wrapper.get('[data-copilot-file-input]')
    Object.defineProperty(picker.element, 'files', { value: [new File([text], 'auth.json')] })
    await picker.trigger('change')
  } else {
    await wrapper.get('[data-copilot-manual-input]').setValue(text)
    await wrapper.get('[data-copilot-manual-parse]').trigger('click')
  }
  await flushPromises()
  expect(wrapper.find('[data-copilot-manual-done]').exists()).toBe(true)
})
