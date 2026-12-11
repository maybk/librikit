<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'
import { ChevronRight, Loader2, ReplaceAll, Search } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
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
    replaceAll?: () => Promise<boolean>
  }>(),
  { active: true, replaceAll: undefined },
)

const emit = defineEmits<{
  'update:query': [value: string]
  'update:matchCase': [value: boolean]
  'update:regex': [value: boolean]
  'update:replaceOpen': [value: boolean]
  'update:replaceText': [value: string]
  'toggle-group': [chapterId: string]
  'select-match': [match: BookSearchMatch]
  'replace-chapter': [chapterId: string]
  'replace-match': [match: BookSearchMatch]
}>()

const searchFieldRef = useTemplateRef<InstanceType<typeof SearchField>>('searchFieldRef')
const replaceFieldRef = useTemplateRef<InstanceType<typeof SearchField>>('replaceFieldRef')
const showSlowLoading = useDelayedLoading(() => props.search.loading)
const confirmAllOpen = ref(false)

watch(
  () => [props.search.focusSeq, props.active] as const,
  ([seq, isActive], [prevSeq, prevActive]) => {
    if (!isActive || (seq === prevSeq && isActive === prevActive)) return
    if (seq === prevSeq && props.search.replaceOpen && props.search.query) return
    void nextTick(() => searchFieldRef.value?.focus(true))
  },
)

watch(
  () => [props.search.replaceFocusSeq, props.search.replaceOpen, props.active] as const,
  ([seq, isOpen, isActive], prev) => {
    if (!isActive || !isOpen || seq === 0 || seq === prev?.[0]) return
    void nextTick(() => replaceFieldRef.value?.focus(true))
  },
)

const toggleReplaceLabel = computed(() =>
  props.search.replaceOpen
    ? t('workbench.search.collapseReplaceAria')
    : t('workbench.search.expandReplaceAria'),
)

const hasMatches = computed(() => (props.search.result?.returnedMatches ?? 0) > 0)
const canReplaceAll = computed(
  () =>
    Boolean(props.search.query) &&
    !props.search.error &&
    !props.search.loading &&
    !props.search.replacing &&
    hasMatches.value,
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

const confirmAllDescription = computed(() => {
  const res = props.search.result
  if (!res) return ''
  const matches = formatCount(res.truncated ? res.returnedMatches : res.totalMatches)
  const chapters = formatCount(res.matchedChapters)
  if (!props.search.replaceText) {
    return t(
      res.truncated
        ? 'workbench.search.replaceConfirmDeleteDescTruncated'
        : 'workbench.search.replaceConfirmDeleteDesc',
      { matches, chapters },
    )
  }
  return t(
    res.truncated
      ? 'workbench.search.replaceConfirmDescTruncated'
      : 'workbench.search.replaceConfirmDesc',
    { matches, chapters, replacement: props.search.replaceText },
  )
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

const handleReplaceInputKeydown = (e: KeyboardEvent) => {
  if (e.key === 'Enter' && (e.metaKey || e.ctrlKey) && !e.isComposing && canReplaceAll.value) {
    e.preventDefault()
    confirmAllOpen.value = true
  }
}

const handleConfirmReplaceAll = async () => {
  if (props.replaceAll) await props.replaceAll()
  confirmAllOpen.value = false
}
</script>

<template>
  <div data-testid="book-search-panel" class="flex min-h-0 flex-1 flex-col">
    <div class="space-y-1.5 border-b border-border p-2">
      <div class="grid grid-cols-[1rem_minmax(0,1fr)] gap-x-1 gap-y-1.5">
        <button
          type="button"
          :aria-expanded="search.replaceOpen"
          :aria-label="toggleReplaceLabel"
          :title="toggleReplaceLabel"
          data-testid="book-search-toggle-replace"
          :class="[
            'flex w-4 cursor-pointer items-center justify-center self-stretch rounded-sm text-muted-foreground transition-[color,background-color,scale] duration-150 outline-none hover:bg-muted/75 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/40 active:scale-[0.96]',
            search.replaceOpen && 'row-span-2',
          ]"
          @click="emit('update:replaceOpen', !search.replaceOpen)"
        >
          <ChevronRight
            :class="['size-3 transition-transform duration-150', search.replaceOpen && 'rotate-90']"
            aria-hidden="true"
          />
        </button>

        <SearchField
          ref="searchFieldRef"
          :model-value="search.query"
          :placeholder="t('workbench.search.placeholder')"
          :invalid="Boolean(search.error)"
          variant="flat"
          hide-icon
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

        <div v-if="search.replaceOpen" data-testid="book-search-replace-row" class="min-w-0">
          <SearchField
            ref="replaceFieldRef"
            :model-value="search.replaceText"
            :placeholder="t('workbench.search.replacePlaceholder')"
            :clear-label="t('common.clear')"
            :disabled="search.replacing"
            variant="flat"
            input-type="text"
            hide-icon
            test-id="book-search-replace-input"
            @update:model-value="emit('update:replaceText', $event)"
            @keydown="handleReplaceInputKeydown"
          >
            <template #suffix>
              <AppButton
                type="button"
                size="icon-xs"
                variant="ghost"
                :disabled="!canReplaceAll"
                :aria-label="t('workbench.search.replaceAllAria')"
                :title="t('workbench.search.replaceAllAria')"
                data-testid="book-search-replace-all"
                class="size-6 shrink-0 rounded-sm text-muted-foreground hover:text-foreground"
                @click="confirmAllOpen = true"
              >
                <Loader2
                  v-if="search.replacing"
                  class="size-3.5 motion-safe:animate-spin"
                  aria-hidden="true"
                />
                <ReplaceAll v-else class="size-3.5" aria-hidden="true" />
              </AppButton>
            </template>
          </SearchField>
        </div>
      </div>

      <div
        v-if="search.error"
        role="alert"
        data-testid="book-search-error"
        class="pr-0.5 pl-5 text-micro leading-snug text-tone-danger-fg"
      >
        {{ search.error }}
      </div>

      <div
        v-else-if="search.query"
        role="status"
        aria-live="polite"
        data-testid="book-search-summary"
        class="flex items-center justify-between gap-2 pr-0.5 pl-5 text-micro text-muted-foreground tabular-nums"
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
      :replace-open="search.replaceOpen"
      :query="search.query"
      :replace-text="search.replaceText"
      :match-case="search.matchCase"
      :regex="search.regex"
      :replacing="search.replacing"
      @toggle-group="emit('toggle-group', $event)"
      @select-match="emit('select-match', $event)"
      @replace-chapter="emit('replace-chapter', $event)"
      @replace-match="emit('replace-match', $event)"
    />

    <div v-else class="flex min-h-0 flex-1 items-center justify-center text-muted-foreground">
      <Loader2 v-if="showSlowLoading" class="size-4 motion-safe:animate-spin" aria-hidden="true" />
    </div>

    <ConfirmDialog
      v-model:open="confirmAllOpen"
      :title="t('workbench.search.replaceConfirmTitle')"
      :description="confirmAllDescription"
      :confirm-text="t('workbench.search.replaceConfirmBtn')"
      variant="destructive"
      :busy="search.replacing"
      :close-on-confirm="false"
      confirm-test-id="book-replace-confirm-btn"
      @confirm="handleConfirmReplaceAll"
    >
      <p>{{ t('workbench.search.replaceConfirmRevertHint') }}</p>
    </ConfirmDialog>
  </div>
</template>
