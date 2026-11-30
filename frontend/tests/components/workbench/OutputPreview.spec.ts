import { nextTick } from 'vue'
import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import OutputPreview from '@/components/workbench/OutputPreview.vue'
import type { PlanPreview } from '@/types/workbench'

function makeLargePlan(fileCount: number): PlanPreview {
  const files = Array.from({ length: fileCount }, (_, idx) => ({
    index: idx + 1,
    fileName: `vol-01/${String(idx + 1).padStart(4, '0')}_chapter.txt`,
    estimatedLen: 4096,
    chapters: 1,
    firstTitle: `第${idx + 1}章 启程`,
    lastTitle: `第${idx + 1}章 启程`,
  }))
  return {
    outputRoot: '/exports',
    outputDir: '/exports/novel',
    files,
    totalBytes: fileCount * 4096,
  }
}

describe('OutputPreview', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('virtualizes large planned file lists and emits preview-file on row click', async () => {
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(640)
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(224)

    const plan = makeLargePlan(2000)
    const wrapper = mount(OutputPreview, {
      attachTo: document.body,
      props: {
        plan,
        canExecute: true,
      },
    })
    try {
      await wrapper.get('[data-testid="output-expand-files"]').trigger('click')
      await nextTick()
      await nextTick()

      const list = wrapper.get('[data-testid="output-planned-file-list"]')
      expect(list.text()).toContain('/exports/novel')

      const renderedRows = wrapper.findAll('[data-testid^="output-planned-row-"]')
      expect(renderedRows.length).toBeGreaterThan(0)
      expect(renderedRows.length).toBeLessThan(60)

      await wrapper.get('[data-testid="output-preview-btn-1"]').trigger('click')
      expect(wrapper.emitted('preview-file')).toEqual([[{ fileIndex: 1, isToc: false }]])
    } finally {
      wrapper.unmount()
    }
  })
})
