<script setup lang="ts">
import { computed } from 'vue'
import { ChevronsDownUp, ChevronsUpDown, ListChecks } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import BookSearchPanel from '@/components/workbench/BookSearchPanel.vue'
import OutlineTree from '@/components/workbench/OutlineTree.vue'
import { t } from '@/lib/i18n'
import { formatCount } from '@/presentation/format'
import type { HeadingLevel } from '@/types/recipe'
import type { BookSearchMatch, BookSearchViewState, WorkbenchLeftTab } from '@/types/search'
import type {
  AttachDirection,
  ChapterEntry,
  Diagnostic,
  OutlineRevealRequest,
  PlanPreview,
  TrashedChapter,
} from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    activeTab: WorkbenchLeftTab
    chapters: readonly ChapterEntry[]
    trashedChapters?: readonly TrashedChapter[]
    diagnostics: readonly Diagnostic[]
    selectedChapterId: string | null
    selectedChapterIds: readonly string[]
    revealRequest?: OutlineRevealRequest | null
    batchSelectMode?: boolean
    matchedNodeIds?: ReadonlySet<string> | null
    plan?: PlanPreview | null
    busy?: boolean
    searchState: BookSearchViewState
    deleteChapters?: (chapterIds: string[]) => Promise<boolean> | void
    revertChapter?: (chapterId: string) => Promise<boolean> | void
    restoreChapters?: (chapterIds: string[]) => Promise<boolean> | void
    emptyTrash?: () => Promise<boolean> | void
    replaceBookAll?: () => Promise<boolean>
  }>(),
  {
    trashedChapters: () => [],
    revealRequest: null,
    batchSelectMode: false,
    matchedNodeIds: null,
    plan: null,
    busy: false,
    deleteChapters: undefined,
    revertChapter: undefined,
    restoreChapters: undefined,
    emptyTrash: undefined,
    replaceBookAll: undefined,
  },
)

const emit = defineEmits<{
  'update:activeTab': [tab: WorkbenchLeftTab]
  select: [chapterId: string]
  'toggle-multi': [chapterId: string]
  'range-select': [chapterId: string]
  'clear-multi': []
  'toggle-batch-select': []
  'merge-selected': []
  'edit-chapter': [chapterId: string, title: string | null, level: HeadingLevel | null]
  'view-diff': [chapterId: string]
  'attach-chapter': [chapterId: string, direction: AttachDirection]
  'update:searchQuery': [value: string]
  'update:searchMatchCase': [value: boolean]
  'update:searchRegex': [value: boolean]
  'update:searchReplaceOpen': [value: boolean]
  'update:searchReplaceText': [value: string]
  'toggle-search-group': [chapterId: string]
  'toggle-all-search-groups': []
  'select-search-match': [match: BookSearchMatch]
  'replace-search-chapter': [chapterId: string]
  'replace-search-match': [match: BookSearchMatch]
}>()

const searchBadge = computed(() => {
  const res = props.searchState.result
  if (!res || !props.searchState.query || res.returnedMatches === 0) return ''
  return res.truncated ? `${formatCount(res.returnedMatches)}+` : formatCount(res.totalMatches)
})

const hasSearchGroups = computed(() => (props.searchState.result?.groups.length ?? 0) > 0)

const allGroupsCollapsed = computed(() => {
  const groups = props.searchState.result?.groups ?? []
  return (
    groups.length > 0 && groups.every((g) => props.searchState.collapsedChapterIds.has(g.chapterId))
  )
})
</script>

