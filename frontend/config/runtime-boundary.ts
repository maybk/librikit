import type { Plugin } from 'vite-plus'
import type { ClientMode } from './client-mode.ts'

const clean = (id: string) => id.split('?')[0]!.replaceAll('\\', '/')

export function runtimeBoundaryViolation(
  mode: ClientMode,
  frontendRoot: string,
  id: string,
): string | undefined {
  const file = clean(id).toLowerCase()
  const root = clean(frontendRoot).replace(/\/$/, '').toLowerCase()
  const inside = (path: string) => file.startsWith(root + path)
  if (mode === 'wails' && inside('/src/api/preview/')) {
    return '桌面构建禁止加载预览实现或模拟数据: ' + file
  }
  if (
    mode === 'preview' &&
    (inside('/src/api/wails/') || inside('/bindings/') || file.includes('/@wailsio/runtime/'))
  ) {
    return '浏览器预览禁止加载 Wails 实现、运行库或生成绑定: ' + file
  }
}

export function runtimeBoundary(mode: ClientMode, frontendRoot: string): Plugin {
  const check = (id: string) => runtimeBoundaryViolation(mode, frontendRoot, id)
  return {
    name: 'librikit-runtime-boundary',
    enforce: 'pre',
    transform(_code, id) {
      const violation = check(id)
      if (violation) this.error(violation)
    },
    generateBundle() {
      for (const id of this.getModuleIds()) {
        const violation = check(id)
        if (violation) this.error(violation)
      }
    },
  }
}
