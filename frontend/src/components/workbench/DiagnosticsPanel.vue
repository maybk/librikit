<script setup lang="ts">
import { computed, ref } from 'vue'
import { ChevronDown, ChevronUp, CornerLeftUp, EyeOff, RotateCcw, X } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import {
  collectSuspiciousChapterIds,
  filterActiveDiagnostics,
  groupDiagnostics,
} from '@/domain/workbench'
import { t } from '@/lib/i18n'
import {
  diagnosticSeverityTone,
  formatDiagnosticCodeTitle,
  formatDiagnosticDetail,
} from '@/presentation/diagnostics'
import { formatChapterTitle } from '@/presentation/format'
import type { ChapterEntry, Diagnostic, DiagnosticSeverity } from '@/types/workbench'

const DEFAULT_VISIBLE_ITEMS = 8

interface DisplayDiagnosticItem {
  key: string
  code: string
  nodeId: string | null
  chapterIndex: number | null
  chapterLabel: string | null
  showChapterLabel: boolean
  detail: string
  line: number | null
  isActive: boolean
}

interface DisplayDiagnosticGroup {
  code: string
  severity: DiagnosticSeverity
  totalCount: number
  hiddenCount: number
  expanded: boolean
  items: DisplayDiagnosticItem[]
}

const props = withDefaults(
  defineProps<{
    diagnostics: readonly Diagnostic[]
    ignoredCodes: readonly string[]
    chapters?: readonly ChapterEntry[]
    selectedChapterId?: string | null
  }>(),
  {
    chapters: () => [],
    selectedChapterId: null,
  },
)

const emit = defineEmits<{
  'jump-chapter': [chapterId: string, line: number | null]
  'ignore-code': [code: string]
  'restore-ignored': []
  'attach-all-suspicious': [chapterIds: string[]]
  close: []
}>()

const expandedCodes = ref<ReadonlySet<string>>(new Set())

const ignoredSet = computed(() => new Set(props.ignoredCodes))
const activeDiagnostics = computed(() =>
  filterActiveDiagnostics(props.diagnostics, ignoredSet.value),
)
const suspiciousIds = computed(() => collectSuspiciousChapterIds(activeDiagnostics.value))

const chapterMetaById = computed(() => {
  const map = new Map<string, { index: number; label: string }>()
  props.chapters.forEach((chapter, idx) => {
    map.set(chapter.id, { index: idx + 1, label: formatChapterTitle(chapter) })
  })
  return map
})

const displayGroups = computed<DisplayDiagnosticGroup[]>(() =>
  groupDiagnostics(activeDiagnostics.value).map((group) => {
    const expanded = expandedCodes.value.has(group.code)
    const slice = expanded ? group.items : group.items.slice(0, DEFAULT_VISIBLE_ITEMS)
    const items: DisplayDiagnosticItem[] = slice.map((item, idx) => {
      const detail = formatDiagnosticDetail(item)
      const meta = item.nodeId ? (chapterMetaById.value.get(item.nodeId) ?? null) : null
      return {
        key: `${item.code}-${item.nodeId ?? ''}-${item.line}-${idx}`,
        code: item.code,
        nodeId: meta ? (item.nodeId ?? null) : null,
        chapterIndex: meta?.index ?? null,
        chapterLabel: meta?.label ?? null,
        showChapterLabel: Boolean(meta && !detail.includes(meta.label)),
        detail,
        line: item.line >= 0 ? item.line : null,
        isActive: Boolean(meta && item.nodeId === props.selectedChapterId),
      }
    })
    return {
      code: group.code,
      severity: group.severity,
      totalCount: group.items.length,
      hiddenCount: Math.max(0, group.items.length - DEFAULT_VISIBLE_ITEMS),
      expanded,
      items,
    }
  }),
)

const toggleExpand = (code: string) => {
  const next = new Set(expandedCodes.value)
  if (next.has(code)) {
    next.delete(code)
  } else {
    next.add(code)
  }
  expandedCodes.value = next
}
</script>

