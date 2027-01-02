<template>
  <el-select
    v-if="canFilterOwners"
    v-model="owner"
    filterable
    clearable
    :disabled="disabled"
    style="width: 220px"
    :placeholder="t('subaccounts.team')"
    :aria-label="t('list.filters.owner')"
    :value-on-clear="''"
    @visible-change="retry"
  >
    <el-option :value="''" :label="t('subaccounts.team')" />
    <el-option v-for="item in ownerChoices" :key="item.value" :value="item.value" :label="item.label" />
  </el-select>
  <span v-if="ownerError" role="alert">{{ ownerError }}</span>
</template>
<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useTeamOwners } from '../composables/useTeamOwners'
defineProps<{ disabled?: boolean }>()
const owner = defineModel<string>({ required: true })
const { t } = useI18n()
const { canFilterOwners, ownerChoices, ownerError, loadOwners } = useTeamOwners()
function retry(open: boolean) {
  if (open && ownerError.value) void loadOwners()
}
</script>
