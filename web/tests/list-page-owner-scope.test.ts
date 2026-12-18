import { afterEach, expect, test, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { effectScope, ref } from 'vue'
import { listConfigs } from '../src/list-model'

const { api, replace } = vi.hoisted(() => ({
  api: vi.fn(),
  replace: vi.fn().mockResolvedValue(undefined),
}))
vi.mock('../src/api', () => ({ api, errorMessage: (e: unknown) => String(e) }))
vi.mock('vue-router', () => ({
  useRoute: () => ({ name: 'accounts', query: { tab: 'unassigned' } }),
  useRouter: () => ({ replace }),
}))

import { useListPage } from '../src/composables/useListPage'

afterEach(() => {
  api.mockReset()
  replace.mockClear()
})

test('the 未分配 tab lists only unassigned accounts and every other tab leaves them out', async () => {
  api.mockResolvedValue({
    data: {
      items: [],
      pagination: { total: 0 },
      tab_counts: { all: 3, using: 1, offline: 0, ban: 0, abnormal: 1, unassigned: 2 },
    },
  })
  const scope = effectScope()
  const page = scope.run(() => useListPage(ref(listConfigs.accounts)))!
  expect(page.statusTab.value).toBe('unassigned')

  await page.load()
  const first = new URLSearchParams(String(api.mock.calls.at(-1)![0]).split('?')[1])
  expect(first.get('owner_scope')).toBe('unassigned')
  expect(first.get('abnormal')).toBeNull()
  expect(page.tabCounts.value.unassigned).toBe(2)

  for (const tab of ['all', 'using', 'abnormal'] as const) {
    page.setStatusTab(tab)
    await flushPromises()
    const params = new URLSearchParams(String(api.mock.calls.at(-1)![0]).split('?')[1])
    expect(params.get('owner_scope'), tab).toBe('assigned')
  }
  expect(replace).toHaveBeenLastCalledWith({ query: { tab: 'abnormal' } })
  scope.stop()
})
