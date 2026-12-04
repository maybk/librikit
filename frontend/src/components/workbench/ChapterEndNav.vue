<script setup lang="ts">
import { computed } from 'vue'
import { ChevronLeft, ChevronRight } from '@lucide/vue'
import { t } from '@/lib/i18n'
import { formatChapterTitle } from '@/presentation/format'
import type { ChapterEntry } from '@/types/workbench'

const props = defineProps<{
  prevChapter: ChapterEntry | null
  nextChapter: ChapterEntry | null
}>()

const emit = defineEmits<{
  'prev-chapter': []
  'next-chapter': []
}>()

const prevTitle = computed(() => (props.prevChapter ? formatChapterTitle(props.prevChapter) : ''))
const nextTitle = computed(() => (props.nextChapter ? formatChapterTitle(props.nextChapter) : ''))
</script>

<template>
  <nav
    data-testid="chapter-end-nav"
    :aria-label="t('workbench.preview.chapterEndNavAria')"
    class="reading-measure mt-12 px-4 pb-16 @[560px]:px-6"
  >
    <div class="grid grid-cols-2 items-start gap-6 border-t border-border-subtle pt-6">
      <div class="min-w-0">
        <button
          v-if="prevChapter"
          type="button"
          data-testid="chapter-end-prev"
          class="group -ml-3 inline-flex max-w-[calc(100%+0.75rem)] cursor-pointer flex-col items-start rounded-lg px-3 py-2.5 text-left transition-[background-color,color,scale] duration-150 ease-(--ease-out-kit) outline-none hover:bg-secondary/65 focus-visible:ring-2 focus-visible:ring-ring/45 active:scale-[0.985]"
          @click="emit('prev-chapter')"
        >
          <span
            class="inline-flex items-center gap-1 text-micro text-muted-foreground/85 transition-colors duration-150 group-hover:text-foreground"
          >
            <ChevronLeft
              class="-ml-0.5 size-3.5 shrink-0 transition-transform duration-150 ease-(--ease-out-kit) group-hover:-translate-x-0.5"
              aria-hidden="true"
            />
            <span>{{ t('workbench.preview.chapterEndPrev') }}</span>
          </span>
          <span
            class="mt-1 block w-full truncate text-control text-muted-foreground transition-colors duration-150 group-hover:text-foreground"
          >
            {{ prevTitle }}
          </span>
        </button>
      </div>

      <div class="flex min-w-0 justify-end">
        <button
          v-if="nextChapter"
          type="button"
          data-testid="chapter-end-next"
          class="group -mr-3 inline-flex max-w-[calc(100%+0.75rem)] cursor-pointer flex-col items-end rounded-lg px-3 py-2.5 text-right transition-[background-color,color,scale] duration-150 ease-(--ease-out-kit) outline-none hover:bg-secondary/65 focus-visible:ring-2 focus-visible:ring-ring/45 active:scale-[0.985]"
          @click="emit('next-chapter')"
        >
          <span
            class="inline-flex items-center gap-1 text-micro font-medium text-muted-foreground transition-colors duration-150 group-hover:text-tone-brand-fg"
          >
            <span>{{ t('workbench.preview.chapterEndNext') }}</span>
            <ChevronRight
              class="-mr-0.5 size-3.5 shrink-0 transition-transform duration-150 ease-(--ease-out-kit) group-hover:translate-x-0.5"
              aria-hidden="true"
            />
          </span>
          <span
            class="mt-1 block w-full truncate text-body font-medium text-foreground transition-colors duration-150 group-hover:text-tone-brand-fg"
          >
            {{ nextTitle }}
          </span>
        </button>

        <span
          v-else
          data-testid="chapter-end-reached-end"
          class="py-2.5 text-right text-caption text-muted-foreground/75"
        >
          {{ t('workbench.preview.chapterEndReachedEnd') }}
        </span>
      </div>
    </div>
  </nav>
</template>