<template>
  <section
    data-testid="workbench-diagnostics-panel"
    class="max-h-64 shrink-0 overflow-y-auto border-b border-border bg-surface-0 px-4 py-3"
  >
    <div class="mb-2.5 flex items-center justify-between gap-2">
      <div class="flex items-center gap-2">
        <h3 class="text-caption font-semibold text-foreground">
          {{ t('diagnostics.panelTitle') }}
        </h3>
        <AppButton
          v-if="ignoredCodes.length > 0"
          type="button"
          size="xs"
          variant="ghost"
          data-testid="diagnostics-restore-ignored"
          class="text-muted-foreground hover:text-foreground"
          @click="emit('restore-ignored')"
        >
          <RotateCcw class="size-3" aria-hidden="true" />
          <span>{{ t('diagnostics.restoreIgnored', { count: String(ignoredCodes.length) }) }}</span>
        </AppButton>
      </div>
      <AppButton
        type="button"
        variant="ghost"
        size="icon-xs"
        :aria-label="t('common.close')"
        @click="emit('close')"
      >
        <X class="size-3.5" aria-hidden="true" />
      </AppButton>
    </div>

    <div
      v-if="displayGroups.length === 0"
      class="py-3 text-center text-caption text-muted-foreground"
    >
      {{
        ignoredCodes.length > 0 && diagnostics.length > 0
          ? t('diagnostics.allIgnoredEmpty')
          : t('diagnostics.empty')
      }}
    </div>

    <div v-else class="space-y-2.5">
      <div
        v-for="group in displayGroups"
        :key="group.code"
        class="rounded-lg border border-border bg-card p-2.5"
      >
        <div class="mb-1.5 flex flex-wrap items-center justify-between gap-2">
          <div class="flex items-center gap-2">
            <StatusBadge :tone="diagnosticSeverityTone(group.severity)" dot>
              {{ formatDiagnosticCodeTitle(group.code) }}
            </StatusBadge>
            <span
              :data-testid="`diagnostic-group-count-${group.code}`"
              class="text-micro text-muted-foreground tabular-nums"
            >
              {{ t('diagnostics.itemCount', { count: String(group.totalCount) }) }}
            </span>
          </div>

          <div class="flex items-center gap-1.5">
            <AppButton
              v-if="group.code === 'outline.suspicious_title' && suspiciousIds.length > 0"
              size="xs"
              variant="outline"
              data-testid="diagnostics-attach-all-suspicious"
              @click="emit('attach-all-suspicious', suspiciousIds)"
            >
              <CornerLeftUp class="size-3" aria-hidden="true" />
              <span>{{ t('diagnostics.attachAllSuspicious') }}</span>
            </AppButton>
            <AppButton size="xs" variant="ghost" @click="emit('ignore-code', group.code)">
              <EyeOff class="size-3" aria-hidden="true" />
              <span>{{ t('diagnostics.ignoreCategory') }}</span>
            </AppButton>
          </div>
        </div>

        <div class="space-y-1">
          <template v-for="(item, idx) in group.items" :key="item.key">
            <button
              v-if="item.nodeId && item.chapterIndex !== null"
              type="button"
              :data-testid="`diagnostic-item-${item.code}-${idx}`"
              :class="[
                'flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg px-2 py-1 text-left text-caption transition-colors',
                item.isActive
                  ? 'bg-tone-brand-soft/65 text-foreground ring-1 ring-tone-brand-border/50'
                  : 'text-foreground hover:bg-muted/70',
              ]"
              @click="emit('jump-chapter', item.nodeId, item.line)"
            >
              <span class="flex min-w-0 flex-1 items-center gap-1.5">
                <span
                  v-if="item.showChapterLabel && item.chapterLabel"
                  class="max-w-44 shrink-0 truncate font-medium text-foreground"
                >
                  {{ item.chapterLabel }}
                </span>
                <span
                  :class="[
                    'min-w-0 flex-1 truncate',
                    item.showChapterLabel ? 'text-muted-foreground' : 'text-foreground',
                  ]"
                >
                  {{ item.detail }}
                </span>
              </span>
              <span
                class="flex shrink-0 items-center gap-1.5 font-mono text-micro text-muted-foreground tabular-nums"
              >
                <span v-if="item.line !== null">
                  {{ t('diagnostics.lineTag', { line: String(item.line + 1) }) }}
                </span>
                <span>
                  {{ t('diagnostics.chapterPosition', { index: String(item.chapterIndex) }) }}
                </span>
              </span>
            </button>

            <div
              v-else
              :data-testid="`diagnostic-static-${item.code}-${idx}`"
              class="flex w-full items-center justify-between gap-2 rounded-lg px-2 py-1 text-left text-caption text-muted-foreground"
            >
              <span class="min-w-0 flex-1 truncate">{{ item.detail }}</span>
            </div>
          </template>

          <button
            v-if="group.hiddenCount > 0"
            type="button"
            :data-testid="`diagnostics-toggle-expand-${group.code}`"
            class="mt-1 inline-flex cursor-pointer items-center gap-1 rounded-md px-2 py-1 text-micro font-medium text-tone-brand-fg transition-colors hover:bg-muted/60"
            @click="toggleExpand(group.code)"
          >
            <ChevronUp v-if="group.expanded" class="size-3" aria-hidden="true" />
            <ChevronDown v-else class="size-3" aria-hidden="true" />
            <span>
              {{
                group.expanded
                  ? t('diagnostics.collapseItems')
                  : t('diagnostics.expandMore', { count: String(group.hiddenCount) })
              }}
            </span>
          </button>
        </div>
      </div>
    </div>
  </section>
</template>
