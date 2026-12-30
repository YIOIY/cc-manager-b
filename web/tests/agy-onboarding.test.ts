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
const agyPlans = [
  { label: 'agy/pro', value: 'agy/pro' },
  { label: 'agy/ultra-5x', value: 'agy/ultra-5x' },
  { label: 'agy/ultra-20x', value: 'agy/ultra-20x' },
]

const jsonResp = (data: unknown, status = 200) => new Response(JSON.stringify({ data }), { status })

const inputStub = {
  template:
    '<input :value="modelValue" :placeholder="placeholder" :disabled="disabled" @input="$emit(\'update:modelValue\', $event.target.value)" />',
  props: ['modelValue', 'placeholder', 'disabled', 'type'],
}

const radioGroupStub = defineComponent({
  name: 'ElRadioGroupStub',
  props: { modelValue: String, disabled: Boolean },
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
  CopilotOAuthPanel: { template: '<div data-copilot-panel />' },
}

const defaultConnections = [
  { id: 'conn-1', name: 'Platform A', base_url: 'https://plat.example', enabled: true, timezone: 'UTC' },
]

beforeEach(() => {
  session.value = { authenticated: true, csrf_token: 'csrf' }
  vi.stubGlobal('fetch', fetchMock)
  localStorage.clear()
  fetchMock.mockImplementation((url: RequestInfo) => {
    const u = String(url)
    if (u.includes('/models?vendor=agy')) return Promise.resolve(jsonResp(agyPlans))
    if (u.includes('/models')) return Promise.resolve(jsonResp([]))
    return Promise.resolve(jsonResp({}))
  })
})

afterEach(() => {
  wrappers.splice(0).forEach((w) => w.unmount())
  vi.unstubAllGlobals()
  fetchMock.mockReset()
  confirm.mockClear()
})

function mountDialog(
  proxies: Array<{
    id: string
    name: string
    scheme: string
    host: string
    port: number
    enabled: boolean
    copilot_shared_count?: number
  }> = [],
) {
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

test('proxies already shared by Copilot accounts are offered to Copilot only', async () => {
  const wrapper = mountDialog([
    { id: 'free', name: 'Free', scheme: 'http', host: 'free.example', port: 80, enabled: true },
    {
      id: 'shared',
      name: 'Shared',
      scheme: 'http',
      host: 'shared.example',
      port: 80,
      enabled: true,
      copilot_shared_count: 2,
    },
  ])
  await flushPromises()
  const options = () => wrapper.findAll('[data-proxy-picker] option').map((o) => o.attributes('value'))

  expect(options()).toEqual(['', 'free'])
  await wrapper.find('[data-vendor-radio="agy"]').trigger('click')
  await flushPromises()
  expect(options()).toEqual(['', 'free'])
  wrapper.getComponent({ name: 'ElRadioGroupStub' }).vm.$emit('update:modelValue', 'copilot')
  await flushPromises()
  await flushPromises()
  expect(options()).toEqual(['', 'free', 'shared'])
  await wrapper.get('[data-proxy-picker]').setValue('shared')
  await wrapper.find('[data-vendor-radio="agy"]').trigger('click')
  await flushPromises()
  expect(options()).toEqual(['', 'free'])
  expect((wrapper.get('[data-proxy-picker]').element as HTMLSelectElement).value).toBe('')
  await wrapper.get('[data-agy-mode="oauth"]').trigger('click')
  expect(wrapper.get('[data-agy-start]').attributes('disabled')).toBeDefined()
  wrapper.getComponent({ name: 'ElRadioGroupStub' }).vm.$emit('update:modelValue', 'copilot')
  await flushPromises()
  await flushPromises()
  await wrapper.get('[data-proxy-picker]').setValue('shared')
  await wrapper.find('[data-vendor-radio="claude"]').trigger('click')
  await flushPromises()
  expect(options()).toEqual(['', 'free'])
  expect((wrapper.get('[data-proxy-picker]').element as HTMLSelectElement).value).toBe('')
})

test('selecting AGY shows guide entry button and opens AgyGuideDialog with RT/CLI examples and error table', async () => {
  const wrapper = mountDialog()
  await flushPromises()

  expect(wrapper.find('[data-agy-guide-btn]').exists()).toBe(false)

  await wrapper.find('[data-vendor-radio="agy"]').trigger('click')
  await flushPromises()

  const guideBtn = wrapper.find('[data-agy-guide-btn]')
  expect(guideBtn.exists()).toBe(true)

  await guideBtn.trigger('click')
  await flushPromises()

  expect(wrapper.text()).toContain('AGY 上号指引')
  expect(wrapper.text()).toContain('{"refresh_token":"EXAMPLE_REFRESH_TOKEN"}')
  expect(wrapper.text()).toContain('~/.gemini/antigravity-cli/antigravity-oauth-token')
  expect(wrapper.text()).toContain('invalid_grant')
  expect(wrapper.text()).toContain('agy:account_ineligible')
  expect(wrapper.get('[data-agy-rt-example]').text()).toBe('EXAMPLE_REFRESH_TOKEN')
  expect(wrapper.get('[data-agy-rt-submit]').text()).toBe('{"refresh_token":"EXAMPLE_REFRESH_TOKEN"}')
  expect(wrapper.find('[data-copy-agy-rt]').exists()).toBe(false)
  expect(wrapper.find('[data-copy-agy-feedback]').exists()).toBe(true)
})

test('AGY one-click requires proxy even for US; manual RT on US submits without proxy or password', async () => {
  let onboardBody: Record<string, unknown> | undefined
  fetchMock.mockImplementation((url: RequestInfo, init?: RequestInit) => {
    const u = String(url)
    if (u.includes('/models?vendor=agy')) return Promise.resolve(jsonResp(agyPlans))
    if (u.endsWith('/accounts/onboard') && init?.method === 'POST') {
      onboardBody = JSON.parse(String(init.body || '{}'))
      return Promise.resolve(jsonResp({ account: { id: 'acc-agy', account: 'demo@example.com' } }))
    }
    return Promise.resolve(jsonResp({}))
  })

  const wrapper = mountDialog([])
  await flushPromises()

  await wrapper.find('[data-vendor-radio="agy"]').trigger('click')
  await flushPromises()

  // The system proxy keeps manual mode and locks one-click authorization.
  expect(wrapper.get('[data-agy-mode="manual"]').classes()).toContain('is-active')
  expect(wrapper.get('[data-agy-mode="oauth"]').attributes('disabled')).toBeDefined()
  expect(wrapper.find('[data-system-proxy-hint]').exists()).toBe(true)
  expect(wrapper.find('[data-agy-start]').exists()).toBe(false)
  expect(wrapper.find('[data-agy-fill-rt]').exists()).toBe(false)
  expect((wrapper.get('[data-agy-manual-input]').element as HTMLInputElement).value).toBe('')
  expect(wrapper.get('[data-agy-manual-parse]').attributes('disabled')).toBeDefined()

  // A bare RT is wrapped into the RT shorthand on submit.
  await wrapper.find('[data-agy-manual-input]').setValue('1//real-rt')
  await wrapper.find('[data-agy-manual-parse]').trigger('click')
  await flushPromises()
  expect(wrapper.find('[data-agy-manual-done]').exists()).toBe(true)

  // Advance to Step 2 without a proxy on US.
  await wrapper.find('[data-next]').trigger('click')
  await flushPromises()

  // Fill Google email, plan, and dates (no password field for AGY).
  expect(wrapper.find('#field-password').exists()).toBe(false)
  await wrapper.find('#field-account input').setValue('demo@example.com')
  await wrapper.find('#field-plan select').setValue('agy/pro')
  await wrapper.find('#field-register-time input').setValue('2026-11-01')
  await wrapper.find('#field-plan-start input').setValue('2026-11-02')
  await wrapper.find('#field-plan-end input').setValue('2026-12-02')
  await flushPromises()

  // Step 2 -> Step 3 -> Submit.
  await wrapper.find('[data-next]').trigger('click')
  await flushPromises()
  expect(wrapper.find('[data-review]').exists()).toBe(true)

  await wrapper.find('[data-submit]').trigger('click')
  await flushPromises()

  expect(onboardBody).toBeDefined()
  const submitted = onboardBody as Record<string, unknown>
  expect(submitted.vendor).toBe('agy')
  expect(submitted.account).toBe('demo@example.com')
  expect(submitted.plan).toBe('agy/pro')
  expect(submitted.proxy_id).toBeUndefined()
  expect(submitted.password).toBeUndefined()
  expect(submitted.auth_json).toEqual({ refresh_token: '1//real-rt' })
})

test.each(['paste', 'file', 'data', 'wrapped string'])('AGY manual full credentials via %s', async (source) => {
  const wrapper = mountDialog([])
  await flushPromises()
  await wrapper.get('[data-vendor-radio="agy"]').trigger('click')
  await wrapper.get('[data-agy-mode="manual"]').trigger('click')
  const auth = {
    token: {
      access_token: 'test-access',
      token_type: 'Bearer',
      refresh_token: 'test_-refresh',
      expiry: '2026-12-12T18:51:37.764653897+08:00',
    },
    auth_method: 'consumer',
    unified: true,
    id_token_email: 'demo@example.com',
  }
  const text = JSON.stringify(
    source === 'data'
      ? { data: auth }
      : source === 'wrapped string'
        ? { data: { auth_json: JSON.stringify(auth) } }
        : auth,
  )
  if (source === 'file') {
    const picker = wrapper.get('[data-agy-file-input]')
    Object.defineProperty(picker.element, 'files', { value: [new File([text], 'auth.json')] })
    await picker.trigger('change')
  } else {
    await wrapper.get('[data-agy-manual-input]').setValue(text)
    await wrapper.get('[data-agy-manual-parse]').trigger('click')
  }
  await flushPromises()
  expect(wrapper.find('[data-agy-manual-done]').exists()).toBe(true)
  await wrapper.get('[data-next]').trigger('click')
  await flushPromises()
  expect((wrapper.get('#field-account input').element as HTMLInputElement).value).toBe(auth.id_token_email)
})
