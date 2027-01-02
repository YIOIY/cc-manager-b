<template>
  <PageHead eyebrow="ACCESS CONTROL" :title="t('agents.title')">
    <el-button :loading="loading" @click="load"><RefreshCw :size="15" />{{ t('users.refresh') }}</el-button>
    <el-button v-if="can('agents.create')" type="primary" @click="openCreate"
      ><Plus :size="16" />{{ t('agents.newAgent') }}</el-button
    >
  </PageHead>
  <el-alert v-if="error" :title="error" type="error" show-icon @close="error = ''" />
  <section class="list-workspace panel access-table">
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
      <el-table-column :label="t('users.colNickname')" min-width="120">
        <template #default="{ row }">
          <span v-if="row.nickname">{{ row.nickname }}</span>
          <span v-else class="muted">{{ t('common.none') }}</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('users.colRemark')" min-width="160" show-overflow-tooltip>
        <template #default="{ row }">
          <span v-if="row.remark">{{ row.remark }}</span>
          <span v-else class="muted">{{ t('common.none') }}</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('agents.colSubaccounts')" width="100">
        <template #default="{ row }">{{ row.subaccount_count ?? 0 }}</template>
      </el-table-column>
      <el-table-column :label="t('agents.colAccounts')" width="90">
        <template #default="{ row }">{{ row.account_count ?? 0 }}</template>
      </el-table-column>
      <el-table-column :label="t('users.colStatus')" width="100">
        <template #default="{ row }">
          <span class="access-state" :class="row.enabled ? 'is-on' : 'is-off'">{{
            row.enabled ? t('users.statusEnabled') : t('users.statusDisabled')
          }}</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" width="200" fixed="right">
        <template #default="{ row }">
          <el-button text type="primary" @click="openSubs(row as User)">{{ t('agents.viewSubaccounts') }}</el-button>
          <el-button v-if="can('agents.update')" text type="primary" @click="openEdit(row as User)">{{
            t('common.edit')
          }}</el-button>
          <el-dropdown
            v-if="can('agents.update') || can('agents.reset_password')"
            trigger="click"
            @command="(cmd: string) => command(cmd, row as User)"
          >
            <el-button text class="access-row-more"><MoreHorizontal :size="16" /></el-button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item v-if="can('agents.reset_password')" command="password">{{
                  t('users.actionResetPassword')
                }}</el-dropdown-item>
                <el-dropdown-item v-if="can('agents.update')" command="toggle">{{
                  row.enabled ? t('users.actionDisable') : t('users.actionEnable')
                }}</el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </template>
      </el-table-column>
      <template #empty
        ><div class="list-empty">
          <strong>{{ t('agents.empty') }}</strong>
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
    :title="editing ? t('agents.editTitle', { username: editing.username }) : t('agents.createTitle')"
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

  <el-drawer
    destroy-on-close
    v-model="subsOpen"
    :title="t('agents.subaccountsTitle', { username: subsAgent?.username || '' })"
    size="min(1200px, 96vw)"
  >
    <SubaccountsPanel
      v-if="subsAgent"
      embedded
      :endpoint="'/agents/' + subsAgent.id + '/subaccounts'"
      :key="subsAgent.id"
    />
  </el-drawer>
</template>

<script setup lang="ts">
import { useTeamPage } from '../composables/useTeamPage'
import { reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessageBox } from 'element-plus'
import { MoreHorizontal, Plus, RefreshCw } from 'lucide-vue-next'
import PageHead from '../components/PageHead.vue'
import SubaccountsPanel from './SubaccountsView.vue'
import { api, ApiError, errorMessage } from '../api'
import { applyFieldErrors } from '../errors'
import { useSession } from '../composables/useSession'
import { formatDateTime } from '../utils/format'
import type { User } from '../types/api'

const { t } = useI18n()
const { can } = useSession()
const { rows, loading, error, page, pageSize, total, load } = useTeamPage('/agents')
const saving = ref(false)
const formOpen = ref(false)
const formError = ref('')
const fieldErrors = ref<Record<string, string>>({})

function resetFormErrors() {
  formError.value = ''
  fieldErrors.value = {}
}

const inlineFields = new Set(['username', 'nickname', 'remark', 'password'])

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
const subsOpen = ref(false)
const subsAgent = ref<User | null>(null)
const form = reactive({ username: '', nickname: '', remark: '', password: '' })

function openCreate() {
  editing.value = null
  form.username = ''
  form.nickname = ''
  form.remark = ''
  form.password = ''
  resetFormErrors()
  formOpen.value = true
}

function openEdit(row: User) {
  editing.value = row
  form.username = row.username
  form.nickname = row.nickname
  form.remark = row.remark
  form.password = ''
  resetFormErrors()
  formOpen.value = true
}

function openSubs(row: User) {
  subsAgent.value = row
  subsOpen.value = true
}

watch(subsOpen, (open) => {
  if (!open) void load()
})

async function save() {
  saving.value = true
  resetFormErrors()
  try {
    if (editing.value) {
      await api('/agents/' + editing.value.id, {
        method: 'PATCH',
        body: JSON.stringify({ nickname: form.nickname, remark: form.remark, expected_version: editing.value.version }),
      })
    } else {
      await api('/agents', {
        method: 'POST',
        body: JSON.stringify({
          username: form.username,
          nickname: form.nickname,
          remark: form.remark,
          password: form.password,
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
  try {
    await ElMessageBox.confirm(
      row.enabled ? t('agents.disableConfirm', { username: row.username }) : t('agents.enableHint'),
      row.enabled ? t('users.actionDisable') : t('users.actionEnable'),
      {
        type: 'warning',
        confirmButtonText: row.enabled ? t('users.actionDisable') : t('users.actionEnable'),
        cancelButtonText: t('common.cancel'),
      },
    )
  } catch {
    return
  }
  try {
    await api('/agents/' + row.id, {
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
    await api('/agents/' + passwordTarget.value.id, {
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
