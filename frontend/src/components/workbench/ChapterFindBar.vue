<script setup lang="ts">
import { computed, nextTick, useTemplateRef, watch } from 'vue'
import {
  BookSearch,
  ChevronDown,
  ChevronRight,
  ChevronUp,
  Loader2,
  Replace,
  ReplaceAll,
  X,
} from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import SearchField from '@/components/common/SearchField.vue'
import ToggleChip from '@/components/common/ToggleChip.vue'
import { useDelayedLoading } from '@/composables/useDelayedLoading'
import { t } from '@/lib/i18n'
import { formatCount } from '@/presentation/format'
import type { ChapterFindViewState } from '@/types/search'

const props = withDefaults(
  defineProps<{
    find: ChapterFindViewState
    replaceable?: boolean
    replaceOpen?: boolean
    replaceText?: string
    replaceFocusSeq?: number
  }>(),
  { replaceable: false, replaceOpen: false, replaceText: '', replaceFocusSeq: 0 },
)

const emit = defineEmits<{
  'update:query': [value: string]
  'update:matchCase': [value: boolean]
  'update:regex': [value: boolean]
  'update:replaceOpen': [value: boolean]
  'update:replaceText': [value: string]
  prev: []
  next: []
  'replace-one': []
  'replace-all': []
  'promote-book-search': []
  close: []
}>()

const searchFieldRef = useTemplateRef<InstanceType<typeof SearchField>>('searchFieldRef')
const replaceFieldRef = useTemplateRef<InstanceType<typeof SearchField>>('replaceFieldRef')
const showSlowLoading = useDelayedLoading(() => props.find.loading)

const focusReplaceInput = () => {
  replaceFieldRef.value?.focus(true)
}

watch(
  () => [props.find.open, props.find.focusSeq, props.replaceFocusSeq, props.replaceOpen] as const,
  ([isOpen, findSeq, repSeq, isRepOpen], prev) => {
    if (!isOpen) return
    if (props.replaceable && isRepOpen && repSeq > 0 && repSeq !== prev?.[2]) {
      void nextTick(focusReplaceInput)
      return
    }
    if (!prev || findSeq !== prev[1] || !prev[0]) {
      void nextTick(() => {
        searchFieldRef.value?.focus(true)
      })
    }
  },
  { immediate: true },
)

const toggleReplaceLabel = computed(() =>
  props.replaceOpen
    ? t('workbench.chapterFind.collapseReplaceAria')
    : t('workbench.chapterFind.expandReplaceAria'),
)

const counterText = computed(() => {
  if (!props.find.query || props.find.error) return ''
  if (props.find.totalCount === 0) return '0/0'
  const current = props.find.currentIndex >= 0 ? props.find.currentIndex + 1 : 0
  const suffix = props.find.truncated ? '+' : ''
  return `${formatCount(current)}/${formatCount(props.find.totalCount)}${suffix}`
})

const hasMatches = computed(() => props.find.totalCount > 0)
const canReplaceNow = computed(() => hasMatches.value && !props.find.error)

const triggerReplace = (all: boolean) => {
  if (!canReplaceNow.value) return
  if (all) emit('replace-all')
  else emit('replace-one')
  void nextTick(() => {
    if (!canReplaceNow.value) focusReplaceInput()
  })
}

