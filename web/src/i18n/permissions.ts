import { getLocale, i18n } from './index'

type PermissionKeyMsg = { label?: string; hint?: string }
type PermissionModuleMsg = { label?: string; nav?: string }

type LocalePermissionMessages = {
  permissions?: {
    keys?: Record<string, PermissionKeyMsg>
    modules?: Record<string, PermissionModuleMsg>
  }
}

function localeMessages(): LocalePermissionMessages {
  const locale = getLocale()
  const messages = i18n.global.messages.value as Record<string, LocalePermissionMessages>
  return messages[locale] ?? messages['zh-CN'] ?? {}
}

/** Permission label by full key (e.g. `dashboard.view`), not dot-path i18n lookup. */
export function permissionLabel(key: string): string {
  return localeMessages().permissions?.keys?.[key]?.label ?? key
}

export function permissionHint(key: string): string {
  return localeMessages().permissions?.keys?.[key]?.hint ?? ''
}

export function permissionModuleLabel(moduleKey: string): string {
  const mod = localeMessages().permissions?.modules?.[moduleKey]
  return mod?.label ?? moduleKey
}

/** Navigation / “visible page” name for a module. */
export function permissionModuleNav(moduleKey: string): string {
  const mod = localeMessages().permissions?.modules?.[moduleKey]
  const nav = mod?.nav?.trim()
  return nav || mod?.label || moduleKey
}
