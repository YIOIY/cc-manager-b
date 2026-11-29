<template>
  <PageHead
    :eyebrow="t('platformBills.eyebrow')"
    :title="t('platformBills.title')"
    :description="t(listConfigs.platformBills!.description)"
  />
  <el-tabs v-model="tab" class="bills-tabs">
    <el-tab-pane :label="t('list.bills.tabDaily')" name="daily">
      <PlatformBills
        @configure="router.push({ name: 'connections' })"
        @manage-accounts="router.push({ name: 'accounts' })"
      />
    </el-tab-pane>
    <el-tab-pane :label="t('list.bills.tabModels')" name="models" lazy>
      <BillModelsPanel />
    </el-tab-pane>
  </el-tabs>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import PageHead from '../components/PageHead.vue'
import { ref } from 'vue'
import PlatformBills from '../components/PlatformBills.vue'
import BillModelsPanel from '../components/BillModelsPanel.vue'
import { listConfigs } from '../list-model'

const { t } = useI18n()
const router = useRouter()
const tab = ref<'daily' | 'models'>('daily')
</script>