const handleFindKeydown = (e: KeyboardEvent) => {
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

const handleReplaceKeydown = (e: KeyboardEvent) => {
  if (e.key === 'Escape') {
    e.preventDefault()
    e.stopPropagation()
    emit('close')
    return
  }
  if (e.key === 'Enter' && !e.isComposing && canReplaceNow.value) {
    e.preventDefault()
    triggerReplace(e.metaKey || e.ctrlKey)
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
    :class="[
      'absolute top-2 right-3.5 z-10 max-w-[calc(100%-1.5rem)] rounded-lg border border-border bg-card/95 p-1 shadow-[var(--shadow-card)] backdrop-blur-sm',
      replaceable ? 'w-86' : 'w-82',
    ]"
    @keydown.esc.stop.prevent="emit('close')"
  >
    <div
      :class="[
        'grid items-center gap-1',
        replaceable ? 'grid-cols-[1rem_minmax(0,1fr)_auto]' : 'grid-cols-[minmax(0,1fr)_auto]',
      ]"
    >
      <button
        v-if="replaceable"
        type="button"
        :aria-expanded="replaceOpen"
        :aria-label="toggleReplaceLabel"
        :title="toggleReplaceLabel"
        data-testid="chapter-find-toggle-replace"
        :class="[
          'flex w-4 cursor-pointer items-center justify-center self-stretch rounded-sm text-muted-foreground transition-[color,background-color,scale] duration-150 outline-none hover:bg-muted/75 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/40 active:scale-[0.96]',
          replaceOpen && 'row-span-2',
        ]"
        @click="emit('update:replaceOpen', !replaceOpen)"
      >
        <ChevronRight
          :class="['size-3 transition-transform duration-150', replaceOpen && 'rotate-90']"
          aria-hidden="true"
        />
      </button>

      <SearchField
        ref="searchFieldRef"
        :model-value="find.query"
        :placeholder="t('workbench.chapterFind.placeholder')"
        :invalid="Boolean(find.error)"
        size="xs"
        variant="flat"
        hide-icon
        :clearable="false"
        test-id="chapter-find-input"
        @update:model-value="emit('update:query', $event)"
        @keydown="handleFindKeydown"
      >
        <template #suffix>
          <div class="flex shrink-0 items-center gap-0.5">
            <Loader2
              v-if="showSlowLoading"
              class="mr-1 size-3 shrink-0 text-muted-foreground motion-safe:animate-spin"
              aria-hidden="true"
            />
            <span
              v-else-if="counterText"
              data-testid="chapter-find-count"
              :class="[
                'mr-1 shrink-0 font-mono text-micro tabular-nums select-none',
                hasMatches ? 'text-muted-foreground' : 'text-tone-danger-fg',
              ]"
            >
              {{ counterText }}
            </span>
            <ToggleChip
              :model-value="find.matchCase"
              :label="t('workbench.search.matchCase')"
              test-id="chapter-find-match-case"
              class="size-5 font-mono text-micro"
              @update:model-value="emit('update:matchCase', $event)"
            >
              Aa
            </ToggleChip>
            <ToggleChip
              :model-value="find.regex"
              :label="t('workbench.search.regex')"
              test-id="chapter-find-regex"
              class="size-5 font-mono text-micro"
              @update:model-value="emit('update:regex', $event)"
            >
              .*
            </ToggleChip>
          </div>
        </template>
      </SearchField>

      <div class="flex shrink-0 items-center gap-0.5">
        <AppButton
          type="button"
          size="icon-xs"
          variant="ghost"
          :disabled="!hasMatches"
          :aria-label="t('workbench.chapterFind.prevAria')"
          :title="t('workbench.chapterFind.prevAria')"
          data-testid="chapter-find-prev"
          class="size-5.5"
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
          class="size-5.5"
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
          class="size-5.5 text-muted-foreground hover:text-foreground"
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
          class="size-5.5 text-muted-foreground hover:text-foreground"
          @click="emit('close')"
        >
          <X class="size-3.5" aria-hidden="true" />
        </AppButton>
      </div>

      <div
        v-if="replaceable && replaceOpen"
        data-testid="chapter-find-replace-row"
        class="contents"
      >
        <SearchField
          ref="replaceFieldRef"
          :model-value="replaceText"
          :placeholder="t('workbench.chapterFind.replacePlaceholder')"
          size="xs"
          variant="flat"
          input-type="text"
          hide-icon
          :clearable="false"
          test-id="chapter-find-replace-input"
          @update:model-value="emit('update:replaceText', $event)"
          @keydown="handleReplaceKeydown"
        />

        <div class="flex shrink-0 items-center justify-start gap-0.5">
          <AppButton
            type="button"
            size="icon-xs"
            variant="ghost"
            :disabled="!canReplaceNow"
            :aria-label="t('workbench.chapterFind.replaceOneAria')"
            :title="t('workbench.chapterFind.replaceOneAria')"
            data-testid="chapter-find-replace-one"
            class="size-5.5"
            @click="triggerReplace(false)"
          >
            <Replace class="size-3.5" aria-hidden="true" />
          </AppButton>
          <AppButton
            type="button"
            size="icon-xs"
            variant="ghost"
            :disabled="!canReplaceNow"
            :aria-label="t('workbench.chapterFind.replaceAllAria')"
            :title="t('workbench.chapterFind.replaceAllAria')"
            data-testid="chapter-find-replace-all"
            class="size-5.5"
            @click="triggerReplace(true)"
          >
            <ReplaceAll class="size-3.5" aria-hidden="true" />
          </AppButton>
        </div>
      </div>
    </div>

    <div
      v-if="find.error"
      role="alert"
      data-testid="chapter-find-error"
      :class="[
        'mt-1 pr-1 text-micro leading-snug text-tone-danger-fg',
        replaceable ? 'pl-5' : 'pl-0.5',
      ]"
    >
      {{ find.error }}
    </div>
  </div>
</template>
