<script setup lang="ts">
import { computed, useTemplateRef } from 'vue'
import { ChevronDown, ChevronRight, Replace, ReplaceAll } from '@lucide/vue'
import { useVirtualizer, type VirtualItem } from '@tanstack/vue-virtual'
import AppButton from '@/components/base/button/AppButton.vue'
import { buildSearchMatchKey, createSearchReplacementPreviewer } from '@/domain/workbench'
import { t } from '@/lib/i18n'
import { formatChapterTitle, formatCount } from '@/presentation/format'
import type { BookSearchChapterGroup, BookSearchMatch } from '@/types/search'
import type { ChapterEntry } from '@/types/workbench'

type FlatSearchRow =
  | {
      kind: 'group'
      key: string
      group: BookSearchChapterGroup
      title: string
      collapsed: boolean
    }
  | {
      kind: 'match'
      key: string
      match: BookSearchMatch
    }

const GROUP_ROW_HEIGHT = 32
const MATCH_ROW_HEIGHT = 42

const props = withDefaults(
  defineProps<{
    groups: readonly BookSearchChapterGroup[]
    chapters: readonly ChapterEntry[]
    collapsedChapterIds: ReadonlySet<string>
    activeMatchKey: string | null
    replaceOpen?: boolean
    query?: string
    replaceText?: string
    matchCase?: boolean
    regex?: boolean
    replacing?: boolean
  }>(),
  {
    replaceOpen: false,
    query: '',
    replaceText: '',
    matchCase: false,
    regex: false,
    replacing: false,
  },
)

const emit = defineEmits<{
  'toggle-group': [chapterId: string]
  'select-match': [match: BookSearchMatch]
  'replace-chapter': [chapterId: string]
  'replace-match': [match: BookSearchMatch]
}>()

const scrollRef = useTemplateRef<HTMLElement>('scrollRef')

const chapterById = computed(() => new Map(props.chapters.map((ch) => [ch.id, ch])))

const flatRows = computed<FlatSearchRow[]>(() => {
  const rows: FlatSearchRow[] = []
  for (const group of props.groups) {
    const collapsed = props.collapsedChapterIds.has(group.chapterId)
    const ch = chapterById.value.get(group.chapterId)
    rows.push({
      kind: 'group',
      key: `group:${group.chapterId}`,
      group,
      title: formatChapterTitle(ch, group.chapterTitle),
      collapsed,
    })
    if (!collapsed) {
      for (const match of group.matches) {
        rows.push({
          kind: 'match',
          key: buildSearchMatchKey(match.chapterId, match.line, match.matchCol),
          match,
        })
      }
    }
  }
  return rows
})

const matchRowIndices = computed<number[]>(() => {
  const indices: number[] = []
  const list = flatRows.value
  for (let i = 0; i < list.length; i += 1) {
    if (list[i]?.kind === 'match') indices.push(i)
  }
  return indices
})

const rowVirtualizer = useVirtualizer(
  computed(() => ({
    count: flatRows.value.length,
    getScrollElement: () => scrollRef.value,
    estimateSize: (index) =>
      flatRows.value[index]?.kind === 'group' ? GROUP_ROW_HEIGHT : MATCH_ROW_HEIGHT,
    getItemKey: (index) => flatRows.value[index]?.key ?? index,
    overscan: 12,
  })),
)

const replacementPreviewer = computed(() =>
  props.replaceOpen && props.query
    ? createSearchReplacementPreviewer(props.query, props.replaceText, props.matchCase, props.regex)
    : null,
)

const virtualRows = computed(() => {
  const out: Array<{ vRow: VirtualItem; row: FlatSearchRow; preview: string | null }> = []
  const previewer = replacementPreviewer.value
  for (const vRow of rowVirtualizer.value.getVirtualItems()) {
    const row = flatRows.value[vRow.index]
    if (!row) continue
    const preview = row.kind === 'match' && previewer ? previewer(row.match.match) : null
    out.push({ vRow, row, preview })
  }
  return out
})

const handleListKeydown = (e: KeyboardEvent) => {
  if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
  const indices = matchRowIndices.value
  if (indices.length === 0) return
  e.preventDefault()

  const curFlatIdx = props.activeMatchKey
    ? flatRows.value.findIndex((r) => r.kind === 'match' && r.key === props.activeMatchKey)
    : -1
  const curPos = curFlatIdx >= 0 ? indices.indexOf(curFlatIdx) : -1
  const delta = e.key === 'ArrowDown' ? 1 : -1
  const nextPos =
    curPos < 0
      ? delta > 0
        ? 0
        : indices.length - 1
      : Math.max(0, Math.min(indices.length - 1, curPos + delta))
  const nextFlatIdx = indices[nextPos]!
  const target = flatRows.value[nextFlatIdx]
  if (target && target.kind === 'match') {
    rowVirtualizer.value.scrollToIndex(nextFlatIdx, { align: 'auto' })
    emit('select-match', target.match)
  }
}
</script>

