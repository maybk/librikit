import { defineComponent, h, nextTick, ref } from 'vue'
import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vite-plus/test'
import { usePresetDraft } from '@/composables/usePresetDraft'
import type { PresetItem } from '@/types/preset'

function makeRule(overrides: Partial<PresetItem> = {}): PresetItem {
  return {
    schema: 'librikit/preset',
    version: 1,
    kind: 'rule',
    id: 'user:rule-1',
    name: 'Rule One',
    builtin: false,
    enabled: true,
    order: 10,
    level: 'chapter',
    syntax: 'regex',
    pattern: '^Chapter \\d+',
    updatedAt: '2026-01-01T00:00:00Z',
    ...overrides,
  }
}

describe('usePresetDraft', () => {
  it('preserves unsaved form edits when only order, enabled, or updatedAt change', async () => {
    const source = ref<PresetItem>(makeRule())
    let exposedDraft!: ReturnType<typeof usePresetDraft>

    const Harness = defineComponent({
      setup() {
        exposedDraft = usePresetDraft(() => source.value)
        return () => h('div', exposedDraft.value.name)
      },
    })

    const wrapper = mount(Harness)

    // 用户在右侧编辑器修改了名称但尚未保存。
    exposedDraft.value.name = 'Unsaved Draft Title'

    // 左侧列表发生拖拽调序与启停切换，仅更新 order/enabled/updatedAt（且嵌套对象键序变化仍视为内容未变）。
    source.value = {
      ...makeRule(),
      rules: [{ ref: 'builtin:blank-lines', enabled: true, params: { mode: 'keep', max: 1 } }],
    }
    await nextTick()
    exposedDraft.value.name = 'Unsaved Draft Title'

    source.value = {
      ...makeRule({
        order: 30,
        enabled: false,
        updatedAt: '2026-01-02T00:00:00Z',
      }),
      rules: [{ enabled: true, ref: 'builtin:blank-lines', params: { max: 1, mode: 'keep' } }],
    }
    await nextTick()

    expect(exposedDraft.value.name).toBe('Unsaved Draft Title')
    expect(exposedDraft.value.order).toBe(30)
    expect(exposedDraft.value.enabled).toBe(false)
    expect(exposedDraft.value.updatedAt).toBe('2026-01-02T00:00:00Z')

    // 切换到另一条预设时，草稿全量重建。
    source.value = makeRule({ id: 'user:rule-2', name: 'Rule Two', order: 20 })
    await nextTick()
    expect(exposedDraft.value.id).toBe('user:rule-2')
    expect(exposedDraft.value.name).toBe('Rule Two')

    wrapper.unmount()
  })
})
