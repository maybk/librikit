import type { Component } from 'vue'
import type { RouteRecordRaw } from 'vue-router'
import {
  BookOpenText,
  Combine,
  Info,
  Layers,
  ListChecks,
  Palette,
  Settings,
  SlidersHorizontal,
} from '@lucide/vue'
import WorkbenchHubView from '@/views/WorkbenchHubView.vue'
import WorkbenchSessionView from '@/views/WorkbenchSessionView.vue'

declare module 'vue-router' {
  interface RouteMeta {
    /** 根布局类型；独立更新窗口使用无侧栏的 `updater` 布局。 */
    layout?: 'workbench' | 'updater'
    /** 窗口标题词条。 */
    titleKey?: string
    /** 归属的一级导航项，用于嵌套或子路由保持侧栏激活态。 */
    navKey?: NavKey
    /** 设置分区下的页面，用于保持侧栏设置入口激活态与顶栏层级标题。 */
    settings?: boolean
  }
}

export type NavKey = 'workbench' | 'merge' | 'batch' | 'presets' | 'tasks' | 'settings'
export type SettingsTabKey = 'general' | 'appearance' | 'about'
export type PresetTabKey = 'rules' | 'cleansets' | 'naming' | 'recipes'
export type NavBadgeKey = 'runningTasks'
export type NavGroupKey = 'primary' | 'tools' | 'manage' | 'footer'

export interface NavItemConfig {
  key: NavKey
  labelKey: string
  icon: Component
  group: NavGroupKey
  badge?: NavBadgeKey
  shortcutHint?: string
}

export interface SettingsNavItemConfig {
  key: SettingsTabKey
  labelKey: string
  icon: Component
}

/** 主导航顺序：置顶工作台 / 工具（合并 · 批量）/ 管理（预设 · 任务）/ 底部设置。 */
export const NAV_ITEMS: readonly NavItemConfig[] = [
  {
    key: 'workbench',
    labelKey: 'nav.workbench',
    icon: BookOpenText,
    group: 'primary',
    shortcutHint: '1',
  },
  { key: 'merge', labelKey: 'nav.merge', icon: Combine, group: 'tools', shortcutHint: '2' },
  { key: 'batch', labelKey: 'nav.batch', icon: Layers, group: 'tools', shortcutHint: '3' },
  {
    key: 'presets',
    labelKey: 'nav.presets',
    icon: SlidersHorizontal,
    group: 'manage',
    shortcutHint: '4',
  },
  {
    key: 'tasks',
    labelKey: 'nav.tasks',
    icon: ListChecks,
    group: 'manage',
    badge: 'runningTasks',
    shortcutHint: '5',
  },
  { key: 'settings', labelKey: 'nav.settings', icon: Settings, group: 'footer', shortcutHint: ',' },
]

export const SETTINGS_NAV_ITEMS: readonly SettingsNavItemConfig[] = [
  { key: 'general', labelKey: 'nav.tabs.general', icon: SlidersHorizontal },
  { key: 'appearance', labelKey: 'nav.tabs.appearance', icon: Palette },
  { key: 'about', labelKey: 'nav.tabs.about', icon: Info },
]

export function isNavKey(value: unknown): value is NavKey {
  return NAV_ITEMS.some((item) => item.key === value)
}

/** 设置子页路由名，例如 `settings-general`。 */
export function settingsRouteName(tab: SettingsTabKey): string {
  return `settings-${tab}`
}

const SETTINGS_VIEWS: Record<SettingsTabKey, () => Promise<Component>> = {
  general: () => import('@/views/settings/GeneralView.vue'),
  appearance: () => import('@/views/settings/AppearanceView.vue'),
  about: () => import('@/views/settings/AboutView.vue'),
}

export const APP_ROUTES: RouteRecordRaw[] = [
  { path: '/', redirect: { name: 'workbench' } },
  {
    path: '/workbench',
    name: 'workbench',
    component: WorkbenchHubView,
    meta: { titleKey: 'nav.workbench', navKey: 'workbench' },
  },
  {
    path: '/workbench/book/:bookId',
    name: 'workbench-book',
    component: WorkbenchSessionView,
    meta: { titleKey: 'nav.workbench', navKey: 'workbench' },
  },
  {
    path: '/workbench/session',
    redirect: { name: 'workbench' },
  },
  {
    path: '/merge',
    name: 'merge',
    component: () => import('@/views/MergeView.vue'),
    meta: { titleKey: 'nav.merge' },
  },
  {
    path: '/batch',
    name: 'batch',
    component: () => import('@/views/BatchView.vue'),
    meta: { titleKey: 'nav.batch' },
  },
  {
    path: '/presets/:tab(rules|cleansets|naming|recipes)?',
    name: 'presets',
    component: () => import('@/views/PresetsView.vue'),
    meta: { titleKey: 'nav.presets' },
  },
  {
    path: '/tasks',
    name: 'tasks',
    component: () => import('@/views/TasksView.vue'),
    meta: { titleKey: 'nav.tasks' },
  },
  {
    path: '/settings',
    component: () => import('@/views/SettingsView.vue'),
    meta: { settings: true },
    children: [
      { path: '', name: 'settings', redirect: { name: settingsRouteName('general') } },
      ...SETTINGS_NAV_ITEMS.map((item): RouteRecordRaw => ({
        path: item.key,
        name: settingsRouteName(item.key),
        component: SETTINGS_VIEWS[item.key],
        meta: { titleKey: item.labelKey },
      })),
    ],
  },
  {
    path: '/updater',
    name: 'updater',
    component: () => import('@/views/UpdaterView.vue'),
    meta: { layout: 'updater', titleKey: 'settings.updater.windowTitle' },
  },
  { path: '/:pathMatch(.*)*', redirect: { name: 'workbench' } },
]
