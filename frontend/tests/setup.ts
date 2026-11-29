import { config, enableAutoUnmount } from '@vue/test-utils'
import { createPinia, disposePinia, setActivePinia, type Pinia } from 'pinia'
import { afterEach, beforeEach } from 'vite-plus/test'

enableAutoUnmount(afterEach)

let testPinia: Pinia | undefined

beforeEach(async () => {
  // 动态导入，确保各测试文件中的 vi.mock 先于业务模块加载生效。
  const [
    { router, resetRouterSessionMemory },
    { resetPreviewSettings },
    { resetPreviewUpdateState },
    { resetPreviewWorkbench },
    { resetPreviewTasks },
    { resetPreviewPresets },
  ] = await Promise.all([
    import('@/router'),
    import('@/api/preview/settings'),
    import('@/api/preview/update'),
    import('@/api/preview/workbench'),
    import('@/api/preview/tasks'),
    import('@/api/preview/presets'),
  ])
  testPinia = createPinia()
  setActivePinia(testPinia)
  resetPreviewSettings()
  resetPreviewUpdateState()
  resetPreviewWorkbench()
  resetPreviewTasks()
  resetPreviewPresets()
  resetRouterSessionMemory()
  config.global.plugins = [router]
  await router.replace('/workbench')
})

afterEach(() => {
  if (testPinia) disposePinia(testPinia)
  testPinia = undefined
})
