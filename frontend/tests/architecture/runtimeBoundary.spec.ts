import { describe, expect, it } from 'vite-plus/test'
import { build } from 'vite-plus'
import { runtimeBoundary, runtimeBoundaryViolation } from '../../config/runtime-boundary'

const root = '/audit/frontend'

describe('runtime dependency boundary', () => {
  it('rejects preview data in desktop builds and native dependencies in browser builds', () => {
    expect(
      runtimeBoundaryViolation('wails', root, root + '/src/api/preview/fixtures/workspace.ts'),
    ).toContain('禁止')
    for (const file of [
      root + '/src/api/wails/window.ts',
      root + '/bindings/librikit/internal/api/systemapi.ts',
      '/node_modules/@wailsio/runtime/dist/index.js',
    ]) {
      expect(runtimeBoundaryViolation('preview', root, file)).toContain('禁止')
    }
    expect(
      runtimeBoundaryViolation('wails', root, root + '/src/api/wails/engine.ts'),
    ).toBeUndefined()
    expect(
      runtimeBoundaryViolation('preview', root, root + '/src/api/preview/engine.ts'),
    ).toBeUndefined()
    expect(runtimeBoundaryViolation('preview', root, root + '/src/types/engine.ts')).toBeUndefined()
    expect(
      runtimeBoundaryViolation('wails', 'C:\\app', 'C:\\app\\src\\api\\preview\\fixtures.ts?x'),
    ).toContain('禁止')
  })

  it('fails the actual build even if the forbidden fixture export is unused', async () => {
    const fixture = root + '/src/api/preview/fixtures.ts'
    await expect(
      build({
        configFile: false,
        logLevel: 'silent',
        plugins: [
          runtimeBoundary('wails', root),
          {
            name: 'audit-input',
            resolveId: (id) => (id === fixture ? id : undefined),
            load: (id) => (id === fixture ? 'export const fixture = 1' : undefined),
          },
        ],
        build: { write: false, rollupOptions: { input: fixture } },
      }),
    ).rejects.toThrow('桌面构建禁止加载预览实现或模拟数据')
  })
})
