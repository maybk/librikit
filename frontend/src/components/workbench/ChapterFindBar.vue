<script setup lang="ts">
import { computed, nextTick, useTemplateRef, watch } from 'vue'
import { BookSearch, ChevronDown, ChevronUp, Loader2, X } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import SearchField from '@/components/common/SearchField.vue'
import ToggleChip from '@/components/common/ToggleChip.vue'
import { useDelayedLoading } from '@/composables/useDelayedLoading'
import { t } from '@/lib/i18n'
import { formatCount } from '@/presentation/format'
import type { ChapterFindViewState } from '@/types/search'

const props = defineProps<{
  find: ChapterFindViewState
}>()

const emit = defineEmits<{
  'update:query': [value: string]
  'update:matchCase': [value: boolean]
  'update:regex': [value: boolean]
  prev: []
  next: []
  'promote-book-search': []
  close: []
}>()

const searchFieldRef = useTemplateRef<InstanceType<typeof SearchField>>('searchFieldRef')
const showSlowLoading = useDelayedLoading(() => props.find.loading)

watch(
  () => [props.find.open, props.find.focusSeq] as const,
  ([isOpen]) => {
    if (!isOpen) return
    void nextTick(() => {
      searchFieldRef.value?.focus(true)
    })
  },
  { immediate: true },
)

const counterText = computed(() => {
  if (!props.find.query || props.find.error) return ''
  if (props.find.totalCount === 0) return '0 / 0'
  const current = props.find.currentIndex >= 0 ? props.find.currentIndex + 1 : 0
  const suffix = props.find.truncated ? '+' : ''
  return `${formatCount(current)} / ${formatCount(props.find.totalCount)}${suffix}`
})

const hasMatches = computed(() => props.find.totalCount > 0)

const handleKeydown = (e: KeyboardEvent) => {
  if (e.key === 'Escape') {
    e.preventDefault()
    e.stopPropagation()
    emit('close')
    return
  }
  if (e.key === 'Enter' && !e.isComposing) {
    e.preventDefault()
    if (e.shiftKey) emit('prev')
    else emit('next')
  }
}
</script>

<template>
  <div
    v-if="find.open"
    data-testid="chapter-find-bar"
    data-search-input-zone="chapter-find"
    role="search"
    :aria-label="t('workbench.chapterFind.aria')"
    class="absolute top-2.5 right-4 z-10 w-96 max-w-[calc(100%-2rem)] rounded-lg border border-border bg-card/95 p-2 shadow-[var(--shadow-overlay)] backdrop-blur-sm"
    @keydown.esc.stop.prevent="emit('close')"
  >
    <div class="flex items-center gap-1">
      <SearchField
        ref="searchFieldRef"
        :model-value="find.query"
        :placeholder="t('workbench.chapterFind.placeholder')"
        :invalid="Boolean(find.error)"
        test-id="chapter-find-input"
        class="min-w-0 flex-1"
        @update:model-value="emit('update:query', $event)"
        @keydown="handleKeydown"
      >
        <template #suffix>
          <div class="flex shrink-0 items-center gap-0.5">
            <ToggleChip
              :model-value="find.matchCase"
              :label="t('workbench.search.matchCase')"
              test-id="chapter-find-match-case"
              class="font-mono text-micro"
              @update:model-value="emit('update:matchCase', $event)"
            >
              Aa
            </ToggleChip>
            <ToggleChip
              :model-value="find.regex"
              :label="t('workbench.search.regex')"
              test-id="chapter-find-regex"
              class="font-mono text-micro"
              @update:model-value="emit('update:regex', $event)"
            >
              .*
            </ToggleChip>
          </div>
        </template>
      </SearchField>

      <div
        v-if="showSlowLoading"
        class="flex w-12 shrink-0 items-center justify-center text-muted-foreground"
      >
        <Loader2 class="size-3.5 motion-safe:animate-spin" aria-hidden="true" />
      </div>
      <span
        v-else-if="counterText"
        data-testid="chapter-find-count"
        :class="[
          'shrink-0 px-1 text-right font-mono text-micro tabular-nums',
          hasMatches ? 'text-muted-foreground' : 'text-tone-danger-fg',
        ]"
      >
        {{ counterText }}
      </span>

      <div class="flex shrink-0 items-center gap-0.5">
        <AppButton
          type="button"
          size="icon-xs"
          variant="ghost"
          :disabled="!hasMatches"
          :aria-label="t('workbench.chapterFind.prevAria')"
          :title="t('workbench.chapterFind.prevAria')"
          data-testid="chapter-find-prev"
          @click="emit('prev')"
        >
          <ChevronUp class="size-3.5" aria-hidden="true" />
        </AppButton>
        <AppButton
          type="button"
          size="icon-xs"
          variant="ghost"
          :disabled="!hasMatches"
          :aria-label="t('workbench.chapterFind.nextAria')"
          :title="t('workbench.chapterFind.nextAria')"
          data-testid="chapter-find-next"
          @click="emit('next')"
        >
          <ChevronDown class="size-3.5" aria-hidden="true" />
        </AppButton>
        <AppButton
          type="button"
          size="icon-xs"
          variant="ghost"
          :aria-label="t('workbench.chapterFind.searchInBookAria')"
          :title="t('workbench.chapterFind.searchInBookAria')"
          data-testid="chapter-find-promote"
          class="text-muted-foreground hover:text-foreground"
          @click="emit('promote-book-search')"
        >
          <BookSearch class="size-3.5" aria-hidden="true" />
        </AppButton>
        <AppButton
          type="button"
          size="icon-xs"
          variant="ghost"
          :aria-label="t('workbench.chapterFind.closeAria')"
          :title="t('workbench.chapterFind.closeAria')"
          data-testid="chapter-find-close"
          class="text-muted-foreground hover:text-foreground"
          @click="emit('close')"
        >
          <X class="size-3.5" aria-hidden="true" />
        </AppButton>
      </div>
    </div>

    <div
      v-if="find.error"
      role="alert"
      data-testid="chapter-find-error"
      class="mt-1.5 px-1 text-micro leading-snug text-tone-danger-fg"
    >
      {{ find.error }}
    </div>
  </div>
</template>
