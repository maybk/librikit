<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'
import { useEventListener } from '@vueuse/core'
import { Pin, PinOff, RotateCcw, X } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import ReadingThemeGrid from '@/components/workbench/ReadingThemeGrid.vue'
import ReadingTypographyControls from '@/components/workbench/ReadingTypographyControls.vue'
import { createDefaultReadingSettings } from '@/domain/settings'
import { t } from '@/lib/i18n'
import type { ReadingSettings, ReadingSettingsPatch } from '@/types/settings'

const props = defineProps<{
  reading: ReadingSettings
  open: boolean
  pinned: boolean
}>()

const emit = defineEmits<{
  'update:reading': [patch: ReadingSettingsPatch]
  'update:pinned': [value: boolean]
  close: []
}>()

const drawerRef = useTemplateRef<HTMLElement>('drawerRef')
const isVisible = computed(() => props.pinned || props.open)

// 未钉住悬浮展开时，支持轻点正文任意区域立即收起，不设全屏遮罩以免拦住正文滚轮预览。
useEventListener(typeof window === 'undefined' ? undefined : window, 'pointerdown', (e: Event) => {
  if (props.pinned || !props.open) return
  const target = e.target
  if (!(target instanceof Node)) return
  if (drawerRef.value?.contains(target)) return
  if (target instanceof Element && target.closest('[data-testid="focus-dock-settings"]')) return
  emit('close')
})

const isAllDefault = computed(() => {
  const def = createDefaultReadingSettings()
  return (
    props.reading.theme === def.theme &&
    props.reading.fontFamily === def.fontFamily &&
    props.reading.fontSize === def.fontSize &&
    props.reading.lineHeight === def.lineHeight &&
    props.reading.contentWidth === def.contentWidth &&
    props.reading.firstLineIndent === def.firstLineIndent
  )
})

const handleResetAll = () => {
  const def = createDefaultReadingSettings()
  emit('update:reading', {
    theme: def.theme,
    fontFamily: def.fontFamily,
    fontSize: def.fontSize,
    lineHeight: def.lineHeight,
    contentWidth: def.contentWidth,
    firstLineIndent: def.firstLineIndent,
  })
}
</script>

<template>
  <aside
    ref="drawerRef"
    data-testid="focus-settings-drawer"
    :data-pinned="pinned ? 'true' : 'false'"
    :data-open="isVisible ? 'true' : 'false'"
    :aria-hidden="!isVisible"
    :class="[
      'flex h-full w-(--layout-rail-width) shrink-0 flex-col border-l border-border text-foreground',
      pinned
        ? 'relative z-20 bg-card/75'
        : [
            'absolute inset-y-0 right-0 z-30 bg-card/95 shadow-[var(--shadow-overlay)] backdrop-blur-md transition-[transform,opacity] duration-200 ease-(--ease-out-kit)',
            isVisible
              ? 'pointer-events-auto translate-x-0 opacity-100'
              : 'pointer-events-none translate-x-full opacity-0',
          ],
    ]"
  >
    <div
      class="flex h-11 shrink-0 items-center justify-between gap-2 border-b border-border-subtle px-3.5"
    >
      <span class="truncate text-caption font-semibold text-foreground">
        {{ t('workbench.preview.focusSettingsTitle') }}
      </span>
      <div class="flex shrink-0 items-center gap-1">
        <AppButton
          type="button"
          variant="ghost"
          size="icon-xs"
          :aria-pressed="pinned"
          :aria-label="
            pinned
              ? t('workbench.preview.focusSettingsUnpin')
              : t('workbench.preview.focusSettingsPin')
          "
          :title="
            pinned
              ? t('workbench.preview.focusSettingsUnpin')
              : t('workbench.preview.focusSettingsPin')
          "
          data-testid="focus-settings-pin"
          :class="
            pinned
              ? 'bg-tone-brand-soft text-tone-brand-fg'
              : 'text-muted-foreground hover:text-foreground'
          "
          @click="emit('update:pinned', !pinned)"
        >
          <PinOff v-if="pinned" class="size-3.5" aria-hidden="true" />
          <Pin v-else class="size-3.5" aria-hidden="true" />
        </AppButton>

        <AppButton
          v-if="!pinned"
          type="button"
          variant="ghost"
          size="icon-xs"
          :aria-label="t('common.close')"
          :title="t('common.close')"
          data-testid="focus-settings-close"
          class="text-muted-foreground hover:text-foreground"
          @click="emit('close')"
        >
          <X class="size-3.5" aria-hidden="true" />
        </AppButton>
      </div>
    </div>

    <div class="min-h-0 flex-1 space-y-5 overflow-y-auto p-3.5">
      <section class="space-y-2">
        <h3 class="text-caption font-semibold text-muted-foreground">
          {{ t('settings.reading.themeLabel') }}
        </h3>
        <ReadingThemeGrid
          :columns="2"
          :model-value="reading.theme"
          @update:model-value="emit('update:reading', { theme: $event })"
        />
      </section>

      <div class="h-px bg-border-subtle" aria-hidden="true" />

      <section>
        <ReadingTypographyControls
          compact
          :show-reset="false"
          :reading="reading"
          @update="emit('update:reading', $event)"
        />
      </section>
    </div>

    <div class="flex shrink-0 items-center justify-end border-t border-border-subtle px-3.5 py-2.5">
      <AppButton
        type="button"
        variant="ghost"
        size="xs"
        :disabled="isAllDefault"
        data-testid="focus-settings-reset"
        class="text-muted-foreground hover:text-foreground"
        @click="handleResetAll"
      >
        <RotateCcw class="size-3" aria-hidden="true" />
        <span>{{ t('settings.reading.resetBtn') }}</span>
      </AppButton>
    </div>
  </aside>
</template>
