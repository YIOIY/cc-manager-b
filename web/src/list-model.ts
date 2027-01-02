export interface Choice {
  /** i18n message key */
  label: string
  value: string
}
export interface FilterField {
  key: string
  /** i18n message key */
  label: string
  field: string
  type: 'select' | 'text' | 'date' | 'number'
  operator?: 'min' | 'max'
  options?: Choice[]
  /** Only shown to admins (e.g. owner on the accounts list). */
  adminOnly?: boolean
}
export interface Column {
  field: string
  /** i18n message key */
  label: string
  width?: number
  minWidth?: number
  format?: 'date' | 'boolean' | 'status' | 'plan' | 'money' | 'usd'
}
export interface ListConfig {
  /** i18n key under list.configs.{listKey}.name */
  name: string
  endpoint: string
  /** paginate and filter on the server; filter keys map 1:1 to query params */
  serverPaged?: boolean
  /** accounts list: status tabs; 全部 includes every row (including abnormal) */
  statusTabs?: boolean
  search: string[]
  /** i18n key under list.configs.{listKey}.placeholder (may be empty) */
  placeholder: string
  filters: FilterField[]
  columns: Column[]
}
const choices = (values: string[]): Choice[] => values.map((value) => ({ label: value, value }))
const enabled: FilterField = {
  key: 'enabled',
  label: 'list.enabledFilter.label',
  field: 'enabled',
  type: 'select',
  options: [
    { label: 'list.enabledFilter.true', value: 'true' },
    { label: 'list.enabledFilter.false', value: 'false' },
  ],
}
const created: FilterField[] = [
  { key: 'created_from', label: 'list.created.from', field: 'created_at', type: 'date', operator: 'min' },
  { key: 'created_to', label: 'list.created.to', field: 'created_at', type: 'date', operator: 'max' },
]
/** Optional friendly labels for known model_name values; live options come from GET /platform-connections/{id}/models. */
export const planAliases: Choice[] = [
  { label: 'list.plans.ccMax20x', value: 'claude/cc-max-20x' },
  { label: 'list.plans.ccMax5x', value: 'claude/cc-max-5x' },
  { label: 'list.plans.ccUltra', value: 'claude/cc-ultra' },
  { label: 'list.plans.ccMax', value: 'claude/cc-max' },
  { label: 'list.plans.ccPro', value: 'claude/cc-Pro' },
  { label: 'list.plans.ccPro', value: 'claude/cc-pro' },
  { label: 'list.plans.ccTeamPremium', value: 'claude/cc-Team Premium' },
  { label: 'list.plans.ccTeamPremium', value: 'claude/cc-team-premium' },
  { label: 'list.plans.ccTeamStandard', value: 'claude/cc-Team Standard' },
  { label: 'list.plans.ccTeamStandard', value: 'claude/cc-team-standard' },
  { label: 'list.plans.ccEnterprise', value: 'claude/cc-enterprise' },
]
/** Retired Claude SKUs mapped onto the current catalog names when those exist. */
const planRenameAliases: Record<string, string> = {
  'claude/cc-max-5x': 'claude/cc-max',
  'claude/cc-max-20x': 'claude/cc-ultra',
}
/** Compare catalog ids ignoring case and space/hyphen/underscore spelling. */
export function planMatchKey(plan: string): string {
  return plan
    .trim()
    .toLowerCase()
    .replace(/[\s_]+/g, '-')
}
export function findPlanAlias(plan: string): Choice | undefined {
  const key = planMatchKey(plan)
  return planAliases.find((p) => p.value === plan || planMatchKey(p.value) === key)
}
/** Pick the live catalog value for a stored/OAuth plan, or '' when none match. */
export function matchCatalogPlan(plan: string, catalog: { value: string }[]): string {
  const current = plan.trim()
  if (!current) return ''
  const exact = catalog.find((p) => p.value === current)
  if (exact) return exact.value
  const key = planMatchKey(current)
  const normalized = catalog.find((p) => planMatchKey(p.value) === key)
  if (normalized) return normalized.value
  const renamed = planRenameAliases[key]
  if (!renamed) return ''
  return catalog.find((p) => planMatchKey(p.value) === planMatchKey(renamed))?.value || ''
}
/** @deprecated Prefer planAliases + upstream models; kept for tests that still import `plans`. */
export const plans = planAliases
/** Job state value → i18n key (list.jobState.*) */
export const states: Record<string, string> = {
  queued: 'list.jobState.queued',
  running: 'list.jobState.running',
  succeeded: 'list.jobState.succeeded',
  failed: 'list.jobState.failed',
  unknown: 'list.jobState.unknown',
}
const platformStatusValues = [
  'online',
  'using',
  'ready',
  'offline',
  'ban',
  'banned',
  'init',
  'bound',
  'cooking',
  'cooking_failed',
  'login_failed',
  're_login',
  're_login_failed',
  'pending_activation',
  'bound_failed',
  'sync_failed',
  'wait_check',
  'check_fail',
  'fault',
  'suspended',
  'arrearage',
] as const
const platformStatusOptions: Choice[] = platformStatusValues.map((value) => ({
  value,
  label: `list.platformStatus.${value}`,
}))
const ownerFilter: FilterField = {
  key: 'owner_user_id',
  label: 'list.filters.owner',
  field: 'created_by_user_id',
  type: 'select',
  adminOnly: true,
  options: [],
}
export const listConfigs: Record<string, ListConfig> = {
  accounts: {
    name: 'list.configs.accounts.name',
    endpoint: '/accounts',
    serverPaged: true,
    statusTabs: true,
    search: [
      'account',
      'id',
      'plan',
      'register_location',
      'proxy_id',
      'platform_account_id',
      'platform_alias',
      'platform_status',
    ],
    placeholder: 'list.configs.accounts.placeholder',
    filters: [
      ownerFilter,
      {
        key: 'vendor',
        label: 'list.filters.vendor',
        field: 'vendor',
        type: 'select',
        options: [
          { label: 'list.filters.vendorClaude', value: 'claude' },
          { label: 'list.filters.vendorAgy', value: 'agy' },
          { label: 'list.filters.vendorCopilot', value: 'copilot' },
        ],
      },
      {
        key: 'onboarding_state',
        label: 'list.filters.onboardingState',
        field: 'onboarding_state',
        type: 'select',
        options: [
          { label: 'list.onboardingState.pending', value: 'pending' },
          { label: 'list.onboardingState.submitting', value: 'submitting' },
          { label: 'list.onboardingState.linked', value: 'linked' },
          { label: 'list.onboardingState.failed', value: 'failed' },
          { label: 'list.onboardingState.unknown', value: 'unknown' },
        ],
      },
      { key: 'plan', label: 'list.filters.plan', field: 'plan', type: 'text' },
      {
        key: 'five_hour_min',
        label: 'list.filters.fiveHour',
        field: 'five_hour_min',
        type: 'select',
        options: [
          { label: 'list.filters.fiveHour80', value: '80' },
          { label: 'list.filters.fiveHour95', value: '95' },
        ],
      },
      {
        key: 'archived',
        label: 'list.filters.archived',
        field: 'archived',
        type: 'select',
        options: [
          { label: 'list.filters.inStock', value: 'false' },
          { label: 'list.cell.archived.true', value: 'true' },
        ],
      },
      {
        key: 'proxy',
        label: 'list.filters.proxy',
        field: 'proxy_id',
        type: 'select',
        options: [
          { label: 'list.filters.proxyPresent', value: 'present' },
          { label: 'list.filters.proxyAbsent', value: 'absent' },
        ],
      },
      {
        key: 'platform_status',
        label: 'list.filters.platformStatus',
        field: 'platform_status',
        type: 'select',
        options: platformStatusOptions,
      },
      { key: 'end_from', label: 'list.filters.planEndFrom', field: 'plan_end_time', type: 'date', operator: 'min' },
      { key: 'end_to', label: 'list.filters.planEndTo', field: 'plan_end_time', type: 'date', operator: 'max' },
      ...created,
    ],
    columns: [
      { field: 'plan', label: 'list.columns.plan', minWidth: 135, format: 'plan' },
      { field: 'register_location', label: 'list.columns.registerLocation', width: 100 },
      { field: 'platform_account_id', label: 'list.columns.platformAccountId', minWidth: 135 },
      { field: 'platform_alias', label: 'list.columns.platformAlias', minWidth: 145 },
      { field: 'platform_status', label: 'list.columns.platformStatus', width: 110, format: 'status' },
      { field: 'platform_requests', label: 'list.columns.todayRequests', width: 100 },
      { field: 'platform_prompt_tokens', label: 'list.columns.promptTokens', minWidth: 115 },
      { field: 'platform_completion_tokens', label: 'list.columns.completionTokens', minWidth: 115 },
      { field: 'platform_success_rate_percent', label: 'list.columns.successRate', width: 95 },
      { field: 'platform_cost_usd', label: 'list.columns.platformCostUsd', minWidth: 130, format: 'usd' },
      { field: 'platform_observed_at', label: 'list.columns.lastObserved', minWidth: 170, format: 'date' },
      { field: 'plan_end_time', label: 'list.columns.planEnd', width: 120 },
      { field: 'proxy_id', label: 'list.columns.proxyBinding', minWidth: 130 },
      { field: 'archived', label: 'list.columns.stockStatus', width: 110, format: 'status' },
    ],
  },
  proxies: {
    name: 'list.configs.proxies.name',
    endpoint: '/proxies',
    search: ['name', 'id', 'host', 'port', 'scheme'],
    placeholder: 'list.configs.proxies.placeholder',
    filters: [
      ownerFilter,
      {
        key: 'scheme',
        label: 'list.filters.scheme',
        field: 'scheme',
        type: 'select',
        options: choices(['http', 'https', 'socks5', 'socks5h']),
      },
      enabled,
      { key: 'host', label: 'list.filters.hostContains', field: 'host', type: 'text' },
      { key: 'port', label: 'list.filters.port', field: 'port', type: 'number' },
    ],
    columns: [
      { field: 'scheme', label: 'list.columns.scheme', width: 110 },
      { field: 'host', label: 'list.columns.host', minWidth: 160 },
      { field: 'port', label: 'list.columns.port', width: 85 },
      { field: 'enabled', label: 'list.columns.enabled', width: 110, format: 'status' },
    ],
  },
  jobs: {
    name: 'list.configs.jobs.name',
    endpoint: '/jobs',
    serverPaged: true,
    search: ['id', 'account_id', 'kind', 'state'],
    placeholder: 'list.configs.jobs.placeholder',
    filters: [
      ownerFilter,
      {
        key: 'state',
        label: 'list.filters.state',
        field: 'state',
        type: 'select',
        options: Object.entries(states).map(([value, label]) => ({ value, label })),
      },
      {
        key: 'kind',
        label: 'list.filters.kind',
        field: 'kind',
        type: 'select',
        options: [{ label: 'list.cell.kindAccountSubmit', value: 'account.submit' }],
      },
      { key: 'account_id', label: 'list.filters.accountIdContains', field: 'account_id', type: 'text' },
      ...created,
    ],
    columns: [
      { field: 'kind', label: 'list.columns.kind', minWidth: 120 },
      { field: 'account_id', label: 'list.columns.accountId', minWidth: 180 },
      { field: 'state', label: 'list.columns.jobState', width: 120, format: 'status' },
      { field: 'created_at', label: 'list.columns.createdAt', minWidth: 165, format: 'date' },
      { field: 'updated_at', label: 'list.columns.updatedAt', minWidth: 165, format: 'date' },
    ],
  },
  platformBills: {
    name: 'list.configs.platformBills.name',
    endpoint: '/platform-usage/bills/summary',
    search: [],
    placeholder: '',
    filters: [],
    columns: [],
  },
  connections: {
    name: 'list.configs.connections.name',
    endpoint: '/platform-connections',
    search: ['id', 'name', 'base_url', 'timezone'],
    placeholder: 'list.configs.connections.placeholder',
    filters: [
      enabled,
      {
        key: 'token',
        label: 'list.filters.tokenConfig',
        field: 'token_configured',
        type: 'select',
        options: [
          { label: 'common.configured', value: 'true' },
          { label: 'common.notConfigured', value: 'false' },
        ],
      },
      { key: 'timezone', label: 'list.filters.timezoneContains', field: 'timezone', type: 'text' },
    ],
    columns: [
      { field: 'base_url', label: 'list.columns.baseUrl', minWidth: 240 },
      { field: 'timezone', label: 'list.columns.timezone', minWidth: 135 },
      { field: 'enabled', label: 'list.columns.enabled', width: 105, format: 'status' },
      { field: 'token_configured', label: 'list.columns.token', width: 105, format: 'boolean' },
    ],
  },
  audit: {
    name: 'list.configs.audit.name',
    endpoint: '/audit-events',
    serverPaged: true,
    search: ['id', 'action', 'resource_type', 'resource_id'],
    placeholder: 'list.configs.audit.placeholder',
    filters: [
      ownerFilter,
      { key: 'action', label: 'list.filters.actionContains', field: 'action', type: 'text' },
      { key: 'resource_type', label: 'list.filters.resourceTypeContains', field: 'resource_type', type: 'text' },
      { key: 'resource_id', label: 'list.filters.resourceIdContains', field: 'resource_id', type: 'text' },
      ...created,
    ],
    columns: [
      { field: 'action', label: 'list.columns.action', minWidth: 140 },
      { field: 'resource_type', label: 'list.columns.resourceType', minWidth: 130 },
      { field: 'resource_id', label: 'list.columns.resourceId', minWidth: 180 },
      { field: 'created_at', label: 'list.columns.occurredAt', minWidth: 165, format: 'date' },
    ],
  },
}
export type Conditions = Record<string, string | number | null | undefined>
export const hasValue = (value: unknown) => value !== '' && value !== null && value !== undefined
export function filterRows<T extends Record<string, unknown>>(
  rows: T[],
  config: ListConfig,
  query: string,
  conditions: Conditions,
): T[] {
  const words = query.trim().toLocaleLowerCase().split(/\s+/).filter(Boolean)
  return rows.filter((row) => {
    const text = config.search
      .map((key) => String(row[key] ?? ''))
      .join(' ')
      .toLocaleLowerCase()
    if (!words.every((word) => text.includes(word))) return false
    return config.filters.every((filter) => {
      const expected = conditions[filter.key]
      if (!hasValue(expected)) return true
      const actual = row[filter.field]
      if (filter.key === 'proxy') return expected === 'present' ? !!actual : !actual
      if (!hasValue(actual)) return false
      if (filter.type === 'date') {
        const day = String(actual).slice(0, 10)
        return filter.operator === 'min' ? day >= String(expected) : day <= String(expected)
      }
      if (filter.type === 'number') {
        if (!Number.isFinite(Number(actual))) return false
        return filter.operator === 'min'
          ? Number(actual) >= Number(expected)
          : filter.operator === 'max'
            ? Number(actual) <= Number(expected)
            : Number(actual) === Number(expected)
      }
      if (filter.type === 'select') return String(actual) === String(expected)
      return String(actual).toLocaleLowerCase().includes(String(expected).trim().toLocaleLowerCase())
    })
  })
}
