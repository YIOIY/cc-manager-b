<template>
  <form class="search-row" @submit.prevent="emit('apply')">
    <el-input
      :model-value="draftQuery"
      :placeholder="config.placeholder ? t(config.placeholder) : ''"
      clearable
      :aria-label="t('list.panel.keywordSearchAria')"
      @update:model-value="emit('update:draftQuery', $event)"
      @clear="emit('apply')"
    >
      <template #prefix><Search :size="17" /></template>
    </el-input>
    <el-button
      :class="{ 'is-filtered': activeFilterCount }"
      :aria-expanded="filtersOpen"
      @click="emit('update:filtersOpen', !filtersOpen)"
    >
      <SlidersHorizontal :size="15" />{{ t('list.panel.filterConditions')
      }}<span v-if="activeFilterCount" class="filter-count">{{ activeFilterCount }}</span>
      <ChevronDown :size="14" :class="{ rotated: filtersOpen }" />
    </el-button>
    <el-button native-type="submit" type="primary">{{ t('common.query') }}</el-button>
    <el-button
      :disabled="!hasConditions && !draftQuery && !Object.values(draftConditions).some(hasValue)"
      @click="emit('reset')"
      >{{ t('common.reset') }}</el-button
    >
  </form>
  <div v-show="filtersOpen" class="filter-panel">
    <div class="filter-grid">
      <div v-for="field in config.filters" :key="field.key" class="filter-field">
        <label :for="'filter-' + field.key">{{ t(field.label) }}</label>
        <el-select
          v-if="field.type === 'select'"
          :id="'filter-' + field.key"
          :model-value="draftConditions[field.key] ?? ''"
          clearable
          :filterable="field.key === 'owner_user_id'"
          :placeholder="
            field.key === 'owner_user_id' ? t('subaccounts.team') : t('list.panel.allField', { field: t(field.label) })
          "
          @update:model-value="set(field.key, $event)"
        >
          <el-option
            v-for="option in field.options"
            :key="option.value"
            :label="optionLabel(option, field)"
            :value="option.value"
          />
        </el-select>
        <el-date-picker
          v-else-if="field.type === 'date'"
          :id="'filter-' + field.key"
          :model-value="draftConditions[field.key] ?? ''"
          value-format="YYYY-MM-DD"
          :placeholder="t('list.panel.selectDate')"
          clearable
          @update:model-value="set(field.key, $event)"
        />
        <el-input-number
          v-else-if="field.type === 'number'"
          :id="'filter-' + field.key"
          :model-value="numberValue(field.key)"
          :min="0"
          :controls="false"
          :placeholder="t('list.panel.noLimit')"
          @update:model-value="set(field.key, $event)"
          @keyup.enter="emit('apply')"
        />
        <el-input
          v-else
          :id="'filter-' + field.key"
          :model-value="String(draftConditions[field.key] ?? '')"
          clearable
          :placeholder="t('list.panel.filterInput')"
          @update:model-value="set(field.key, $event)"
          @keyup.enter="emit('apply')"
        />
      </div>
    </div>
  </div>
  <div v-if="hasConditions" class="active-filters">
    <span>{{ t('list.panel.currentFilters') }}</span>
    <el-tag v-if="query" closable effect="plain" @close="emit('removeQuery')">{{
      t('list.filters.keyword', { query })
    }}</el-tag>
    <el-tag
      v-for="field in activeFields"
      :key="field.key"
      closable
      effect="plain"
      @close="emit('removeCondition', field.key)"
      >{{ t(field.label) }}：{{ conditionLabel(field) }}</el-tag
    >
    <el-button text size="small" @click="emit('reset')">{{ t('common.clearAll') }}</el-button>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { Search, SlidersHorizontal, ChevronDown } from 'lucide-vue-next'
import { hasValue, type Choice, type Conditions, type FilterField, type ListConfig } from '../list-model'

const { t } = useI18n()

const props = defineProps<{
  config: ListConfig
  draftQuery: string
  query: string
  draftConditions: Conditions
  conditions: Conditions
  filtersOpen: boolean
  activeFields: FilterField[]
  activeFilterCount: number
  hasConditions: boolean
}>()
const emit = defineEmits<{
  'update:draftQuery': [value: string]
  'update:draftConditions': [value: Conditions]
  'update:filtersOpen': [value: boolean]
  apply: []
  reset: []
  removeQuery: []
  removeCondition: [key: string]
}>()

