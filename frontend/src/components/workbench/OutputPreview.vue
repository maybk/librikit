<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue'
import { BookmarkPlus, ChevronDown, ChevronUp, Eye, Loader2, Play } from '@lucide/vue'
import { useVirtualizer, type VirtualItem } from '@tanstack/vue-virtual'
import AppButton from '@/components/base/button/AppButton.vue'
import InlineAlert from '@/components/common/InlineAlert.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import SaveRecipeDialog from '@/components/workbench/SaveRecipeDialog.vue'
import { t } from '@/lib/i18n'
import { formatBytes, formatCount } from '@/presentation/format'
import type { OutputPreviewTarget, PlanPreview } from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    plan?: PlanPreview | null
    blockingMessage?: string | null
    canExecute: boolean
    executing?: boolean
    defaultRecipeName?: string
    saveRecipe?: (name: string) => Promise<boolean>
  }>(),
  {
    plan: null,
    blockingMessage: null,
    executing: false,
    defaultRecipeName: '',
    saveRecipe: undefined,
  },
)

const emit = defineEmits<{
  execute: []
  'preview-file': [target: OutputPreviewTarget]
}>()

const expanded = ref(false)
const saveDialogOpen = ref(false)
const listScrollRef = useTemplateRef<HTMLElement>('listScrollRef')

const openSaveDialog = () => {
  saveDialogOpen.value = true
}

const plannedRows = computed(() =>
  (props.plan?.files ?? []).map((file) => {
    const idx = file.fileName.lastIndexOf('/')
    const titleRange =
      file.firstTitle && file.lastTitle && file.firstTitle !== file.lastTitle
        ? `${file.firstTitle} ~ ${file.lastTitle}`
        : file.firstTitle || ''
    return {
      key: `${file.isToc ? 'toc' : 'seg'}-${file.index}-${file.fileName}`,
      file,
      dir: idx < 0 ? '' : file.fileName.slice(0, idx + 1),
      base: idx < 0 ? file.fileName : file.fileName.slice(idx + 1),
      titleRange,
      hasSubtitle: Boolean(titleRange && !file.isToc),
    }
  }),
)

const rowVirtualizer = useVirtualizer(
  computed(() => {
    const scrollEl = listScrollRef.value
    return {
      count: expanded.value ? plannedRows.value.length : 0,
      getScrollElement: () => scrollEl,
      estimateSize: (i: number) => (plannedRows.value[i]?.hasSubtitle ? 50 : 38),
      overscan: 8,
      initialRect: { width: 640, height: 224 },
    }
  }),
)

const virtualPlannedRows = computed(() => {
  const rows: Array<{ vRow: VirtualItem; row: (typeof plannedRows.value)[number] }> = []
  for (const vRow of rowVirtualizer.value.getVirtualItems()) {
    const row = plannedRows.value[vRow.index]
    if (row) rows.push({ vRow, row })
  }
  return rows
})
</script>

