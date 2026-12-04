<script setup lang="ts">
import { computed } from 'vue'
import { t } from '@/lib/i18n'
import { formatChapterTitle, formatCount } from '@/presentation/format'
import type { ChapterEntry } from '@/types/workbench'

const props = defineProps<{
  bookName: string
  chapter: ChapterEntry | null
  chapterIndex: number
  totalChapters: number
}>()

const chapterTitle = computed(() => (props.chapter ? formatChapterTitle(props.chapter) : ''))

const progressLabel = computed(() => {
  if (props.chapterIndex < 0 || props.totalChapters <= 0) return ''
  return t('workbench.preview.focusReadingProgress', {
    current: formatCount(props.chapterIndex + 1),
    total: formatCount(props.totalChapters),
  })
})

const fullTooltip = computed(() => {
  if (!chapterTitle.value) return props.bookName
  return `${props.bookName} · ${chapterTitle.value}`
})
</script>

<template>
  <div
    data-testid="focus-reading-chrome"
    :title="fullTooltip"
    class="flex min-w-0 items-center gap-2.5 overflow-hidden text-caption"
  >
    <span class="max-w-44 truncate font-semibold text-foreground">
      {{ bookName }}
    </span>
    <span v-if="chapterTitle" aria-hidden="true" class="shrink-0 text-muted-foreground/50">·</span>
    <span v-if="chapterTitle" class="min-w-0 truncate text-muted-foreground">
      {{ chapterTitle }}
    </span>
    <span
      v-if="progressLabel"
      data-testid="focus-reading-progress"
      class="hidden shrink-0 rounded-sm bg-muted/75 px-1.5 py-0.5 font-mono text-micro text-muted-foreground tabular-nums sm:inline-flex"
    >
      <span class="leading-none text-box-cap">{{ progressLabel }}</span>
    </span>
  </div>
</template>