function optionLabel(option: Choice, field: FilterField) {
  if (field.key === 'owner_user_id') return option.label
  return option.value === option.label ? option.value : t(option.label)
}

function set(key: string, value: unknown) {
  emit('update:draftConditions', { ...props.draftConditions, [key]: value as Conditions[string] })
}
function numberValue(key: string): number | undefined {
  const value = props.draftConditions[key]
  return hasValue(value) ? Number(value) : undefined
}
function conditionLabel(field: FilterField) {
  const value = props.conditions[field.key]
  const option = field.options?.find((o) => o.value === value)
  if (option) return optionLabel(option, field)
  return value
}
</script>

<style scoped>
.search-row {
  display: flex;
  gap: 8px;
  align-items: center;
  padding: 14px 16px;
  background: linear-gradient(180deg, #fff 0%, #fafbfc 100%);
}

:global(.search-row > .el-input) {
  flex: 1;
  min-width: 180px;
}

:global(.search-row > .el-button) {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  white-space: nowrap;
}

:global(.search-row .el-input__wrapper) {
  min-height: 38px;
  background: #f9f9f9 !important;
}

.filter-count {
  display: inline-grid;
  place-items: center;
  min-width: 18px;
  height: 18px;
  padding: 0 5px;
  border-radius: 99px;
  background: #d8eee8;
  color: var(--accent-dark);
  font-size: 10px;
}

.filter-panel {
  padding: 14px 16px 16px;
  border-top: 1px solid var(--line-soft);
  background: #f5f8fb;
}

.filter-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
}

.filter-field {
  min-width: 0;
}

:global(.filter-field > label) {
  display: block;
  color: var(--muted-strong);
  font-size: 11px;
  font-weight: 700;
  margin-bottom: 6px;
}

:global(.filter-field .el-input) {
  width: 100%;
}

:global(.filter-field .el-select) {
  width: 100%;
}

:global(.filter-field .el-date-editor) {
  width: 100%;
}

:global(.filter-field .el-input-number) {
  width: 100%;
}

.filter-caption {
  margin: 12px 0 0;
  color: #91a0a8;
  font-size: 11px;
}

.active-filters {
  display: flex;
  gap: 7px;
  flex-wrap: wrap;
  align-items: center;
  padding: 0 14px 12px;
  color: #89969d;
  font-size: 11px;
}

:global(.active-filters .el-tag) {
  border-radius: 5px;
}

:global(.active-filters .el-button) {
  margin-left: auto;
}

.platform-monitor .search-row {
  padding: 13px 20px;
}

:global(.platform-monitor .search-row .el-input__wrapper) {
  background: #2a2b30 !important;
  box-shadow: 0 0 0 1px #21324a inset !important;
}

:global(.platform-monitor .search-row .el-input__inner) {
  color: #dbe9f6;
}

.platform-monitor .filter-panel {
  background: #232429;
  border-color: #20334c;
}

:global(.platform-monitor .filter-field > label) {
  color: #6e849d;
}

.platform-monitor .filter-caption {
  color: #6e849d;
}

.platform-monitor .active-filters {
  color: #7890a9;
}

.platform-monitor .search-row {
  padding: 13px 15px;
}

:global(.platform-monitor .search-row .el-input__wrapper) {
  background: #f9f9f9 !important;
  box-shadow: 0 0 0 1px #dfe8ea inset !important;
}

:global(.platform-monitor .search-row .el-input__inner) {
  color: var(--ink-soft);
}

.platform-monitor .filter-panel {
  background: var(--surface-soft);
  border-color: var(--line-soft);
}

:global(.platform-monitor .filter-field > label) {
  color: var(--muted-strong);
}

.platform-monitor .filter-caption {
  color: var(--muted-strong);
}

.platform-monitor .active-filters {
  color: #89969d;
}

@media (max-width: 980px) {
  .filter-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 620px) {
  .search-row {
    flex-wrap: wrap;
  }
  :global(.search-row > .el-input) {
    flex-basis: 100%;
  }
  .filter-grid {
    grid-template-columns: 1fr;
  }
}
</style>
