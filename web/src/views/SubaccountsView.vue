<template>
  <PageHead v-if="!embedded" eyebrow="ACCESS CONTROL" :title="t('subaccounts.title')">
    <el-button :loading="loading" @click="load"><RefreshCw :size="15" />{{ t('users.refresh') }}</el-button>
    <el-button v-if="canCreate" type="primary" @click="openCreate"
      ><Plus :size="16" />{{ t('subaccounts.newSubaccount') }}</el-button
    >
  </PageHead>
  <div v-else class="page-actions" style="margin-bottom: 12px">
    <el-button :loading="loading" @click="load"><RefreshCw :size="15" />{{ t('users.refresh') }}</el-button>
    <el-button v-if="canCreate" type="primary" @click="openCreate"
      ><Plus :size="16" />{{ t('subaccounts.newSubaccount') }}</el-button
    >
  </div>
  <el-alert v-if="error" :title="error" type="error" show-icon @close="error = ''" />
  <section class="list-workspace panel access-table">
    <p class="muted">{{ t('subaccounts.statsHint') }}</p>
    <el-table v-loading="loading" :data="rows" row-key="id">
      <el-table-column :label="t('users.colUsername')" min-width="200">
        <template #default="{ row }">
          <div class="primary-cell">
            <span class="access-avatar" :class="{ 'is-disabled': !row.enabled }">{{
              (row.nickname || row.username).slice(0, 1).toUpperCase()
            }}</span>
            <div>
              <strong>{{ row.username }}</strong>
              <small>{{
                row.last_login_at
                  ? t('users.lastLogin', { time: formatDateTime(row.last_login_at) })
                  : t('users.neverLogin')
              }}</small>
            </div>
          </div>
        </template>
      </el-table-column>
      <el-table-column prop="account_count" :label="t('subaccounts.total')" width="105" align="right" />
      <el-table-column prop="linked_count" :label="t('subaccounts.linked')" width="95" align="right" />
      <el-table-column prop="active_count" :label="t('subaccounts.active')" width="105" align="right" />
      <el-table-column :label="t('subaccounts.bills')" width="155" align="right"
        ><template #default="{ row }">{{ row.bill_usd ?? '—' }}</template></el-table-column
      >
      <el-table-column :label="t('users.colNickname')" min-width="120">
        <template #default="{ row }">
          <span v-if="row.nickname">{{ row.nickname }}</span>
          <span v-else class="muted">{{ t('common.none') }}</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('users.colRemark')" min-width="180" show-overflow-tooltip>
        <template #default="{ row }">
          <span v-if="row.remark">{{ row.remark }}</span>
          <span v-else class="muted">{{ t('common.none') }}</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('users.colStatus')" width="100">
        <template #default="{ row }">
          <span class="access-state" :class="row.enabled ? 'is-on' : 'is-off'">{{
            row.enabled ? t('users.statusEnabled') : t('users.statusDisabled')
          }}</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('users.colCanOnboard')" width="100">
        <template #default="{ row }">
          <span class="access-state" :class="row.can_onboard !== false ? 'is-on' : 'is-off'">{{
            row.can_onboard !== false ? t('common.allow') : t('common.deny')
          }}</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" width="160" fixed="right">
        <template #default="{ row }">
          <el-button v-if="can('subaccounts.update')" text type="primary" @click="openEdit(row as User)">{{
            t('common.edit')
          }}</el-button>
          <el-dropdown
            v-if="can('subaccounts.update') || can('subaccounts.reset_password')"
            trigger="click"
            @command="(cmd: string) => command(cmd, row as User)"
          >
            <el-button text class="access-row-more"><MoreHorizontal :size="16" /></el-button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item v-if="can('subaccounts.reset_password')" command="password">{{
                  t('users.actionResetPassword')
                }}</el-dropdown-item>
                <el-dropdown-item v-if="can('subaccounts.update')" command="toggle">{{
                  row.enabled ? t('users.actionDisable') : t('users.actionEnable')
                }}</el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </template>
      </el-table-column>
      <template #empty
        ><div class="list-empty">
          <strong>{{ t('subaccounts.empty') }}</strong>
        </div></template
      >
    </el-table>
    <el-pagination
      v-model:current-page="page"
      v-model:page-size="pageSize"
      :total="total"
      :page-sizes="[10, 20, 50, 100]"
      layout="total, sizes, prev, pager, next"
    />
  </section>

  <el-dialog
    v-model="formOpen"
    :title="editing ? t('subaccounts.editTitle', { username: editing.username }) : t('subaccounts.createTitle')"
    width="480px"
  >
    <el-form label-position="top" :disabled="saving" @submit.prevent="save">
      <el-form-item v-if="!editing" :label="t('users.form.username')" :error="fieldErrors.username" required>
        <el-input v-model="form.username" @update:model-value="delete fieldErrors.username" />
      </el-form-item>
      <el-form-item :label="t('users.form.nickname')" :error="fieldErrors.nickname">
        <el-input v-model="form.nickname" @update:model-value="delete fieldErrors.nickname" />
      </el-form-item>
      <el-form-item :label="t('users.colRemark')" :error="fieldErrors.remark">
        <el-input v-model="form.remark" @update:model-value="delete fieldErrors.remark" />
      </el-form-item>
      <el-form-item v-if="!editing" :label="t('login.password')" :error="fieldErrors.password" required>
        <el-input
          v-model="form.password"
          @update:model-value="delete fieldErrors.password"
          type="password"
          show-password
          :placeholder="t('users.passwordMin')"
        />
      </el-form-item>
      <el-form-item :label="t('users.colCanOnboard')">
        <el-switch v-model="form.can_onboard" />
      </el-form-item>
      <el-form-item :label="t('users.colDailyOnboard')" :error="fieldErrors.daily_onboard_limit">
        <el-input-number
          v-model="form.daily_onboard_limit"
          @update:model-value="delete fieldErrors.daily_onboard_limit"
          :min="0"
          :max="100000"
        />
      </el-form-item>
      <el-alert v-if="formError" :title="formError" type="error" :closable="false" />
    </el-form>
    <template #footer>
      <el-button :disabled="saving" @click="formOpen = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="saving" @click="save">{{ t('common.save') }}</el-button>
    </template>
  </el-dialog>

  <el-dialog
    v-model="passwordOpen"
    :title="t('users.resetPassword') + ' · ' + (passwordTarget?.username || '')"
    width="440px"
  >
    <el-form label-position="top" @submit.prevent="savePassword">
      <el-form-item :label="t('users.newPassword')" :error="fieldErrors.password" required>
        <el-input
          v-model="newPassword"
          @update:model-value="delete fieldErrors.password"
          type="password"
          show-password
          :placeholder="t('users.passwordMin')"
        />
      </el-form-item>
      <p class="field-hint">{{ t('users.passwordResetHint') }}</p>
      <el-alert v-if="formError" :title="formError" type="error" :closable="false" />
    </el-form>
    <template #footer>
      <el-button @click="passwordOpen = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :disabled="newPassword.length < 12" :loading="saving" @click="savePassword">{{
        t('users.actionResetPassword')
      }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { useTeamPage } from '../composables/useTeamPage'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessageBox } from 'element-plus'
