import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import NoticeToast from '@/components/common/NoticeToast.vue'
import { useNoticeStore } from '@/stores/useNoticeStore'

describe('NoticeToast', () => {
  afterEach(() => {
    vi.useRealTimers()
    useNoticeStore().dismiss()
  })

  it('stacks up to 3 notices, filters generic titles, and sets per-item live roles', async () => {
    const store = useNoticeStore()
    const wrapper = mount(NoticeToast)

    store.showInfo('First')
    store.showSuccess('Second')
    store.showWarn('Third', 'Custom Warning')
    store.showError('Fourth', 'Connection Lost')
    await wrapper.vm.$nextTick()

    expect(wrapper.attributes('aria-live')).toBeUndefined()

    const items = wrapper.findAll('[data-testid="notice-toast-item"]')
    expect(items).toHaveLength(3)

    expect(items[0]?.find('[data-testid="notice-toast-title"]').text()).toBe('Connection Lost')
    expect(items[0]?.text()).toContain('Fourth')
    expect(items[0]?.attributes('role')).toBe('alert')
    expect(items[0]?.attributes('aria-atomic')).toBe('true')

    expect(items[1]?.find('[data-testid="notice-toast-title"]').text()).toBe('Custom Warning')
    expect(items[1]?.text()).toContain('Third')
    expect(items[1]?.attributes('role')).toBe('status')
    expect(items[1]?.attributes('aria-atomic')).toBe('true')

    expect(items[2]?.text()).toContain('Second')
    expect(items[2]?.find('[data-testid="notice-toast-title"]').exists()).toBe(false)
    expect(items[2]?.attributes('role')).toBe('status')
    expect(items[2]?.attributes('aria-atomic')).toBe('true')
    wrapper.unmount()
  })

  it('keeps action toasts for 7s, pauses countdown on hover, and evicts non-action notices first', async () => {
    vi.useFakeTimers()
    const store = useNoticeStore()
    const wrapper = mount(NoticeToast)
    const onUndo = vi.fn()

    store.showSuccess('Rule deleted', { actionLabel: '撤销', onAction: onUndo })
    store.showInfo('Info A')
    store.showInfo('Info B')
    store.showInfo('Info C')
    await wrapper.vm.$nextTick()

    // Action toast is protected while ordinary notices are evicted first
    expect(store.notices).toHaveLength(3)
    expect(store.notices.some((n) => n.actionLabel === '撤销')).toBe(true)

    const items = wrapper.findAll('[data-testid="notice-toast-item"]')
    const undoItem = items.find((item) => item.text().includes('Rule deleted'))!
    await undoItem.trigger('mouseenter')
    vi.advanceTimersByTime(10_000)
    await wrapper.vm.$nextTick()
    expect(store.notices.some((n) => n.actionLabel === '撤销')).toBe(true)

    await undoItem.trigger('mouseleave')
    vi.advanceTimersByTime(6_900)
    expect(store.notices.some((n) => n.actionLabel === '撤销')).toBe(true)

    vi.advanceTimersByTime(200)
    expect(store.notices.some((n) => n.actionLabel === '撤销')).toBe(false)
    wrapper.unmount()
  })

  it('tracks hover and focus pause reasons independently and extends timer when onAction returns false', async () => {
    vi.useFakeTimers()
    const store = useNoticeStore()
    const wrapper = mount(NoticeToast)
    let busy = true
    const onUndo = vi.fn(() => (busy ? false : undefined))

    store.showSuccess('Rule deleted', { actionLabel: '撤销', onAction: onUndo, duration: 2500 })
    await wrapper.vm.$nextTick()

    const item = wrapper.get('[data-testid="notice-toast-item"]')
    const actionBtn = wrapper.get('[data-testid="notice-action-btn"]')

    // Hover + focus together: mouseleave alone must keep timer paused while focus stays inside
    await item.trigger('mouseenter')
    await item.trigger('focusin')
    await item.trigger('mouseleave')
    vi.advanceTimersByTime(5_000)
    expect(store.notices).toHaveLength(1)

    // Focus moving within the same toast keeps it paused
    const closeBtn = item.findAll('button')[1]!
    await item.trigger('focusout', { relatedTarget: closeBtn.element })
    vi.advanceTimersByTime(5_000)
    expect(store.notices).toHaveLength(1)

    // Focus leaving the toast resumes timer; clicking while busy (returns false) extends timer >= 2s
    await item.trigger('focusout', { relatedTarget: null })
    vi.advanceTimersByTime(2_200)
    await actionBtn.trigger('click')
    expect(onUndo).toHaveBeenCalledTimes(1)
    expect(store.notices).toHaveLength(1)

    vi.advanceTimersByTime(1_500)
    expect(store.notices).toHaveLength(1)

    // Retry when not busy succeeds and dismisses
    busy = false
    await actionBtn.trigger('click')
    expect(onUndo).toHaveBeenCalledTimes(2)
    expect(store.notices).toHaveLength(0)
    wrapper.unmount()
  })

  it('preserves structured backend error titles in showError unless overridden', async () => {
    const store = useNoticeStore()
    const wrapper = mount(NoticeToast)

    store.showError({
      code: 'busy',
      title: '正在处理上一个操作',
      hint: '上一个操作尚未完成，请稍候再试。',
    })
    store.showError(
      {
        code: 'busy',
        title: '正在处理上一个操作',
        hint: '上一个操作尚未完成，请稍候再试。',
      },
      '操作被拦截',
    )
    store.showError({
      code: 'unknown',
      message: '仅含说明的错误',
    })
    await wrapper.vm.$nextTick()

    const items = wrapper.findAll('[data-testid="notice-toast-item"]')
    expect(items).toHaveLength(3)
    expect(items[0]?.find('[data-testid="notice-toast-title"]').exists()).toBe(false)
    expect(items[0]?.text()).toContain('仅含说明的错误')
    expect(items[1]?.find('[data-testid="notice-toast-title"]').text()).toBe('操作被拦截')
    expect(items[2]?.find('[data-testid="notice-toast-title"]').text()).toBe('正在处理上一个操作')
    expect(items[2]?.text()).toContain('上一个操作尚未完成，请稍候再试。')
    wrapper.unmount()
  })

  it('replaces earlier notices sharing the same replaceKey across tones and messages', async () => {
    vi.useFakeTimers()
    const store = useNoticeStore()
    const wrapper = mount(NoticeToast)

    store.showWarn('登录时启动设置未能写入系统', {
      title: '写入失败',
      replaceKey: 'setting:launchAtLogin',
    })
    const originalId = store.notices[0]?.id
    store.showSuccess('其他通知')
    await wrapper.vm.$nextTick()
    expect(store.notices).toHaveLength(2)

    vi.advanceTimersByTime(1500)
    store.showSuccess('已开启登录时启动', { replaceKey: 'setting:launchAtLogin' })
    await wrapper.vm.$nextTick()

    expect(store.notices).toHaveLength(2)
    expect(store.notices[0]?.id).toBe(originalId)
    expect(store.notices[0]?.tone).toBe('success')
    expect(store.notices[0]?.message).toBe('已开启登录时启动')
    expect(store.notices.some((item) => item.tone === 'warn')).toBe(false)

    // Timer was reset for the replaced slot
    vi.advanceTimersByTime(2000)
    expect(store.notices.some((item) => item.message === '已开启登录时启动')).toBe(true)
    vi.advanceTimersByTime(1000)
    expect(store.notices.some((item) => item.message === '已开启登录时启动')).toBe(false)
    wrapper.unmount()
  })
})