<template>
  <aside
    data-testid="workbench-left-pane"
    class="flex min-h-0 w-(--layout-list-width) shrink-0 flex-col border-r border-border bg-surface-0"
  >
    <div
      class="flex h-11 shrink-0 items-stretch justify-between gap-2 border-b border-border bg-card/85 px-2"
    >
      <div
        role="tablist"
        :aria-label="t('workbench.leftPane.tabsAria')"
        class="flex items-stretch gap-1"
      >
        <button
          type="button"
          role="tab"
          :aria-selected="activeTab === 'outline'"
          data-testid="left-pane-tab-outline"
          :class="[
            'relative inline-flex h-full cursor-pointer items-center px-2 text-caption transition-[color] duration-150 outline-none after:pointer-events-none after:absolute after:inset-x-1.5 after:bottom-0 after:h-0.5 after:rounded-full after:transition-[background-color,opacity] after:duration-150 focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:ring-inset',
            activeTab === 'outline'
              ? 'font-semibold text-foreground after:bg-tone-brand-solid'
              : 'font-medium text-muted-foreground hover:text-foreground after:bg-transparent',
          ]"
          @click="emit('update:activeTab', 'outline')"
        >
          {{ t('workbench.outline.title') }}
        </button>

        <button
          type="button"
          role="tab"
          :aria-selected="activeTab === 'search'"
          data-testid="left-pane-tab-search"
          :class="[
            'relative inline-flex h-full cursor-pointer items-center gap-1.5 px-2 text-caption transition-[color] duration-150 outline-none after:pointer-events-none after:absolute after:inset-x-1.5 after:bottom-0 after:h-0.5 after:rounded-full after:transition-[background-color,opacity] after:duration-150 focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:ring-inset',
            activeTab === 'search'
              ? 'font-semibold text-foreground after:bg-tone-brand-solid'
              : 'font-medium text-muted-foreground hover:text-foreground after:bg-transparent',
          ]"
          @click="emit('update:activeTab', 'search')"
        >
          <span>{{ t('workbench.search.tabLabel') }}</span>
          <span
            v-if="searchBadge"
            data-testid="left-pane-search-badge"
            class="inline-flex min-h-4 items-center justify-center rounded-sm bg-tone-brand-soft px-1 py-0.5 font-mono text-micro leading-3 text-tone-brand-fg tabular-nums"
          >
            <span class="leading-none text-box-cap">{{ searchBadge }}</span>
          </span>
        </button>
      </div>

      <div class="flex shrink-0 items-center gap-1">
        <AppButton
          v-if="activeTab === 'outline'"
          size="xs"
          :variant="batchSelectMode ? 'secondary' : 'ghost'"
          :aria-pressed="batchSelectMode"
          :aria-label="t('workbench.outline.batchSelectAria')"
          :title="t('workbench.outline.batchSelectAria')"
          data-testid="outline-batch-select-toggle"
          class="h-6.5 px-1.5"
          @click="emit('toggle-batch-select')"
        >
          <ListChecks class="size-3.5" aria-hidden="true" />
          <span>{{ t('workbench.outline.batchSelectBtn') }}</span>
        </AppButton>

        <AppButton
          v-else-if="hasSearchGroups"
          size="icon-xs"
          variant="ghost"
          :aria-label="
            allGroupsCollapsed ? t('workbench.search.expandAll') : t('workbench.search.collapseAll')
          "
          :title="
            allGroupsCollapsed ? t('workbench.search.expandAll') : t('workbench.search.collapseAll')
          "
          data-testid="book-search-toggle-all"
          class="size-6.5 text-muted-foreground hover:text-foreground"
          @click="emit('toggle-all-search-groups')"
        >
          <ChevronsUpDown v-if="allGroupsCollapsed" class="size-3.5" aria-hidden="true" />
          <ChevronsDownUp v-else class="size-3.5" aria-hidden="true" />
        </AppButton>
      </div>
    </div>

    <OutlineTree
      v-show="activeTab === 'outline'"
      class="min-h-0 flex-1 border-r-0"
      hide-title-row
      :chapters="chapters"
      :trashed-chapters="trashedChapters"
      :diagnostics="diagnostics"
      :selected-chapter-id="selectedChapterId"
      :selected-chapter-ids="selectedChapterIds"
      :reveal-request="revealRequest"
      :batch-select-mode="batchSelectMode"
      :matched-node-ids="matchedNodeIds"
      :plan="plan"
      :busy="busy"
      :delete-chapters="deleteChapters"
      :revert-chapter="revertChapter"
      :restore-chapters="restoreChapters"
      :empty-trash="emptyTrash"
      @select="emit('select', $event)"
      @toggle-multi="emit('toggle-multi', $event)"
      @range-select="emit('range-select', $event)"
      @clear-multi="emit('clear-multi')"
      @toggle-batch-select="emit('toggle-batch-select')"
      @merge-selected="emit('merge-selected')"
      @edit-chapter="(id, title, level) => emit('edit-chapter', id, title, level)"
      @view-diff="emit('view-diff', $event)"
      @attach-chapter="(id, dir) => emit('attach-chapter', id, dir)"
    />

    <BookSearchPanel
      v-show="activeTab === 'search'"
      :active="activeTab === 'search'"
      :search="searchState"
      :chapters="chapters"
      :replace-all="replaceBookAll"
      @update:query="emit('update:searchQuery', $event)"
      @update:match-case="emit('update:searchMatchCase', $event)"
      @update:regex="emit('update:searchRegex', $event)"
      @update:replace-open="emit('update:searchReplaceOpen', $event)"
      @update:replace-text="emit('update:searchReplaceText', $event)"
      @toggle-group="emit('toggle-search-group', $event)"
      @select-match="emit('select-search-match', $event)"
      @replace-chapter="emit('replace-search-chapter', $event)"
      @replace-match="emit('replace-search-match', $event)"
    />
  </aside>
</template>