import { MoreHorizontal, Plus, RefreshCw } from 'lucide-vue-next'
import PageHead from '../components/PageHead.vue'
import { api, ApiError, errorMessage } from '../api'
import { applyFieldErrors } from '../errors'
import { useSession } from '../composables/useSession'
import { formatDateTime } from '../utils/format'
import type { User } from '../types/api'

const props = defineProps<{ endpoint?: string; embedded?: boolean }>()

const { t } = useI18n()
const { can } = useSession()
const canCreate = computed(() => can('subaccounts.create') || can('agents.update'))
const { rows, loading, error, page, pageSize, total, load } = useTeamPage(basePath())
const saving = ref(false)
const formOpen = ref(false)
const formError = ref('')
const fieldErrors = ref<Record<string, string>>({})

function resetFormErrors() {
  formError.value = ''
  fieldErrors.value = {}
}

const inlineFields = new Set(['username', 'nickname', 'remark', 'password', 'daily_onboard_limit'])

function showFormError(e: unknown) {
  if (e instanceof ApiError && e.fields.length) {
    fieldErrors.value = applyFieldErrors(e.fields)
    if (e.fields.every((f) => inlineFields.has(f.field))) return
  }
  formError.value = errorMessage(e)
}
const editing = ref<User | null>(null)
const passwordOpen = ref(false)
const passwordTarget = ref<User | null>(null)
const newPassword = ref('')
const form = reactive({
  username: '',
  nickname: '',
  remark: '',
  password: '',
  can_onboard: true,
  daily_onboard_limit: 0,
})