<template>
  <footer data-testid="workbench-output-preview" class="shrink-0 border-t border-border bg-card/90">
    <div v-if="blockingMessage" class="px-4 pt-2.5">
      <InlineAlert tone="danger" :message="blockingMessage" data-testid="output-blocking-alert" />
    </div>

    <div
      v-if="expanded && plan && plan.files.length > 0"
      data-testid="output-planned-file-list"
      class="border-b border-border-subtle bg-surface-0/75 px-4 py-2"
    >
      <div class="mb-1.5 flex items-center justify-between gap-3 text-micro text-muted-foreground">
        <span class="shrink-0">{{ t('workbench.outputBar.outputDirLabel') }}:</span>
        <span class="truncate font-mono">{{ plan.outputDir }}</span>
      </div>
      <div ref="listScrollRef" class="max-h-56 overflow-y-auto text-caption">
        <div class="relative w-full" :style="{ height: `${rowVirtualizer.getTotalSize()}px` }">
          <div
            v-for="{
              vRow,
              row: { key, file, dir, base, titleRange, hasSubtitle },
            } in virtualPlannedRows"
            :key="key"
            :data-testid="`output-planned-row-${file.isToc ? 'toc' : file.index}`"
            class="absolute left-0 top-0 flex w-full items-center justify-between gap-3 border-b border-border-subtle py-1.5"
            :style="{
              height: `${vRow.size}px`,
              transform: `translateY(${vRow.start}px)`,
            }"
          >
            <div class="min-w-0 flex-1 space-y-0.5">
              <div class="flex min-w-0 items-center gap-2">
                <span class="truncate font-mono text-foreground" :title="file.fileName">
                  <span v-if="dir" class="text-muted-foreground">{{ dir }}</span>{{ base }}
                </span>
                <StatusBadge v-if="file.isToc" tone="brand" size="xs">
                  {{ t('workbench.outputBar.tocBadge') }}
                </StatusBadge>
                <StatusBadge
                  v-else-if="file.subPartTotal && file.subPartTotal > 1"
                  tone="info"
                  size="xs"
                  mono
                >
                  {{
                    t('workbench.outputBar.subPartBadge', {
                      index: String(file.subPartIndex ?? 1),
                      total: String(file.subPartTotal),
                    })
                  }}
                </StatusBadge>
              </div>
              <div
                v-if="hasSubtitle"
                class="truncate text-micro text-muted-foreground"
                :title="titleRange"
              >
                {{ titleRange }}
              </div>
            </div>

            <div
              class="flex shrink-0 items-center gap-2.5 text-micro text-muted-foreground tabular-nums"
            >
              <span v-if="!file.isToc">
                {{ t('workbench.outputBar.chaptersSpan', { count: formatCount(file.chapters) }) }}
              </span>
              <span class="w-16 text-right font-mono">{{ formatBytes(file.estimatedLen) }}</span>
              <AppButton
                type="button"
                variant="ghost"
                size="xs"
                :aria-label="t('workbench.outputBar.previewFileAria', { name: file.fileName })"
                :data-testid="`output-preview-btn-${file.isToc ? 'toc' : file.index}`"
                class="h-6 px-2 text-tone-brand-fg"
                @click="
                  emit('preview-file', {
                    fileIndex: file.index,
                    isToc: Boolean(file.isToc),
                  })
                "
              >
                <Eye class="size-3" aria-hidden="true" />
                <span>{{ t('workbench.outputBar.previewFileBtn') }}</span>
              </AppButton>
            </div>
          </div>
        </div>
      </div>
    </div>

    <div class="flex flex-wrap items-center justify-between gap-3 px-4 py-2.5">
      <div class="flex min-w-0 items-center gap-2.5 text-caption">
        <span class="font-medium text-foreground tabular-nums">
          {{
            plan
              ? t('workbench.outputBar.summary', {
                  count: formatCount(plan.files.length),
                  size: formatBytes(plan.totalBytes),
                })
              : t('workbench.outputBar.noPlan')
          }}
        </span>
        <AppButton
          v-if="plan && plan.files.length > 0"
          type="button"
          variant="ghost"
          size="xs"
          data-testid="output-expand-files"
          @click="expanded = !expanded"
        >
          <ChevronDown v-if="expanded" class="size-3.5" aria-hidden="true" />
          <ChevronUp v-else class="size-3.5" aria-hidden="true" />
          <span>
            {{
              expanded ? t('workbench.outputBar.collapseList') : t('workbench.outputBar.expandList')
            }}
          </span>
        </AppButton>
      </div>

      <div class="flex shrink-0 items-center gap-2">
        <AppButton
          type="button"
          variant="outline"
          size="sm"
          data-testid="workbench-save-recipe-btn"
          @click="openSaveDialog"
        >
          <BookmarkPlus class="size-3.5" aria-hidden="true" />
          <span>{{ t('workbench.outputBar.saveAsRecipe') }}</span>
        </AppButton>

        <AppButton
          type="button"
          size="sm"
          :disabled="!canExecute"
          data-testid="workbench-execute-btn"
          @click="emit('execute')"
        >
          <Loader2 v-if="executing" class="size-3.5 motion-safe:animate-spin" aria-hidden="true" />
          <Play v-else class="size-3.5" aria-hidden="true" />
          <span>
            {{ executing ? t('workbench.outputBar.executing') : t('workbench.outputBar.execute') }}
          </span>
        </AppButton>
      </div>
    </div>

    <SaveRecipeDialog
      v-model:open="saveDialogOpen"
      :default-name="defaultRecipeName"
      :save-recipe="saveRecipe"
    />
  </footer>
</template>
