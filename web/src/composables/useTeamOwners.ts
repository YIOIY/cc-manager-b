import { computed, onMounted, ref } from 'vue'
import { api, errorMessage } from '../api'
import { t } from '../i18n'
import { useSession } from './useSession'
import type { User } from '../types/api'

type Owner = Pick<User, 'id' | 'username' | 'nickname' | 'enabled'>

export function useTeamOwners() {
  const { user, isAgent } = useSession()
  const canFilterOwners = computed(() => !!user.value?.is_admin || isAgent())
  const members = ref<Owner[]>([])
  const ownerError = ref('')
  const ownerChoices = computed(() =>
    members.value.map((u) => {
      const name = u.nickname ? `${u.nickname}（${u.username}）` : u.username
      const suffix = u.id === user.value?.id ? t('subaccounts.self') : !u.enabled ? t('users.statusDisabled') : ''
      return { value: u.id, label: suffix ? `${name} · ${suffix}` : name }
    }),
  )
  async function loadOwners() {
    if (!canFilterOwners.value) return
    try {
      const { data } = await api<Owner[]>('/lookups/owners')
      members.value = data
        .slice()
        .sort(
          (a, b) =>
            Number(b.id === user.value?.id) - Number(a.id === user.value?.id) ||
            (a.nickname || a.username).localeCompare(b.nickname || b.username, 'zh'),
        )
      ownerError.value = ''
    } catch (e) {
      ownerError.value = errorMessage(e)
    }
  }
  onMounted(loadOwners)
  return { canFilterOwners, ownerChoices, ownerError, loadOwners }
}