function basePath() {
  return props.endpoint || '/subaccounts'
}

function openCreate() {
  editing.value = null
  form.username = ''
  form.nickname = ''
  form.remark = ''
  form.password = ''
  form.can_onboard = true
  form.daily_onboard_limit = 0
  resetFormErrors()
  formOpen.value = true
}

function openEdit(row: User) {
  editing.value = row
  form.username = row.username
  form.nickname = row.nickname
  form.remark = row.remark
  form.password = ''
  form.can_onboard = row.can_onboard !== false
  form.daily_onboard_limit = row.daily_onboard_limit ?? 0
  resetFormErrors()
  formOpen.value = true
}

async function save() {
  saving.value = true
  resetFormErrors()
  try {
    if (editing.value) {
      await api(basePath() + '/' + editing.value.id, {
        method: 'PATCH',
        body: JSON.stringify({
          nickname: form.nickname,
          remark: form.remark,
          can_onboard: form.can_onboard,
          daily_onboard_limit: form.daily_onboard_limit,
          expected_version: editing.value.version,
        }),
      })
    } else {
      await api(basePath(), {
        method: 'POST',
        body: JSON.stringify({
          username: form.username,
          nickname: form.nickname,
          remark: form.remark,
          password: form.password,
          can_onboard: form.can_onboard,
          daily_onboard_limit: form.daily_onboard_limit,
        }),
      })
    }
    formOpen.value = false
    if (!editing.value && page.value !== 1) page.value = 1
    else await load()
  } catch (e) {
    showFormError(e)
  } finally {
    saving.value = false
  }
}

async function command(cmd: string, row: User) {
  if (cmd === 'password') {
    passwordTarget.value = row
    newPassword.value = ''
    resetFormErrors()
    passwordOpen.value = true
    return
  }
  if (cmd !== 'toggle') return
  if (row.enabled) {
    try {
      await ElMessageBox.confirm(
        t('subaccounts.disableConfirm', { username: row.username }),
        t('users.actionDisable'),
        {
          type: 'warning',
          confirmButtonText: t('users.actionDisable'),
          cancelButtonText: t('common.cancel'),
        },
      )
    } catch {
      return
    }
  }
  try {
    await api(basePath() + '/' + row.id, {
      method: 'PATCH',
      body: JSON.stringify({ enabled: !row.enabled, expected_version: row.version }),
    })
    await load()
  } catch (e) {
    error.value = errorMessage(e)
  }
}

async function savePassword() {
  if (!passwordTarget.value || newPassword.value.length < 12) return
  saving.value = true
  resetFormErrors()
  try {
    await api(basePath() + '/' + passwordTarget.value.id, {
      method: 'PATCH',
      body: JSON.stringify({ password: newPassword.value, expected_version: passwordTarget.value.version }),
    })
    passwordOpen.value = false
    await load()
  } catch (e) {
    showFormError(e)
  } finally {
    saving.value = false
  }
}
</script>
