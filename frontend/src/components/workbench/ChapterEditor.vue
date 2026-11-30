<script setup lang="ts">
import { computed } from 'vue'
import { AlertTriangle, Check, Loader2, Save } from '@lucide/vue'
import AppInput from '@/components/base/AppInput.vue'
import AppTextarea from '@/components/base/AppTextarea.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import { useDelayedLoading } from '@/composables/useDelayedLoading'
import { t } from '@/lib/i18n'
import { formatCount } from '@/presentation/format'
import type { DesktopPlatform } from '@/types/desktop'
import type { ChapterEditorStatus, ChapterEntry } from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    chapter: ChapterEntry | null
    hasTitleLine: boolean
    title: string
    body: string
    status: ChapterEditorStatus
    loading: boolean
    oversize: boolean
    error: string
    platform?: DesktopPlatform
  }>(),
  { platform: 'macos' },
)

const emit = defineEmits<{
  'update:title': [value: string]
  'update:body': [value: string]
  'save-now': []
  'switch-to-raw': []
}>()

const showSlowLoading = useDelayedLoading(() => props.loading)

const lineCount = computed(() => {
  if (!props.body) return 0
  return props.body.split('\n').length
})

const runeCount = computed(() => Array.from(props.body).length)

const shortcutHint = computed(() => (props.platform === 'macos' ? '⌘S' : 'Ctrl+S'))

const handleShortcutSave = (ev: KeyboardEvent) => {
  if ((ev.metaKey || ev.ctrlKey) && ev.key.toLowerCase() === 's') {
    ev.preventDefault()
    emit('save-now')
  }
}
</script>

<template>
  <div
    v-if="!chapter"
    class="flex min-h-0 flex-1 items-center justify-center px-6 text-center text-caption text-muted-foreground"
  >
    {{ t('workbench.preview.empty') }}
  </div>

  <div
    v-else-if="loading"
    class="flex min-h-0 flex-1 items-center justify-center text-muted-foreground"
  >
    <Loader2 v-if="showSlowLoading" class="size-5 motion-safe:animate-spin" aria-hidden="true" />
  </div>

  <div
    v-else-if="oversize"
    data-testid="chapter-editor-oversize"
    class="flex min-h-0 flex-1 items-center justify-center p-6"
  >
    <EmptyState
      :icon="AlertTriangle"
      :title="t('workbench.editor.oversizeTitle')"
      :description="t('workbench.editor.oversizeDesc')"
    >
      <template #actions>
        <AppButton
          size="sm"
          variant="outline"
          data-testid="editor-switch-to-raw"
          @click="emit('switch-to-raw')"
        >
          {{ t('workbench.editor.switchToRawBtn') }}
        </AppButton>
      </template>
    </EmptyState>
  </div>

  <div v-else data-testid="chapter-editor" class="flex min-h-0 flex-1 flex-col bg-background">
    <div class="flex min-h-0 flex-1 flex-col gap-3 p-4">
      <div v-if="hasTitleLine" class="shrink-0 space-y-1">
        <label
          for="chapter-editor-title-input"
          class="block text-micro font-medium text-muted-foreground"
        >
          {{ t('workbench.editor.titleLabel') }}
        </label>
        <AppInput
          id="chapter-editor-title-input"
          :model-value="title"
          size="sm"
          :placeholder="t('workbench.editor.titlePlaceholder')"
          data-testid="chapter-editor-title"
          @update:model-value="emit('update:title', String($event))"
          @keydown="handleShortcutSave"
          @blur="emit('save-now')"
        />
      </div>

      <div class="flex min-h-0 flex-1 flex-col space-y-1">
        <label
          for="chapter-editor-body-input"
          class="block shrink-0 text-micro font-medium text-muted-foreground"
        >
          {{ t('workbench.editor.bodyLabel') }}
        </label>
        <AppTextarea
          id="chapter-editor-body-input"
          :model-value="body"
          resize="none"
          :placeholder="t('workbench.editor.bodyPlaceholder')"
          data-testid="chapter-editor-body"
          class="h-full min-h-0 flex-1 px-3.5 py-3 text-body leading-7"
          @update:model-value="emit('update:body', String($event))"
          @keydown="handleShortcutSave"
          @blur="emit('save-now')"
        />
      </div>
    </div>

    <div
      data-testid="chapter-editor-status-bar"
      class="flex h-9 shrink-0 items-center justify-between gap-3 border-t border-border bg-card/70 px-4 text-micro text-muted-foreground tabular-nums"
    >
      <div class="flex items-center gap-2.5">
        <span>{{ t('workbench.editor.linesCount', { count: formatCount(lineCount) }) }}</span>
        <span aria-hidden="true">·</span>
        <span>{{ t('workbench.editor.runesCount', { count: formatCount(runeCount) }) }}</span>
      </div>

      <div class="flex items-center gap-2">
        <span
          v-if="status === 'saving'"
          data-testid="editor-status-saving"
          class="inline-flex items-center gap-1 text-muted-foreground"
        >
          <Loader2 class="size-3 motion-safe:animate-spin" aria-hidden="true" />
          <span>{{ t('workbench.editor.statusSaving') }}</span>
        </span>
        <span
          v-else-if="status === 'saved'"
          data-testid="editor-status-saved"
          class="inline-flex items-center gap-1 text-tone-success-fg"
        >
          <Check class="size-3" aria-hidden="true" />
          <span>{{ t('workbench.editor.statusSaved') }}</span>
        </span>
        <span
          v-else-if="status === 'dirty'"
          data-testid="editor-status-dirty"
          class="text-tone-warning-fg"
        >
          {{ t('workbench.editor.statusDirty') }}
        </span>
        <span
          v-else-if="status === 'error'"
          data-testid="editor-status-error"
          :title="error || undefined"
          class="max-w-52 truncate text-tone-danger-fg"
        >
          {{ error || t('workbench.editor.statusError') }}
        </span>

        <AppButton
          v-if="status === 'dirty' || status === 'error'"
          type="button"
          size="xs"
          variant="outline"
          data-testid="chapter-editor-save-btn"
          class="h-6 px-2 text-micro"
          @click="emit('save-now')"
        >
          <Save class="size-3" aria-hidden="true" />
          <span>
            {{
              status === 'error'
                ? t('workbench.editor.retrySave')
                : `${t('workbench.editor.saveNowBtn')} (${shortcutHint})`
            }}
          </span>
        </AppButton>
      </div>
    </div>
  </div>
</template>
