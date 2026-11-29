import { createMemoryHistory, createRouter, createWebHashHistory } from 'vue-router'
import { APP_ROUTES } from './routes'

export {
  isNavKey,
  NAV_ITEMS,
  SETTINGS_NAV_ITEMS,
  settingsRouteName,
  type NavBadgeKey,
  type NavGroupKey,
  type NavItemConfig,
  type NavKey,
  type PresetTabKey,
  type SettingsNavItemConfig,
  type SettingsTabKey,
} from './routes'

export const router = createRouter({
  history: typeof window !== 'undefined' ? createWebHashHistory() : createMemoryHistory(),
  routes: APP_ROUTES,
})

let lastMainRoute = '/workbench'
let lastSettingsRoute = ''

// 进入设置分区时恢复上次打开的子页。
router.beforeEach((to) => {
  if (
    to.redirectedFrom?.name === 'settings' &&
    lastSettingsRoute &&
    to.fullPath !== lastSettingsRoute
  ) {
    return { path: lastSettingsRoute, replace: true }
  }
})

router.afterEach((to) => {
  if (to.meta.layout === 'updater') return
  if (to.meta.settings) lastSettingsRoute = to.fullPath
  else lastMainRoute = to.fullPath
})

/** 退出设置分区，回到进入设置前的主页面。 */
export function backFromSettings() {
  return router.push(lastMainRoute)
}

/** 测试或工作区重置时清空路由会话记忆。 */
export function resetRouterSessionMemory() {
  lastMainRoute = '/workbench'
  lastSettingsRoute = ''
}
