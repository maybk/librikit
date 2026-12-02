import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vite-plus/test'
import RuleTester from '@/components/presets/RuleTester.vue'
import type { PresetItem, RuleMatchHit } from '@/types/preset'

function makeRule(pattern: string): PresetItem {
  return {
    schema: 'librikit/preset',
    version: 1,
    kind: 'rule',
    id: 'user:rule-1',
    name: 'Test Rule',
    builtin: false,
    enabled: true,
    order: 1,
    level: 'chapter',
    syntax: 'regex',
    pattern,
    example: '第一章 启程',
  }
}

describe('RuleTester', () => {
  it('discards out-of-order async rule test responses', async () => {
    vi.useFakeTimers()
    try {
      let resolveFirst!: (hits: RuleMatchHit[]) => void
      const firstPromise = new Promise<RuleMatchHit[]>((resolve) => {
        resolveFirst = resolve
      })
      const secondHits: RuleMatchHit[] = [
        { line: 0, raw: '第二章 归来', display: '第二章 归来', ordinal: 2 },
      ]

      const runTest = vi.fn((item: PresetItem) => {
        if (item.pattern === '^第.+章') return firstPromise
        return Promise.resolve(secondHits)
      })

      const wrapper = mount(RuleTester, {
        props: {
          item: makeRule('^第.+章'),
          runTest,
        },
      })

      vi.advanceTimersByTime(250)
      await flushPromises()
      expect(runTest).toHaveBeenCalledTimes(1)

      await wrapper.setProps({ item: makeRule('^第二章') })
      vi.advanceTimersByTime(250)
      await flushPromises()
      expect(runTest).toHaveBeenCalledTimes(2)
      expect(wrapper.text()).toContain('第二章 归来')

      // 迟到的旧请求返回时不得覆盖最新匹配结果。
      resolveFirst([{ line: 0, raw: '第一章 启程', display: '第一章 启程', ordinal: 1 }])
      await flushPromises()
      expect(wrapper.text()).toContain('第二章 归来')
      expect(wrapper.text()).not.toContain('第一章 启程')

      wrapper.unmount()
    } finally {
      vi.useRealTimers()
    }
  })
})
