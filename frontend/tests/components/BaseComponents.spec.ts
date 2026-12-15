import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { defineComponent, ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import AppDialogContent from '@/components/base/AppDialogContent.vue'
import AppDialogDescription from '@/components/base/AppDialogDescription.vue'
import AppDialogTitle from '@/components/base/AppDialogTitle.vue'
import AppDropdownMenu from '@/components/base/AppDropdownMenu.vue'
import AppDropdownMenuContent from '@/components/base/AppDropdownMenuContent.vue'
import AppDropdownMenuItem from '@/components/base/AppDropdownMenuItem.vue'
import AppDropdownMenuTrigger from '@/components/base/AppDropdownMenuTrigger.vue'
import AppInput from '@/components/base/AppInput.vue'
import AppLabel from '@/components/base/AppLabel.vue'
import AppSwitch from '@/components/base/AppSwitch.vue'
import AppTabs from '@/components/base/AppTabs.vue'
import AppTabsContent from '@/components/base/AppTabsContent.vue'
import AppTabsList from '@/components/base/AppTabsList.vue'
import AppTabsTrigger from '@/components/base/AppTabsTrigger.vue'
import AppTextarea from '@/components/base/AppTextarea.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import AppCard from '@/components/base/card/AppCard.vue'
import {
  AppContextMenuHost,
  closeContextMenu,
  useContextMenu,
} from '@/components/base/context-menu'
import NoticeToast from '@/components/common/NoticeToast.vue'
import SelectField from '@/components/common/SelectField.vue'
import { Dialog } from '@/components/ui/dialog'
import { useNoticeStore } from '@/stores/useNoticeStore'

afterEach(() => {
  useNoticeStore().dismiss()
  vi.useRealTimers()
})

describe('base & common design system components', () => {
  it('AppButton defaults type="button", respects disabled, and forwards asChild without extra button', async () => {
    const onClick = vi.fn()
    const wrapper = mount(AppButton, {
      props: { variant: 'outline', size: 'sm', onClick },
      slots: { default: 'Action' },
    })
    expect(wrapper.attributes('data-slot')).toBe('button')
    expect(wrapper.attributes('type')).toBe('button')
    expect(wrapper.classes()).toContain('h-8')
    await wrapper.trigger('click')
    expect(onClick).toHaveBeenCalledOnce()

    await wrapper.setProps({ disabled: true })
    expect(wrapper.attributes('disabled')).toBeDefined()
    await wrapper.trigger('click')
    expect(onClick).toHaveBeenCalledOnce()
    wrapper.unmount()

    const linkWrapper = mount(AppButton, {
      props: { asChild: true },
      slots: { default: '<a href="#target">Link CTA</a>' },
    })
    expect(linkWrapper.element.tagName).toBe('A')
    expect(linkWrapper.attributes('href')).toBe('#target')
    expect(linkWrapper.attributes('type')).toBeUndefined()
    expect(linkWrapper.findAll('button')).toHaveLength(0)
    linkWrapper.unmount()
  })

  it('AppCard supports elevated, inset, interactive, divided variants and active ring', () => {
    const card = mount(AppCard, {
      props: { as: 'section', variant: 'interactive', active: true, padding: 'sm' },
      slots: { default: 'Card content' },
    })
    expect(card.element.tagName).toBe('SECTION')
    expect(card.classes()).toContain('surface-card-interactive')
    expect(card.classes()).toContain('ring-tone-brand-border')
    expect(card.classes()).toContain('p-4')
    card.unmount()

    const inset = mount(AppCard, {
      props: { variant: 'inset', padding: 'none' },
      slots: { default: 'Inset' },
    })
    expect(inset.classes()).toContain('surface-inset')
    inset.unmount()
  })

  it('AppInput, AppTextarea, and AppLabel sync v-model, forward accessibility attributes, and enforce size/mono/placeholder contracts', async () => {
    const Host = defineComponent({
      components: { AppInput, AppTextarea, AppLabel },
      setup() {
        const text = ref('initial')
        const notes = ref('line 1')
        return { text, notes }
      },
      template: `
        <div>
          <AppLabel for="demo-input">Rule</AppLabel>
          <AppInput id="demo-input" v-model="text" aria-invalid="true" placeholder="Name" />
          <AppInput id="compact-mono-input" size="sm" mono placeholder="/Applications/Example.app" />
          <AppTextarea id="default-textarea" v-model="notes" rows="4" placeholder="Notes" />
          <AppTextarea id="mono-textarea" mono resize="none" placeholder="Chapter *" />
        </div>
      `,
    })
    const wrapper = mount(Host)
    const input = wrapper.get('input#demo-input')
    expect(input.attributes('aria-invalid')).toBe('true')
    expect(input.attributes('data-size')).toBe('default')
    expect(input.attributes('data-mono')).toBeUndefined()
    expect(input.classes()).toEqual(
      expect.arrayContaining([
        'h-9',
        'text-body',
        'md:text-body',
        'placeholder:text-caption',
        'placeholder:text-muted-foreground/55',
      ]),
    )
    expect(input.classes()).not.toContain('md:text-sm')
    await input.setValue('Chapter 1')
    expect(wrapper.vm.text).toBe('Chapter 1')

    const monoInput = wrapper.get('input#compact-mono-input')
    expect(monoInput.attributes('data-size')).toBe('sm')
    expect(monoInput.attributes('data-mono')).toBe('true')
    expect(monoInput.attributes('spellcheck')).toBe('false')
    expect(monoInput.attributes('autocorrect')).toBe('off')
    expect(monoInput.attributes('autocapitalize')).toBe('off')
    expect(monoInput.classes()).toEqual(
      expect.arrayContaining(['h-8', 'font-mono', 'text-caption', 'md:text-caption']),
    )
    expect(monoInput.classes()).not.toContain('md:text-body')

    const textarea = wrapper.get('textarea#default-textarea')
    expect(textarea.attributes('rows')).toBe('4')
    expect(textarea.attributes('data-resize')).toBe('vertical')
    expect(textarea.classes()).toEqual(
      expect.arrayContaining([
        'resize-y',
        'text-body',
        'md:text-body',
        'placeholder:text-caption',
        'placeholder:text-muted-foreground/55',
      ]),
    )
    await textarea.setValue('line 1\nline 2')
    expect(wrapper.vm.notes).toBe('line 1\nline 2')

    const monoTextarea = wrapper.get('textarea#mono-textarea')
    expect(monoTextarea.attributes('data-mono')).toBe('true')
    expect(monoTextarea.attributes('data-resize')).toBe('none')
    expect(monoTextarea.attributes('autocorrect')).toBe('off')
    expect(monoTextarea.classes()).toEqual(
      expect.arrayContaining(['resize-none', 'font-mono', 'text-caption', 'md:text-caption']),
    )
    expect(monoTextarea.classes()).not.toContain('md:text-body')
    wrapper.unmount()
  })

  it('AppSwitch toggles state and stops click propagation to parent table rows', async () => {
    const onRowClick = vi.fn()
    const Host = defineComponent({
      components: { AppSwitch },
      setup() {
        const checked = ref(false)
        return { checked, onRowClick }
      },
      template: `
        <div data-testid="parent-row" @click="onRowClick">
          <AppSwitch v-model="checked" size="sm" aria-label="Toggle lock" />
        </div>
      `,
    })
    const wrapper = mount(Host)
    const sw = wrapper.get('[role="switch"]')
    expect(sw.attributes('aria-checked')).toBe('false')

    await sw.trigger('click')
    expect(wrapper.vm.checked).toBe(true)
    expect(sw.attributes('aria-checked')).toBe('true')
    expect(onRowClick).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('SelectField maps empty string values transparently via EMPTY_SENTINEL and renders prefix slot', async () => {
    const Host = defineComponent({
      components: { SelectField },
      setup() {
        const selected = ref('')
        const options = [
          { value: '', label: 'Auto' },
          { value: 'en0', label: 'Wi-Fi (en0)' },
        ]
        return { selected, options }
      },
      template: `
        <SelectField
          v-model="selected"
          :options="options"
          variant="pill"
          size="sm"
          aria-label="Interface"
          test-id="iface-select"
        >
          <template #prefix><span data-testid="select-prefix">NET</span></template>
        </SelectField>
      `,
    })
    const wrapper = mount(Host)
    expect(wrapper.get('[data-testid="select-prefix"]').text()).toBe('NET')
    expect(wrapper.text()).toContain('Auto')
    const triggerEl = wrapper.get('[data-slot="select-trigger"]')
    expect(triggerEl.classes()).toContain('group/select-trigger')
    const chevronClasses = triggerEl.get('svg').classes()
    expect(chevronClasses).toContain('group-data-[state=open]/select-trigger:rotate-180')
    expect(chevronClasses).not.toContain('[[data-state=open]_&]:rotate-180')

    const bridge = wrapper.get('[data-testid="iface-select"]')
    await bridge.setValue('en0')
    expect(wrapper.vm.selected).toBe('en0')
    expect(wrapper.text()).toContain('Wi-Fi (en0)')

    await bridge.setValue('')
    expect(wrapper.vm.selected).toBe('')
    expect(wrapper.text()).toContain('Auto')
    wrapper.unmount()
  })

  it('AppTabs preserves unmounted-false draft state and hides inactive panel via data-state', async () => {
    const Host = defineComponent({
      components: { AppTabs, AppTabsList, AppTabsTrigger, AppTabsContent, AppInput },
      setup() {
        const tab = ref('a')
        const draft = ref('keep-me')
        return { tab, draft }
      },
      template: `
        <AppTabs v-model="tab" :unmount-on-hide="false">
          <AppTabsList variant="line">
            <AppTabsTrigger value="a" variant="line" data-testid="tab-a">Tab A</AppTabsTrigger>
            <AppTabsTrigger value="b" variant="line" data-testid="tab-b">Tab B</AppTabsTrigger>
          </AppTabsList>
          <AppTabsContent value="a" data-testid="panel-a">
            <AppInput v-model="draft" data-testid="draft-input" />
          </AppTabsContent>
          <AppTabsContent value="b" data-testid="panel-b">Panel B</AppTabsContent>
        </AppTabs>
      `,
    })
    const wrapper = mount(Host)
    const inputEl = wrapper.get('[data-testid="draft-input"]').element
    expect(wrapper.get('[data-testid="panel-b"]').classes()).toContain(
      'data-[state=inactive]:hidden',
    )

    await wrapper.get('[data-testid="tab-b"]').trigger('click')
    await flushPromises()
    expect(wrapper.vm.tab).toBe('b')
    expect(wrapper.get('[data-testid="panel-a"]').attributes('data-state')).toBe('inactive')
    expect(wrapper.get('[data-testid="draft-input"]').element).toBe(inputEl)
    wrapper.unmount()
  })

  it('AppDialogContent teleports into document.body via DialogPortal and locks size width', async () => {
    const Host = defineComponent({
      components: { Dialog, AppDialogContent, AppDialogTitle, AppDialogDescription },
      setup() {
        const open = ref(true)
        return { open }
      },
      template: `
        <Dialog v-model:open="open">
          <AppDialogContent size="lg" close-label="Close modal">
            <AppDialogTitle>Modal Title</AppDialogTitle>
            <AppDialogDescription>Modal Desc</AppDialogDescription>
          </AppDialogContent>
        </Dialog>
      `,
    })
    const wrapper = mount(Host, { attachTo: document.body })
    await flushPromises()

    const portalContent = document.body.querySelector('[data-slot="dialog-content"]')
    expect(portalContent).not.toBeNull()
    expect(portalContent?.classList.contains('w-[min(540px,calc(100vw-2rem))]')).toBe(true)
    expect(portalContent?.classList.contains('min-w-[min(540px,calc(100vw-2rem))]')).toBe(true)
    expect(portalContent?.textContent).toContain('Modal Title')

    const closeBtn = portalContent?.querySelector('button[aria-label="Close modal"]') as HTMLElement
    closeBtn.click()
    await flushPromises()
    expect(wrapper.vm.open).toBe(false)
    wrapper.unmount()
  })

  it('AppDialogContent supports top placement and fixed height viewport contracts', async () => {
    const Host = defineComponent({
      components: { Dialog, AppDialogContent, AppDialogTitle, AppDialogDescription },
      setup() {
        const open = ref(true)
        const placement = ref<'center' | 'top'>('top')
        const height = ref<'auto' | 'fixed'>('auto')
        return { open, placement, height }
      },
      template: `
        <Dialog v-model:open="open">
          <AppDialogContent
            size="xl"
            :placement="placement"
            :height="height"
            close-label="Close modal"
          >
            <AppDialogTitle>Geometry Modal</AppDialogTitle>
            <AppDialogDescription>Geometry Contract</AppDialogDescription>
          </AppDialogContent>
        </Dialog>
      `,
    })
    const wrapper = mount(Host, { attachTo: document.body })
    await flushPromises()

    const portalContent = document.body.querySelector('[data-slot="dialog-content"]')
    expect(portalContent?.getAttribute('data-placement')).toBe('top')
    expect(portalContent?.getAttribute('data-height')).toBe('auto')
    expect(portalContent?.classList.contains('top-(--dialog-top-offset)')).toBe(true)
    expect(portalContent?.classList.contains('top-1/2')).toBe(false)

    wrapper.vm.placement = 'center'
    wrapper.vm.height = 'fixed'
    await flushPromises()
    expect(portalContent?.getAttribute('data-placement')).toBe('center')
    expect(portalContent?.getAttribute('data-height')).toBe('fixed')
    expect(
      portalContent?.classList.contains('h-[min(var(--dialog-fixed-height),calc(100vh-3rem))]'),
    ).toBe(true)
    wrapper.unmount()
  })

  it('AppDropdownMenu renders portaled items, supports preventDefault on select, and respects disabled', async () => {
    const onSelect = vi.fn()
    const onKeepOpen = vi.fn((event: Event) => event.preventDefault())
    const Host = defineComponent({
      components: {
        AppDropdownMenu,
        AppDropdownMenuTrigger,
        AppDropdownMenuContent,
        AppDropdownMenuItem,
      },
      setup() {
        return { onSelect, onKeepOpen }
      },
      template: `
        <AppDropdownMenu default-open>
          <AppDropdownMenuTrigger as-child>
            <button type="button">Open Menu</button>
          </AppDropdownMenuTrigger>
          <AppDropdownMenuContent>
            <AppDropdownMenuItem data-testid="menu-pin" @select="onKeepOpen">
              Pin
            </AppDropdownMenuItem>
            <AppDropdownMenuItem data-testid="menu-edit" @select="onSelect('edit')">
              Edit
            </AppDropdownMenuItem>
            <AppDropdownMenuItem data-testid="menu-delete" disabled @select="onSelect('delete')">
              Delete
            </AppDropdownMenuItem>
          </AppDropdownMenuContent>
        </AppDropdownMenu>
      `,
    })
    const wrapper = mount(Host, { attachTo: document.body })
    await flushPromises()

    const disabledItem = document.body.querySelector('[data-testid="menu-delete"]') as HTMLElement
    expect(disabledItem).not.toBeNull()
    expect(disabledItem.hasAttribute('data-disabled')).toBe(true)

    const pinItem = document.body.querySelector('[data-testid="menu-pin"]') as HTMLElement
    pinItem.click()
    await flushPromises()
    expect(onKeepOpen).toHaveBeenCalledOnce()
    expect(document.body.querySelector('[data-slot="dropdown-menu-content"]')).not.toBeNull()

    const editItem = document.body.querySelector('[data-testid="menu-edit"]') as HTMLElement
    editItem.click()
    await flushPromises()
    expect(onSelect).toHaveBeenCalledWith('edit')
    wrapper.unmount()
  })

  it('NoticeToast displays single active toast with action callback and auto-dismisses', async () => {
    vi.useFakeTimers()
    const noticeStore = useNoticeStore()
    const onUndo = vi.fn()
    const wrapper = mount(NoticeToast)

    noticeStore.showSuccess('Rule deleted', { actionLabel: 'Undo', onAction: onUndo })
    await flushPromises()

    const toast = wrapper.get('[data-testid="notice-toast-item"]')
    expect(toast.text()).toContain('Rule deleted')
    await wrapper.get('[data-testid="notice-action-btn"]').trigger('click')
    await flushPromises()
    expect(onUndo).toHaveBeenCalledOnce()
    expect(wrapper.find('[data-testid="notice-toast-item"]').exists()).toBe(false)

    noticeStore.showInfo('Saved')
    await flushPromises()
    expect(wrapper.find('[data-testid="notice-toast-item"]').exists()).toBe(true)
    vi.advanceTimersByTime(3000)
    await flushPromises()
    expect(wrapper.find('[data-testid="notice-toast-item"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('useContextMenu synchronously prevents native menu, isolates window listeners, and cleans up on unmount', async () => {
    const onSelect = vi.fn()
    const wailsWindowHandler = vi.fn((event: MouseEvent) => {
      event.preventDefault()
    })
    window.addEventListener('contextmenu', wailsWindowHandler)

    const Host = defineComponent({
      components: { AppContextMenuHost },
      setup() {
        const menu = useContextMenu()
        const handleOpen = (event: MouseEvent) => {
          menu.open(
            event,
            [
              { type: 'label', key: 'header', label: 'Line 1', mono: true },
              { type: 'separator', key: 'sep' },
              {
                type: 'item',
                key: 'split',
                label: 'Split',
                testId: 'ctx-item-split',
                onSelect: () => onSelect('split'),
              },
            ],
            { testId: 'ctx-menu' },
          )
        }
        return { handleOpen, isOpen: menu.isOpen }
      },
      template: `
        <div>
          <div data-testid="ctx-area" @contextmenu="handleOpen">Target</div>
          <AppContextMenuHost />
        </div>
      `,
    })

    const wrapper = mount(Host, { attachTo: document.body })
    try {
      const openEvent = new MouseEvent('contextmenu', {
        bubbles: true,
        cancelable: true,
        clientX: 84,
        clientY: 142,
      })
      wrapper.get('[data-testid="ctx-area"]').element.dispatchEvent(openEvent)
      expect(openEvent.defaultPrevented).toBe(true)
      expect(wailsWindowHandler).not.toHaveBeenCalled()

      await flushPromises()
      const menu = document.body.querySelector('[data-testid="ctx-menu"]') as HTMLElement | null
      expect(menu).not.toBeNull()
      expect(menu?.style.left).toBe('86px')
      expect(menu?.style.top).toBe('144px')
      expect(document.body.style.pointerEvents).toBe('')

      // Right-clicking inside open menu itself never leaks to window listener.
      const insideMenuCtx = new MouseEvent('contextmenu', {
        bubbles: true,
        cancelable: true,
        clientX: 90,
        clientY: 150,
      })
      menu!.dispatchEvent(insideMenuCtx)
      expect(insideMenuCtx.defaultPrevented).toBe(true)
      expect(wailsWindowHandler).not.toHaveBeenCalled()

      const item = document.body.querySelector('[data-testid="ctx-item-split"]') as HTMLElement
      item.click()
      await flushPromises()
      expect(onSelect).toHaveBeenCalledWith('split')
      expect(document.body.querySelector('[data-testid="ctx-menu"]')).toBeNull()

      // Keyboard-triggered contextmenu (0, 0) opens cleanly and unmounting closes active menu automatically.
      const kbdEvent = new MouseEvent('contextmenu', {
        bubbles: true,
        cancelable: true,
        clientX: 0,
        clientY: 0,
      })
      wrapper.get('[data-testid="ctx-area"]').element.dispatchEvent(kbdEvent)
      expect(kbdEvent.defaultPrevented).toBe(true)
      expect(wailsWindowHandler).not.toHaveBeenCalled()
      await flushPromises()
      expect(document.body.querySelector('[data-testid="ctx-menu"]')).not.toBeNull()
    } finally {
      window.removeEventListener('contextmenu', wailsWindowHandler)
      wrapper.unmount()
      closeContextMenu()
    }
    expect(document.body.querySelector('[data-testid="ctx-menu"]')).toBeNull()
  })

  it('useContextMenu repositions in place, enforces cross-owner exclusivity, handles keyboard nav, and restores focus on Escape', async () => {
    const onSelect = vi.fn()
    const onCloseA = vi.fn()
    const onKeepOpen = vi.fn((event: Event) => event.preventDefault())
    const windowKeydownListener = vi.fn()
    window.addEventListener('keydown', windowKeydownListener)

    const AreaA = defineComponent({
      setup() {
        const menu = useContextMenu()
        const open = (event: MouseEvent) => {
          menu.open(
            event,
            [
              {
                type: 'item',
                key: 'disabled',
                label: 'Disabled',
                disabled: true,
                testId: 'item-disabled',
                onSelect: () => onSelect('disabled'),
              },
              {
                type: 'item',
                key: 'keep',
                label: 'Keep',
                testId: 'item-keep',
                onSelect: onKeepOpen,
              },
              {
                type: 'item',
                key: 'run',
                label: 'Run',
                danger: true,
                testId: 'item-run',
                onSelect: () => onSelect('run'),
              },
            ],
            { testId: 'menu-a', onClose: onCloseA },
          )
        }
        return { open }
      },
      template: '<div data-testid="trigger-a" @contextmenu="open">Area A</div>',
    })

    const AreaB = defineComponent({
      setup() {
        const menu = useContextMenu()
        const open = (event: MouseEvent) => {
          menu.open(
            event,
            [
              {
                type: 'item',
                key: 'b',
                label: 'B',
                testId: 'item-b',
                onSelect: () => onSelect('b'),
              },
            ],
            { testId: 'menu-b' },
          )
        }
        return { open }
      },
      template: '<div data-testid="trigger-b" @contextmenu="open">Area B</div>',
    })

    const Host = defineComponent({
      components: { AreaA, AreaB, AppContextMenuHost },
      template: `
        <div>
          <button type="button" data-testid="outside-btn">Outside</button>
          <AreaA />
          <AreaB />
          <AppContextMenuHost />
        </div>
      `,
    })

    const wrapper = mount(Host, { attachTo: document.body })
    try {
      const outsideBtn = wrapper.get('[data-testid="outside-btn"]').element as HTMLButtonElement
      outsideBtn.focus()

      // First right-click opens and positions immediately without body pointer lock.
      wrapper.get('[data-testid="trigger-a"]').element.dispatchEvent(
        new MouseEvent('contextmenu', {
          bubbles: true,
          cancelable: true,
          clientX: 120,
          clientY: 160,
        }),
      )
      await flushPromises()
      let menuA = document.body.querySelector('[data-testid="menu-a"]') as HTMLElement | null
      expect(menuA).not.toBeNull()
      expect(menuA?.dataset.positioned).toBe('true')
      expect(menuA?.style.opacity).toBe('')
      expect(menuA?.style.animation).toBe('')
      expect(menuA?.style.left).toBe('122px')
      expect(menuA?.style.top).toBe('162px')

      // Second right-click on same owner remounts cleanly at new coordinates without stale-origin flash or firing onCloseA.
      wrapper.get('[data-testid="trigger-a"]').element.dispatchEvent(
        new MouseEvent('contextmenu', {
          bubbles: true,
          cancelable: true,
          clientX: 210,
          clientY: 260,
        }),
      )
      await flushPromises()
      menuA = document.body.querySelector('[data-testid="menu-a"]') as HTMLElement | null
      expect(menuA?.dataset.positioned).toBe('true')
      expect(menuA?.style.opacity).toBe('')
      expect(menuA?.style.animation).toBe('')
      expect(menuA?.style.left).toBe('212px')
      expect(menuA?.style.top).toBe('262px')
      expect(onCloseA).not.toHaveBeenCalled()

      // ArrowDown skips disabled item, Enter triggers keep-open item (preventDefault keeps menu open).
      menuA!.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
      const keepEl = document.body.querySelector('[data-testid="item-keep"]') as HTMLElement
      expect(document.activeElement).toBe(keepEl)
      menuA!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }))
      await flushPromises()
      expect(onKeepOpen).toHaveBeenCalledOnce()
      expect(document.body.querySelector('[data-testid="menu-a"]')).not.toBeNull()

      // Escape closes menu, consumed menu keys never leak to window listeners, and prior focus is restored.
      menuA!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      await flushPromises()
      expect(document.body.querySelector('[data-testid="menu-a"]')).toBeNull()
      expect(windowKeydownListener).not.toHaveBeenCalled()
      expect(document.activeElement).toBe(outsideBtn)
      expect(onCloseA).toHaveBeenCalledTimes(1)

      // Opening menu B while menu A is open closes menu A and notifies onCloseA (singleton exclusivity).
      wrapper.get('[data-testid="trigger-a"]').element.dispatchEvent(
        new MouseEvent('contextmenu', {
          bubbles: true,
          cancelable: true,
          clientX: 60,
          clientY: 80,
        }),
      )
      await flushPromises()
      expect(document.body.querySelector('[data-testid="menu-a"]')).not.toBeNull()

      wrapper.get('[data-testid="trigger-b"]').element.dispatchEvent(
        new MouseEvent('contextmenu', {
          bubbles: true,
          cancelable: true,
          clientX: 160,
          clientY: 180,
        }),
      )
      await flushPromises()
      expect(document.body.querySelector('[data-testid="menu-a"]')).toBeNull()
      expect(document.body.querySelector('[data-testid="menu-b"]')).not.toBeNull()
      expect(onCloseA).toHaveBeenCalledTimes(2)

      // Outside pointerdown closes menu B immediately.
      outsideBtn.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0 }))
      await flushPromises()
      expect(document.body.querySelector('[data-testid="menu-b"]')).toBeNull()
    } finally {
      window.removeEventListener('keydown', windowKeydownListener)
      wrapper.unmount()
      closeContextMenu()
    }
  })
})
