<script setup lang="ts">
import { computed, nextTick, useTemplateRef, watch } from 'vue'
import { Loader2, Search } from '@lucide/vue'
import SearchField from '@/components/common/SearchField.vue'
import ToggleChip from '@/components/common/ToggleChip.vue'
import BookSearchResultList from '@/components/workbench/BookSearchResultList.vue'
import { useDelayedLoading } from '@/composables/useDelayedLoading'
import { t } from '@/lib/i18n'
import { formatCount } from '@/presentation/format'
import type { BookSearchMatch, BookSearchViewState } from '@/types/search'
import type { ChapterEntry } from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    search: BookSearchViewState
    chapters: readonly ChapterEntry[]
    active?: boolean
  }>(),
  {
    active: true,
  },
)

const emit = defineEmits<{
  'update:query': [value: string]
  'update:matchCase': [value: boolean]
  'update:regex': [value: boolean]
  'toggle-group': [chapterId: string]
  'select-match': [match: BookSearchMatch]
}>()

const searchFieldRef = useTemplateRef<InstanceType<typeof SearchField>>('searchFieldRef')
const showSlowLoading = useDelayedLoading(() => props.search.loading)

watch(
  () => [props.search.focusSeq, props.active] as const,
  ([seq, isActive], [prevSeq, prevActive]) => {
    if (!isActive || (seq === prevSeq && isActive === prevActive)) return
    void nextTick(() => {
      searchFieldRef.value?.focus(true)
    })
  },
)

const summaryText = computed(() => {
  const res = props.search.result
  if (!res || !props.search.query) return ''
  if (res.returnedMatches === 0) return t('workbench.search.noMatches')
  if (res.truncated) {
    return t('workbench.search.summaryTruncated', {
      matches: formatCount(res.returnedMatches),
      chapters: formatCount(res.matchedChapters),
    })
  }
  return t('workbench.search.summary', {
    matches: formatCount(res.totalMatches),
    chapters: formatCount(res.matchedChapters),
  })
})

const handleInputKeydown = (e: KeyboardEvent) => {
  if (e.key === 'Enter' && !e.isComposing) {
    const first = props.search.result?.groups[0]?.matches[0]
    if (first) {
      e.preventDefault()
      emit('select-match', first)
    }
  }
}
</script>

<template>
  <div data-testid="book-search-panel" class="flex min-h-0 flex-1 flex-col">
    <div class="space-y-2 border-b border-border p-2.5">
      <SearchField
        ref="searchFieldRef"
        :model-value="search.query"
        :placeholder="t('workbench.search.placeholder')"
        :invalid="Boolean(search.error)"
        test-id="book-search-input"
        @update:model-value="emit('update:query', $event)"
        @keydown="handleInputKeydown"
      >
        <template #suffix>
          <div class="flex shrink-0 items-center gap-0.5">
            <ToggleChip
              :model-value="search.matchCase"
              :label="t('workbench.search.matchCase')"
              test-id="book-search-match-case"
              class="font-mono text-micro"
              @update:model-value="emit('update:matchCase', $event)"
            >
              Aa
            </ToggleChip>
            <ToggleChip
              :model-value="search.regex"
              :label="t('workbench.search.regex')"
              test-id="book-search-regex"
              class="font-mono text-micro"
              @update:model-value="emit('update:regex', $event)"
            >
              .*
            </ToggleChip>
          </div>
        </template>
      </SearchField>

      <div
        v-if="search.error"
        role="alert"
        data-testid="book-search-error"
        class="px-0.5 text-micro leading-snug text-tone-danger-fg"
      >
        {{ search.error }}
      </div>

      <div
        v-else-if="search.query"
        role="status"
        aria-live="polite"
        data-testid="book-search-summary"
        class="flex items-center justify-between gap-2 px-0.5 text-micro text-muted-foreground tabular-nums"
      >
        <span class="truncate">{{ summaryText || t('workbench.search.searching') }}</span>
        <Loader2
          v-if="showSlowLoading"
          class="size-3 shrink-0 motion-safe:animate-spin"
          aria-hidden="true"
        />
      </div>
    </div>

    <div
      v-if="!search.query"
      class="flex min-h-0 flex-1 flex-col items-center justify-center gap-2 px-6 text-center"
    >
      <Search class="size-5 text-muted-foreground/50" aria-hidden="true" />
      <p class="text-caption text-muted-foreground">
        {{ t('workbench.search.emptyPrompt') }}
      </p>
    </div>

    <div
      v-else-if="
        !search.error && search.result && search.result.groups.length === 0 && !search.loading
      "
      data-testid="book-search-empty"
      class="flex min-h-0 flex-1 items-center justify-center px-6 text-center text-caption text-muted-foreground"
    >
      {{ t('workbench.search.noMatches') }}
    </div>

    <BookSearchResultList
      v-else-if="search.result && search.result.groups.length > 0"
      :groups="search.result.groups"
      :chapters="chapters"
      :collapsed-chapter-ids="search.collapsedChapterIds"
      :active-match-key="search.activeMatchKey"
      @toggle-group="emit('toggle-group', $event)"
      @select-match="emit('select-match', $event)"
    />

    <div v-else class="flex min-h-0 flex-1 items-center justify-center text-muted-foreground">
      <Loader2 v-if="showSlowLoading" class="size-4 motion-safe:animate-spin" aria-hidden="true" />
    </div>
  </div>
</template>
