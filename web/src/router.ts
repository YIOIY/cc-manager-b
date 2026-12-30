import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import {
  LayoutDashboard,
  UsersRound,
  Network,
  ListChecks,
  ChartNoAxesCombined,
  ChartPie,
  SlidersHorizontal,
  ShieldCheck,
  UserCog,
  Settings,
  MessagesSquare,
  Handshake,
  UserPlus,
} from 'lucide-vue-next'
import type { Component } from 'vue'
import type { Permission } from './types/api'
import { can, sessionReady, signedIn } from './composables/useSession'
import { session } from './api'
import { t } from './i18n'

declare module 'vue-router' {
  interface RouteMeta {
    /** vue-i18n key under nav.* */
    titleKey: string
    icon?: Component
    eyebrow?: string
    /** key into listConfigs for generic list pages */
    list?: string
    nav?: boolean
    /** permission needed to see the page; pages without it are always visible */
    permission?: Permission
    /** when set, only these user kinds may open the page */
    kinds?: Array<'platform' | 'agent' | 'subaccount'>
  }
}

export const routes: RouteRecordRaw[] = [
  {
    path: '/',
    name: 'dashboard',
    component: () => import('./views/DashboardView.vue'),
    meta: {
      titleKey: 'nav.dashboard',
      icon: LayoutDashboard,
      eyebrow: 'WORKSPACE',
      nav: true,
      permission: 'dashboard.view',
    },
  },
  {
    path: '/accounts',
    name: 'accounts',
    component: () => import('./views/ListView.vue'),
    meta: {
      titleKey: 'nav.accounts',
      icon: UsersRound,
      eyebrow: 'ACCOUNT INVENTORY',
      list: 'accounts',
      nav: true,
      permission: 'accounts.view',
    },
  },
  {
    path: '/proxies',
    name: 'proxies',
    component: () => import('./views/ListView.vue'),
    meta: {
      titleKey: 'nav.proxies',
      icon: Network,
      eyebrow: 'PROXY POOL',
      list: 'proxies',
      nav: true,
      permission: 'proxies.view',
    },
  },
  {
    path: '/channel-usage',
    name: 'channelUsage',
    component: () => import('./views/ChannelUsageView.vue'),
    meta: {
      titleKey: 'nav.channelUsage',
      icon: ChartPie,
      eyebrow: 'CHANNEL USAGE',
      nav: true,
      permission: 'channel_usage.view',
    },
  },
  {
    path: '/jobs',
    name: 'jobs',
    component: () => import('./views/ListView.vue'),
    meta: {
      titleKey: 'nav.jobs',
      icon: ListChecks,
      eyebrow: 'WORKSPACE',
      list: 'jobs',
      nav: true,
      permission: 'jobs.view',
    },
  },
  {
    path: '/platform-bills',
    name: 'platformBills',
    component: () => import('./views/PlatformBillsView.vue'),
    meta: {
      titleKey: 'nav.platformBills',
      icon: ChartNoAxesCombined,
      eyebrow: 'PLATFORM BILLING',
      nav: true,
      permission: 'bills.view',
    },
  },
  {
    path: '/connections',
    name: 'connections',
    component: () => import('./views/ListView.vue'),
    meta: {
      titleKey: 'nav.connections',
      icon: SlidersHorizontal,
      eyebrow: 'WORKSPACE',
      list: 'connections',
      nav: true,
      permission: 'connections.view',
    },
  },
  {
    path: '/audit',
    name: 'audit',
    component: () => import('./views/ListView.vue'),
    meta: {
      titleKey: 'nav.audit',
      icon: ShieldCheck,
      eyebrow: 'WORKSPACE',
      list: 'audit',
      nav: true,
      permission: 'audit.view',
    },
  },
  {
    path: '/users',
    name: 'users',
    component: () => import('./views/UsersView.vue'),
    meta: { titleKey: 'nav.users', icon: UserCog, eyebrow: 'ACCESS CONTROL', nav: true, permission: 'users.view' },
  },
  {
    path: '/agents',
    name: 'agents',
    component: () => import('./views/AgentsView.vue'),
    meta: {
      titleKey: 'nav.agents',
      icon: Handshake,
      eyebrow: 'ACCESS CONTROL',
      nav: true,
      permission: 'agents.view',
      kinds: ['platform'],
    },
  },
  {
    path: '/subaccounts',
    name: 'subaccounts',
    component: () => import('./views/SubaccountsView.vue'),
    meta: {
      titleKey: 'nav.subaccounts',
      icon: UserPlus,
      eyebrow: 'ACCESS CONTROL',
      nav: true,
      permission: 'subaccounts.view',
      kinds: ['agent'],
    },
  },
  {
    path: '/system-settings',
    name: 'systemSettings',
    component: () => import('./views/SystemSettingsView.vue'),
    meta: { titleKey: 'nav.systemSettings', icon: Settings, eyebrow: 'SYSTEM', nav: true, permission: 'settings.view' },
  },
  {
    // No permission: everyone can send feedback and follow their own.
    path: '/feedback',
    name: 'feedback',
    component: () => import('./views/FeedbackView.vue'),
    meta: { titleKey: 'nav.feedback', icon: MessagesSquare, eyebrow: 'USER VOICE', nav: true },
  },
  { path: '/:pathMatch(.*)*', redirect: '/' },
]

export const router = createRouter({ history: createWebHistory(), routes })

/** First page the current user may open; used when a route is forbidden. */
function routeAllowed(meta?: { permission?: Permission; kinds?: Array<'platform' | 'agent' | 'subaccount'> }): boolean {
  if (!meta) return true
  if (meta.permission && !can(meta.permission)) return false
  if (meta.kinds?.length) {
    const kind = session.value?.user?.kind || 'platform'
    if (!meta.kinds.includes(kind)) return false
  }
  return true
}

export function firstAllowedRoute(): string {
  const hit = routes.find((r) => r.meta?.nav && r.meta.permission && routeAllowed(r.meta))
  if (hit) return String(hit.name)
  // Nobody is signed in yet: keep the dashboard address so signing in opens
  // it. A signed-in user with no page permission still has the feedback page.
  return signedIn() ? 'feedback' : 'dashboard'
}

router.beforeEach(async (to) => {
  // Permissions are only known after the session check; wait for it so a
  // deep link is judged against the real user instead of an empty session.
  await sessionReady()
  if (!routeAllowed(to.meta)) {
    const fallback = firstAllowedRoute()
    return to.name === fallback ? true : { name: fallback }
  }
  return true
})

router.afterEach((to) => {
  document.title = to.meta.titleKey
    ? t('nav.documentTitle', { title: t(to.meta.titleKey) })
    : t('nav.documentTitleFallback')
})
