import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { Inbox } from '@lucide/vue'
import { defineComponent, h, nextTick, ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import AppInput from '@/components/base/AppInput.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import AppDialog from '@/components/common/AppDialog.vue'
import CollapseSection from '@/components/common/CollapseSection.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import DataPanel from '@/components/common/DataPanel.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import FacetedFilter from '@/components/common/FacetedFilter.vue'
import FieldGroup from '@/components/common/FieldGroup.vue'
import NavItem from '@/components/common/NavItem.vue'
import NoticeToast from '@/components/common/NoticeToast.vue'
import SearchField from '@/components/common/SearchField.vue'
import SelectField from '@/components/common/SelectField.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import { setAppLanguage } from '@/lib/i18n'
import { useNoticeStore } from '@/stores/useNoticeStore'

afterEach(() => {
  setAppLanguage('zh-CN')
  useNoticeStore().dismiss()
  vi.useRealTimers()
})

describe('common composite components', () => {
  it('AppDialog hides close button and blocks Escape dismissal while busy', async () => {
    const Host = defineComponent({
      components: { AppDialog },
      setup() {
        const open = ref(true)
        const busy = ref(true)
        return { open, busy }
      },
      template: `
        <AppDialog v-model:open="open" :busy="busy" title="Saving Proxy" portal-disabled>
          <p>Body content</p>
        </AppDialog>
      `,
    })
    const wrapper = mount(Host, { attachTo: document.body })
    await flushPromises()

    expect(wrapper.find('button[aria-label="关闭"]').exists()).toBe(false)
    const dialogEl = wrapper.get('[role="dialog"]')
    await dialogEl.trigger('keydown', { key: 'Escape' })
    await flushPromises()
    expect(wrapper.vm.open).toBe(true)

    wrapper.vm.busy = false
    await flushPromises()
    const closeBtn = wrapper.get('button[aria-label="关闭"]')
    await closeBtn.trigger('click')
    await flushPromises()
    expect(wrapper.vm.open).toBe(false)
    wrapper.unmount()
  })

  it('AppDialog forwards placement/height, resets scroll on scrollResetKey change, and CollapseSection toggles cleanly', async () => {
    const activeTab = ref('presets')
    const sectionOpen = ref(false)
    const Host = defineComponent({
      components: { AppDialog, CollapseSection },
      setup() {
        const open = ref(true)
        return { open, activeTab, sectionOpen }
      },
      template: `
        <AppDialog
          v-model:open="open"
          title="Studio"
          size="xl"
          height="fixed"
          placement="top"
          :scroll-reset-key="activeTab"
          portal-disabled
        >
          <CollapseSection :open="sectionOpen" data-testid="collapsible-root">
            <p data-testid="collapsible-body">Expanded section</p>
          </CollapseSection>
        </AppDialog>
      `,
    })
    const wrapper = mount(Host, { attachTo: document.body })
    await flushPromises()

    const dialogEl = wrapper.get('[data-slot="dialog-content"]')
    expect(dialogEl.attributes('data-placement')).toBe('top')
    expect(dialogEl.attributes('data-height')).toBe('fixed')
    expect(wrapper.find('[data-testid="collapsible-root"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="collapsible-body"]').exists()).toBe(false)

    sectionOpen.value = true
    await flushPromises()
    expect(wrapper.find('[data-testid="collapsible-root"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="collapsible-body"]').exists()).toBe(true)

    const scrollBody = wrapper.get('.dialog-scroll-body').element as HTMLElement
    scrollBody.scrollTop = 180
    activeTab.value = 'custom'
    await flushPromises()
    expect(scrollBody.scrollTop).toBe(0)
    wrapper.unmount()
  })

  it('ConfirmDialog renders AppAlertDialog semantics and guards confirm/cancel while busy', async () => {
    const onConfirm = vi.fn()
    const onCancel = vi.fn()
    const Host = defineComponent({
      components: { ConfirmDialog },
      setup() {
        const open = ref(true)
        const busy = ref(true)
        return { open, busy, onConfirm, onCancel }
      },
      template: `
        <ConfirmDialog
          v-model:open="open"
          :busy="busy"
          title="Delete Rule?"
          description="Cannot be undone"
          confirm-test-id="confirm-delete"
          portal-disabled
          @confirm="onConfirm"
          @cancel="onCancel"
        />
      `,
    })
    const wrapper = mount(Host, { attachTo: document.body })
    await flushPromises()

    const alertEl = wrapper.get('[role="alertdialog"]')
    expect(alertEl.text()).toContain('Delete Rule?')
    expect(alertEl.text()).toContain('Cannot be undone')

    const headerEl = alertEl.get('[data-slot="alert-dialog-header"]')
    expect(headerEl.classes()).toEqual(expect.arrayContaining(['flex', 'flex-col', 'text-left']))
    expect(headerEl.classes()).not.toContain('place-items-center')
    expect(headerEl.classes()).not.toContain('text-center')
    expect(headerEl.classes()).not.toContain('grid')

    const descriptionEl = alertEl.get('[data-slot="alert-dialog-description"]')
    expect(descriptionEl.classes()).not.toContain('text-balance')
    expect(descriptionEl.classes()).not.toContain('text-pretty')
    expect(descriptionEl.classes()).not.toContain('md:text-pretty')

    const footerEl = alertEl.get('[data-slot="alert-dialog-footer"]')
    expect(footerEl.classes()).toEqual(expect.arrayContaining(['flex', 'justify-end']))
    expect(footerEl.classes()).not.toContain('flex-col-reverse')

    const confirmBtn = wrapper.get('[data-testid="confirm-delete"]')
    expect(confirmBtn.attributes('disabled')).toBeDefined()
    await confirmBtn.trigger('click')
    expect(onConfirm).not.toHaveBeenCalled()
    await alertEl.trigger('keydown', { key: 'Escape' })
    await flushPromises()
    expect(onCancel).not.toHaveBeenCalled()
    expect(wrapper.vm.open).toBe(true)

    wrapper.vm.busy = false
    await flushPromises()
    await alertEl.trigger('keydown', { key: 'Escape' })
    await flushPromises()
    expect(onCancel).toHaveBeenCalledTimes(1)
    expect(wrapper.vm.open).toBe(false)

    wrapper.vm.open = true
    await flushPromises()
    const cancelBtn = wrapper.findAll('button').find((btn) => btn.text() === '取消')!
    await cancelBtn.trigger('click')
    await flushPromises()
    expect(onCancel).toHaveBeenCalledTimes(2)
    expect(wrapper.vm.open).toBe(false)

    wrapper.vm.open = true
    await flushPromises()
    await wrapper.get('[data-testid="confirm-delete"]').trigger('click')
    await flushPromises()
    expect(onConfirm).toHaveBeenCalledOnce()
    expect(onCancel).toHaveBeenCalledTimes(2)
    expect(wrapper.vm.open).toBe(false)
    wrapper.unmount()
  })

  it('SelectField styles unselected placeholder distinctly from a matched empty-string option', async () => {
    const unselected = mount(SelectField, {
      props: {
        modelValue: '',
        placeholder: 'Pick a proxy',
        ariaLabel: 'Proxy',
        options: [{ value: 'p1', label: 'HK Node' }],
      },
    })
    expect(unselected.get('[data-slot="select-value-label"]').classes()).toContain(
      'text-muted-foreground/75',
    )
    unselected.unmount()

    const matchedEmpty = mount(SelectField, {
      props: {
        modelValue: '',
        ariaLabel: 'NIC',
        options: [
          { value: '', label: 'Auto' },
          { value: 'en0', label: 'en0' },
        ],
      },
    })
    expect(matchedEmpty.get('[data-slot="select-value-label"]').classes()).not.toContain(
      'text-muted-foreground/75',
    )
    matchedEmpty.unmount()
  })

  it('SearchField renders suffix slot alongside clear button, clears query cleanly, and enforces toolbar width scale', async () => {
    const PlainHost = defineComponent({
      components: { SearchField },
      setup() {
        const query = ref('')
        return { query }
      },
      template: `<SearchField v-model="query" toolbar test-id="plain-toolbar-search" />`,
    })
    const plain = mount(PlainHost)
    expect(plain.classes()).toEqual(expect.arrayContaining(['max-w-56', 'min-w-40', 'flex-1']))
    plain.unmount()

    const Host = defineComponent({
      components: { SearchField },
      setup() {
        const query = ref('claude')
        return { query }
      },
      template: `
        <SearchField v-model="query" toolbar test-id="search-box">
          <template #suffix>
            <button type="button" data-testid="suffix-pill">包含</button>
          </template>
        </SearchField>
      `,
    })
    const wrapper = mount(Host)
    expect(wrapper.classes()).toEqual(expect.arrayContaining(['max-w-72', 'min-w-48', 'flex-1']))
    expect(wrapper.get('[data-testid="suffix-pill"]').text()).toBe('包含')
    const clearBtn = wrapper.get('button[aria-label="清空搜索"]')
    await clearBtn.trigger('click')
    expect(wrapper.vm.query).toBe('')
    expect(wrapper.find('button[aria-label="清空搜索"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="suffix-pill"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('SearchField supports flat xs mode, hideIcon, non-clearable, text inputType, and disabled state', async () => {
    const Host = defineComponent({
      components: { SearchField },
      setup() {
        const value = ref('星海')
        const disabled = ref(false)
        return { value, disabled }
      },
      template: `
        <SearchField
          v-model="value"
          size="xs"
          variant="flat"
          input-type="text"
          hide-icon
          :clearable="false"
          :disabled="disabled"
          test-id="compact-replace-field"
        />
      `,
    })
    const wrapper = mount(Host)
    expect(wrapper.classes()).toEqual(
      expect.arrayContaining(['h-6.5', 'rounded-sm', 'shadow-none']),
    )
    expect(wrapper.find('svg').exists()).toBe(false)
    expect(wrapper.find('button').exists()).toBe(false)
    const input = wrapper.get('[data-testid="compact-replace-field"]')
    expect(input.attributes('type')).toBe('text')
    expect(input.attributes('disabled')).toBeUndefined()

    wrapper.vm.disabled = true
    await nextTick()
    expect(wrapper.classes()).toContain('cursor-not-allowed')
    expect(input.attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })

  it('FacetedFilter scales from compact lists to 10+ searchable options with summary badge and reset', async () => {
    const tenOptions = Array.from({ length: 10 }, (_, idx) => ({
      value: `cat-${idx + 1}`,
      label: `分类选项 ${idx + 1}`,
      count: (idx + 1) * 2,
    }))
    const Host = defineComponent({
      components: { FacetedFilter },
      setup() {
        const selected = ref<string[]>([])
        return { selected, tenOptions }
      },
      template: `
        <FacetedFilter
          v-model="selected"
          label="来源分类"
          :options="tenOptions"
          test-id="cat-filter"
          portal-disabled
        />
      `,
    })
    const wrapper = mount(Host, { attachTo: document.body })
    const trigger = wrapper.get('[data-testid="cat-filter"]')
    expect(trigger.text()).toBe('来源分类')

    await trigger.trigger('click')
    await flushPromises()

    // With 10 options (> default threshold 6), instant popover search is automatically enabled
    const search = wrapper.get('[data-testid="cat-filter-search"]')
    await search.setValue('10')
    expect(wrapper.findAll('[role="option"]')).toHaveLength(1)
    expect(wrapper.get('[data-testid="cat-filter-option-cat-10"]').text()).toContain('20')

    await search.setValue('不存在的分类')
    expect(wrapper.findAll('[role="option"]')).toHaveLength(0)
    expect(wrapper.text()).toContain('无匹配选项')

    await search.setValue('')
    await wrapper.get('[data-testid="cat-filter-option-cat-1"]').trigger('click')
    await wrapper.get('[data-testid="cat-filter-option-cat-2"]').trigger('click')
    expect(trigger.text()).toContain('分类选项 1')
    expect(trigger.text()).toContain('分类选项 2')

    // Selecting a 3rd item collapses badges into a compact count pill so the toolbar stays O(1) width
    await wrapper.get('[data-testid="cat-filter-option-cat-3"]').trigger('click')
    expect(wrapper.vm.selected).toEqual(['cat-1', 'cat-2', 'cat-3'])
    expect(trigger.text()).toContain('已选 3 项')
    expect(trigger.text()).not.toContain('分类选项 1')

    await wrapper.get('[data-testid="cat-filter-reset"]').trigger('click')
    expect(wrapper.vm.selected).toEqual([])
    wrapper.unmount()
  })

  it('DataPanel, EmptyState, and FieldGroup wire toolbar, action slots, and ARIA error attributes', () => {
    const panelWithoutToolbar = mount(DataPanel, {
      slots: { default: '<div data-testid="panel-rows">Rows</div>' },
    })
    expect(panelWithoutToolbar.findAll('section > div')).toHaveLength(1)
    panelWithoutToolbar.unmount()

    const panelWithToolbar = mount(DataPanel, {
      slots: {
        toolbar: '<div data-testid="panel-toolbar">Toolbar</div>',
        default: () =>
          mount(EmptyState, {
            props: {
              icon: Inbox,
              title: 'No Rules',
              description: 'Create your first rule',
              testId: 'empty-rules',
            },
            slots: { actions: '<button type="button" data-testid="empty-cta">Add</button>' },
          }).element.outerHTML,
      },
    })
    expect(panelWithToolbar.find('[data-testid="panel-toolbar"]').exists()).toBe(true)
    panelWithToolbar.unmount()

    const empty = mount(EmptyState, {
      props: { icon: Inbox, title: 'No Rules', description: 'Create one', testId: 'empty-box' },
      slots: {
        actions: () => h(AppButton, { 'data-testid': 'cta' }, () => 'Add Rule'),
      },
    })
    expect(empty.get('[data-testid="empty-box"]').text()).toContain('No Rules')
    expect(empty.get('[data-testid="empty-box"]').text()).toContain('Create one')
    expect(empty.find('[data-testid="cta"]').exists()).toBe(true)
    empty.unmount()

    const FieldHost = defineComponent({
      components: { FieldGroup, AppInput },
      template: `
        <FieldGroup label="Server Host" error="Host is required">
          <template #default="{ fieldId, errorId, invalid }">
            <AppInput :id="fieldId" :aria-invalid="invalid" :aria-describedby="errorId" />
          </template>
        </FieldGroup>
      `,
    })
    const field = mount(FieldHost)
    const alert = field.get('[role="alert"]')
    const input = field.get('input')
    expect(alert.text()).toBe('Host is required')
    expect(input.attributes('aria-invalid')).toBe('true')
    expect(input.attributes('aria-describedby')).toBe(alert.attributes('id'))
    expect(field.get('label').attributes('for')).toBe(input.attributes('id'))
    field.unmount()
  })

  it('NoticeToast keeps error notices visible for long duration and deduplicates identical messages', async () => {
    vi.useFakeTimers()
    const noticeStore = useNoticeStore()
    const wrapper = mount(NoticeToast)

    noticeStore.showError(new Error('Dial timeout'), 'Proxy Failed')
    await flushPromises()
    expect(noticeStore.notices).toHaveLength(1)

    vi.advanceTimersByTime(3200)
    await flushPromises()
    expect(wrapper.find('[data-testid="notice-toast-item"]').exists()).toBe(true)

    noticeStore.showError(new Error('Dial timeout'), 'Proxy Failed')
    await flushPromises()
    expect(noticeStore.notices).toHaveLength(1)

    vi.advanceTimersByTime(3000)
    await flushPromises()
    expect(wrapper.find('[data-testid="notice-toast-item"]').exists()).toBe(true)

    vi.advanceTimersByTime(2000)
    await flushPromises()
    expect(wrapper.find('[data-testid="notice-toast-item"]').exists()).toBe(false)

    // Single-line and multi-line notices share uniform top-aligned icon/action geometry with optical vertical centering
    let keepOpen = true
    const actionSpy = vi.fn(() => (keepOpen ? false : undefined))
    noticeStore.showSuccess('已删除', {
      actionLabel: '撤销',
      onAction: actionSpy,
    })
    await flushPromises()
    const singleLineToast = wrapper.get('[data-testid="notice-toast-item"]')
    expect(singleLineToast.classes()).toContain('items-start')
    expect(singleLineToast.find('[data-testid="notice-toast-title"]').exists()).toBe(false)
    expect(singleLineToast.get('[data-testid="notice-action-btn"]').classes()).toContain(
      'leading-none',
    )

    // Returning false from onAction preserves the toast instead of dismissing it prematurely
    await singleLineToast.get('[data-testid="notice-action-btn"]').trigger('click')
    await flushPromises()
    expect(actionSpy).toHaveBeenCalledTimes(1)
    expect(wrapper.find('[data-testid="notice-toast-item"]').exists()).toBe(true)

    // Switching UI language must not surface a ghost generic title on untitled notices
    setAppLanguage('en-US')
    await flushPromises()
    expect(singleLineToast.find('[data-testid="notice-toast-title"]').exists()).toBe(false)
    setAppLanguage('zh-CN')
    await flushPromises()

    keepOpen = false
    await singleLineToast.get('[data-testid="notice-action-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="notice-toast-item"]').exists()).toBe(false)

    // Titled multi-line notice top-aligns icon and close button with the title row
    noticeStore.showError(new Error('Dial timeout'), 'Proxy Failed')
    await flushPromises()
    const titledToast = wrapper.get('[data-testid="notice-toast-item"]')
    expect(titledToast.classes()).toContain('items-start')
    expect(titledToast.find('[data-testid="notice-toast-title"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('StatusBadge applies cap-height optical trim only on mono text wrapper and keeps uniform integer metrics', () => {
    const monoBadge = mount(StatusBadge, {
      props: { tone: 'info', mono: true },
      slots: { default: 'TCP' },
    })
    expect(monoBadge.classes()).toEqual(
      expect.arrayContaining(['inline-flex', 'min-h-5.5', 'leading-4', 'font-mono']),
    )
    expect(monoBadge.classes()).not.toContain('text-box-cap')
    const trimmedInner = monoBadge.get('span > span')
    expect(trimmedInner.text()).toBe('TCP')
    expect(trimmedInner.classes()).toEqual(expect.arrayContaining(['leading-none', 'text-box-cap']))
    monoBadge.unmount()

    const cjkBadge = mount(StatusBadge, {
      props: { tone: 'success' },
      slots: { default: '已连接' },
    })
    expect(cjkBadge.classes()).toEqual(
      expect.arrayContaining(['inline-flex', 'min-h-5.5', 'leading-4']),
    )
    expect(cjkBadge.classes()).not.toContain('text-box-cap')
    expect(cjkBadge.find('.text-box-cap').exists()).toBe(false)
    cjkBadge.unmount()

    const smMonoBadge = mount(StatusBadge, {
      props: { tone: 'brand', size: 'sm', mono: true },
      slots: { default: 'v0.2.0' },
    })
    expect(smMonoBadge.classes()).toEqual(expect.arrayContaining(['min-h-6', 'leading-4.5']))
    expect(smMonoBadge.find('.text-box-cap').text()).toBe('v0.2.0')
    smMonoBadge.unmount()
  })

  it('NavItem applies optical trim to numeric badges without trimming string labels', () => {
    const numeric = mount(NavItem, {
      props: { label: '连接', badge: 12 },
    })
    expect(numeric.get('.text-box-cap').text()).toBe('12')
    numeric.unmount()

    const textual = mount(NavItem, {
      props: { label: '规则', badge: '新' },
    })
    expect(textual.text()).toContain('新')
    expect(textual.find('.text-box-cap').exists()).toBe(false)
    textual.unmount()
  })
})
