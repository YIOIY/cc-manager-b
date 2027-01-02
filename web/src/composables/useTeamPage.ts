import { onMounted, ref, watch } from 'vue'
import { api, errorMessage } from '../api'
import type { User } from '../types/api'

export function useTeamPage(endpoint: string) {
  const rows = ref<User[]>([])
  const loading = ref(false)
  const error = ref('')
  const page = ref(1)
  const pageSize = ref(20)
  const total = ref(0)
  let sequence = 0
  async function load() {
    const request = ++sequence
    loading.value = true
    try {
      const { data } = await api<{ items: User[]; pagination: { total: number } }>(
        endpoint + `?page=${page.value}&page_size=${pageSize.value}`,
      )
      if (request !== sequence) return
      rows.value = data.items
      total.value = data.pagination.total
      error.value = ''
    } catch (e) {
      if (request === sequence) error.value = errorMessage(e)
    } finally {
      if (request === sequence) loading.value = false
    }
  }

  watch(
    pageSize,
    () => {
      page.value = 1
    },
    { flush: 'sync' },
  )
  watch([page, pageSize], load)
  onMounted(load)
  return { rows, loading, error, page, pageSize, total, load }
}