<template>
  <div
    ref="scrollRef"
    role="region"
    :aria-label="t('workbench.search.resultsAria')"
    tabindex="0"
    data-testid="book-search-results"
    class="min-h-0 flex-1 overflow-y-auto p-1.5 outline-none focus-visible:ring-2 focus-visible:ring-ring/60 focus-visible:ring-inset"
    @keydown="handleListKeydown"
  >
    <div class="relative w-full" :style="{ height: `${rowVirtualizer.getTotalSize()}px` }">
      <div
        v-for="{ vRow, row, preview } in virtualRows"
        :key="row.key"
        class="absolute top-0 left-0 w-full"
        :style="{ transform: `translateY(${vRow.start}px)` }"
      >
        <div
          v-if="row.kind === 'group'"
          class="group flex h-8 w-full items-center gap-0.5 rounded-md pr-1 transition-colors hover:bg-muted/65"
        >
          <button
            type="button"
            :aria-expanded="!row.collapsed"
            :data-testid="`book-search-group-${row.group.chapterId}`"
            class="flex h-full min-w-0 flex-1 cursor-pointer items-center gap-1.5 rounded-md px-2 text-left text-caption font-medium text-foreground focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none"
            @click="emit('toggle-group', row.group.chapterId)"
          >
            <ChevronRight
              v-if="row.collapsed"
              class="size-3.5 shrink-0 text-muted-foreground"
              aria-hidden="true"
            />
            <ChevronDown
              v-else
              class="size-3.5 shrink-0 text-muted-foreground"
              aria-hidden="true"
            />
            <span class="min-w-0 flex-1 truncate" :title="row.title">{{ row.title }}</span>
            <span
              class="inline-flex min-h-5 shrink-0 items-center rounded-sm bg-muted px-1.5 py-0.5 font-mono text-micro leading-4 text-muted-foreground tabular-nums"
            >
              <span class="leading-none text-box-cap">
                {{
                  row.group.totalInBook > row.group.matches.length
                    ? `${formatCount(row.group.matches.length)}/${formatCount(row.group.totalInBook)}`
                    : formatCount(row.group.totalInBook)
                }}
              </span>
            </span>
          </button>

          <AppButton
            v-if="replaceOpen"
            type="button"
            size="icon-xs"
            variant="ghost"
            :disabled="replacing"
            :aria-label="t('workbench.search.replaceChapterAria')"
            :title="t('workbench.search.replaceChapterAria')"
            :data-testid="`book-search-replace-chapter-${row.group.chapterId}`"
            class="size-6 shrink-0 text-muted-foreground opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100 hover:text-foreground focus-visible:opacity-100"
            @click="emit('replace-chapter', row.group.chapterId)"
          >
            <ReplaceAll class="size-3.5" aria-hidden="true" />
          </AppButton>
        </div>

        <div
          v-else
          :class="[
            'group flex h-10 w-full items-center gap-1 rounded-md pr-1 pl-5 transition-colors',
            activeMatchKey === row.key
              ? 'bg-tone-brand-soft/80 text-foreground'
              : 'text-muted-foreground hover:bg-muted/50 hover:text-foreground',
          ]"
        >
          <button
            type="button"
            :data-testid="`book-search-match-${row.match.chapterId}-${row.match.line}-${row.match.matchCol}`"
            :data-active="activeMatchKey === row.key ? 'true' : undefined"
            :title="`${row.match.before}${row.match.match}${row.match.after}`"
            class="flex h-full min-w-0 flex-1 cursor-pointer items-center gap-2 rounded-md pr-1 text-left focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none"
            @click="emit('select-match', row.match)"
          >
            <span
              v-if="row.match.inTitle"
              class="shrink-0 rounded-sm bg-tone-brand-soft px-1 py-0.5 text-micro font-medium text-tone-brand-fg"
            >
              {{ t('workbench.search.titleBadge') }}
            </span>
            <span
              v-else
              class="min-w-9 shrink-0 text-right font-mono text-micro text-muted-foreground/80 tabular-nums"
            >
              {{ `L${row.match.line + 1}` }}
            </span>

            <span class="min-w-0 flex-1 truncate py-0.5 text-caption text-foreground">
              <span>{{ row.match.before }}</span>
              <template v-if="preview !== null">
                <del
                  class="rounded-xs bg-tone-danger-soft px-0.5 font-medium text-tone-danger-fg line-through decoration-tone-danger-fg/70"
                  >{{ row.match.match }}</del
                ><ins
                  v-if="preview !== ''"
                  class="ml-0.5 rounded-xs bg-tone-success-soft px-0.5 font-medium text-tone-success-fg no-underline"
                  >{{ preview }}</ins
                >
              </template>
              <mark v-else class="search-mark search-mark-compact font-medium">{{
                row.match.match
              }}</mark>
              <span>{{ row.match.after }}</span>
            </span>
          </button>

          <AppButton
            v-if="replaceOpen"
            type="button"
            size="icon-xs"
            variant="ghost"
            :disabled="replacing"
            :aria-label="t('workbench.search.replaceMatchAria')"
            :title="t('workbench.search.replaceMatchAria')"
            :data-testid="`book-search-replace-match-${row.match.chapterId}-${row.match.line}-${row.match.matchCol}`"
            class="size-6 shrink-0 text-muted-foreground opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100 hover:text-foreground focus-visible:opacity-100"
            @click="emit('replace-match', row.match)"
          >
            <Replace class="size-3.5" aria-hidden="true" />
          </AppButton>
        </div>
      </div>
    </div>
  </div>
</template>
