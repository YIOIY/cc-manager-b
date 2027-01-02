<template>
  <PageHead :eyebrow="t('platformBills.eyebrow')" :title="t('platformBills.title')"
    ><TeamOwnerSelect v-model="owner_user_id"
  /></PageHead>
  <el-tabs v-model="tab" class="bills-tabs">
    <el-tab-pane :label="t('list.bills.tabDaily')" name="daily">
      <PlatformBills
        :owner_user_id="owner_user_id"
        @configure="router.push({ name: 'connections' })"
        @manage-accounts="router.push({ name: 'accounts' })"
      />
    </el-tab-pane>
    <el-tab-pane :label="t('list.bills.tabModels')" name="models" lazy>
      <BillModelsPanel :owner_user_id="owner_user_id" />
    </el-tab-pane>
  </el-tabs>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import TeamOwnerSelect from '../components/TeamOwnerSelect.vue'
import { useRoute, useRouter } from 'vue-router'
import PageHead from '../components/PageHead.vue'
import { ref } from 'vue'
import PlatformBills from '../components/PlatformBills.vue'
import BillModelsPanel from '../components/BillModelsPanel.vue'

const { t } = useI18n()
const router = useRouter()
const initialOwner = useRoute().query.f_owner_user_id
const owner_user_id = ref(typeof initialOwner === 'string' ? initialOwner : '')
const tab = ref<'daily' | 'models'>('daily')
</script>
