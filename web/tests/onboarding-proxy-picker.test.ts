import { afterEach, expect, test, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import OnboardingProxyPicker from '../src/components/OnboardingProxyPicker.vue'
import { session } from '../src/api'
const permission = vi.hoisted(() => ({ allowed: true }))
vi.mock('../src/composables/useSession', () => ({ can: () => permission.allowed }))
const stubs = {
  'el-radio-group': {
    props: ['modelValue'],
    emits: ['update:modelValue'],
    template: '<div><slot /></div>',
  },
  'el-radio': {
    props: ['value', 'disabled'],
    template:
      '<button type="button" :disabled="disabled" @click="$parent.$emit(\'update:modelValue\', value)"><slot /></button>',
  },
  'el-input': {
    props: ['modelValue', 'id'],
    template: '<input :id="id" :value="modelValue" @input="$emit(\'update:modelValue\',$event.target.value)" />',
  },
  'el-input-number': {
    props: ['modelValue', 'id'],
    template:
      '<input class="number" :id="id" :value="modelValue" @input="$emit(\'update:modelValue\', Number($event.target.value))" />',
  },
  'el-button': {
    props: ['disabled', 'loading'],
    template: '<button :disabled="disabled || loading" @click="$emit(\'click\')"><slot /></button>',
  },
  'el-select': {
    props: ['modelValue', 'id'],
    template:
      '<select :id="id" :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"><slot /></select>',
  },
  'el-option': {
    props: ['value', 'label', 'disabled'],
    template: '<option :value="value" :disabled="disabled">{{label}}</option>',
  },
}
afterEach(() => {
  vi.unstubAllGlobals()
  permission.allowed = true
})
test('parses an authenticated address, creates once and returns a pool id without exposing the password', async () => {
  session.value = { authenticated: true, csrf_token: 'csrf' }
  const fetch = vi.fn().mockResolvedValue(new Response(JSON.stringify({ data: { id: 'created' } }), { status: 201 }))
  vi.stubGlobal('fetch', fetch)
  const w = mount(OnboardingProxyPicker, { props: { modelValue: '', proxies: [] }, global: { stubs } })
  await w.get('[data-proxy-source="new"]').trigger('click')
  expect(w.find('[data-proxy-address]').exists()).toBe(true)
  await w.get('[data-proxy-address]').setValue('http://alice:secret@proxy.example.com:8080')
  await flushPromises()
  expect(w.get('[data-proxy-address]').element).toMatchObject({ value: 'proxy.example.com' })
  expect(w.get('#onboarding-proxy-port').element).toMatchObject({ value: '8080' })
  expect(w.get('#onboarding-proxy-username').element).toMatchObject({ value: 'alice' })
  expect(w.get('#onboarding-proxy-password').element).toMatchObject({ value: 'secret' })
  expect(w.get('[data-save-proxy]').text()).toMatch(/检测并保存|Probe and save/)
  await w.get('[data-save-proxy]').trigger('click')
  await flushPromises()
  expect(fetch).toHaveBeenCalledTimes(1)
  const body = JSON.parse(fetch.mock.calls[0]![1].body)
  expect(body).toMatchObject({
    scheme: 'http',
    host: 'proxy.example.com',
    port: 8080,
    username: 'alice',
    password: 'secret',
  })
  expect(w.emitted('update:modelValue')?.at(-1)).toEqual(['created'])
  expect(JSON.stringify(w.emitted('created'))).not.toContain('secret')
  w.unmount()
})
test('a malformed paste leaves host editable and a failed create preserves input for correction', async () => {
  session.value = { authenticated: true, csrf_token: 'csrf' }
  const fetch = vi
    .fn()
    .mockResolvedValue(
      new Response(JSON.stringify({ error: { message: '保存失败', code: 'FAILED' } }), { status: 500 }),
    )
  vi.stubGlobal('fetch', fetch)
  const w = mount(OnboardingProxyPicker, { props: { modelValue: '', proxies: [] }, global: { stubs } })
  await w.get('[data-proxy-source="new"]').trigger('click')
  await w.get('[data-proxy-address]').setValue('ftp://host:20')
  await flushPromises()
  expect((w.get('[data-proxy-address]').element as HTMLInputElement).value).toBe('ftp://host:20')
  await w.get('[data-proxy-address]').setValue('host:8080:user:pass')
  await flushPromises()
  expect((w.get('[data-proxy-address]').element as HTMLInputElement).value).toBe('host')
  expect((w.get('#onboarding-proxy-port').element as HTMLInputElement).value).toBe('8080')
  expect((w.get('#onboarding-proxy-username').element as HTMLInputElement).value).toBe('user')
  expect((w.get('#onboarding-proxy-password').element as HTMLInputElement).value).toBe('pass')
  await w.get('[data-save-proxy]').trigger('click')
  await flushPromises()
  expect(fetch).toHaveBeenCalledTimes(1)
  expect((w.get('[data-proxy-address]').element as HTMLInputElement).value).toBe('host')
  expect(w.emitted('created')).toBeUndefined()
  w.unmount()
})
test('users without proxy-create permission can select existing proxies but cannot create one', async () => {
  permission.allowed = false
  const w = mount(OnboardingProxyPicker, { props: { modelValue: '', proxies: [] }, global: { stubs } })
  const create = w.get('[data-proxy-source="new"]')
  expect(create.attributes('disabled')).toBeDefined()
  expect(w.get('[data-proxy-source="existing"]').attributes('disabled')).toBeUndefined()
  await create.trigger('click')
  expect(create.classes()).not.toContain('is-active')
  w.unmount()
})
test('the picker defaults to the system proxy and blocks only while a new proxy is being entered', async () => {
  const w = mount(OnboardingProxyPicker, {
    props: {
      modelValue: '',
      proxies: [{ id: 'off', name: '停用', host: 'h', port: 1, scheme: 'http', enabled: false }],
    },
    global: { stubs },
  })
  expect(w.get('.proxy-source-tab.is-active').attributes('data-proxy-source')).toBe('system')
  expect(w.get('.proxy-source-tab.is-active').text()).toBe('使用平台自有代理')
  expect(w.text()).not.toContain('待接入')
  expect(w.find('[data-proxy-address]').exists()).toBe(false)
  expect(w.find('select').exists()).toBe(false)
  expect(w.emitted('pending')).toBeUndefined()
  await w.get('[data-proxy-source="new"]').trigger('click')
  expect(w.emitted('pending')?.at(-1)).toEqual([true])
  expect(w.find('[data-proxy-address]').exists()).toBe(true)
  await w.get('[data-proxy-source="system"]').trigger('click')
  expect(w.emitted('pending')?.at(-1)).toEqual([false])
  w.unmount()
  const bound = mount(OnboardingProxyPicker, {
    props: {
      modelValue: 'p',
      proxies: [{ id: 'p', name: 'A', host: 'h', port: 1, scheme: 'http', enabled: true }],
    },
    global: { stubs },
  })
  expect(bound.get('.proxy-source-tab.is-active').attributes('data-proxy-source')).toBe('existing')
  bound.unmount()
})
