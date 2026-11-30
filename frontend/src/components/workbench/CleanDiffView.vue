<script setup lang="ts">
import { computed } from 'vue'
import AppButton from '@/components/base/button/AppButton.vue'
import { t } from '@/lib/i18n'
import { formatChapterTitle } from '@/presentation/format'
import type { BookCleanDiffSample, ChapterEntry } from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    samples: readonly BookCleanDiffSample[]
    chapters?: readonly ChapterEntry[]
  }>(),
  { chapters: () => [] },
)

const emit = defineEmits<{
  'jump-hit': [payload: { chapterId: string; line: number }]
}>()

const chapterById = computed(() => new Map(props.chapters.map((ch) => [ch.id, ch])))

const sampleChapterLabel = (sample: BookCleanDiffSample) =>
  formatChapterTitle(chapterById.value.get(sample.chapterId), sample.chapterTitle)

const CLEAN_KEY_MAP: Record<string, string> = {
  'builtin:zero-width': 'clean.builtin.zeroWidth',
  'builtin:control-chars': 'clean.builtin.controlChars',
  'builtin:trailing-space': 'clean.builtin.trailingSpace',
  'builtin:blank-lines': 'clean.builtin.blankLines',
  'builtin:indent': 'clean.builtin.indent',
  'builtin:unwrap': 'clean.builtin.unwrap',
  'builtin:punct-width': 'clean.builtin.punctWidth',
  'builtin:fullwidth-ascii': 'clean.builtin.fullwidthAscii',
  'builtin:ad-lines': 'clean.builtin.adLines',
  'builtin:mojibake-scan': 'clean.builtin.mojibakeScan',
}

const ruleLabel = (ruleId: string) => {
  const key = CLEAN_KEY_MAP[ruleId]
  return key ? t(key) : ruleId
}
</script>

<template>
  <div data-testid="clean-diff-view" class="h-full overflow-y-auto p-4">
    <div
      v-if="samples.length === 0"
      class="flex h-full items-center justify-center text-caption text-muted-foreground"
    >
      {{ t('workbench.preview.diffEmpty') }}
    </div>

    <div v-else class="space-y-3">
      <div
        v-for="(sample, idx) in samples"
        :key="`${sample.chapterId}-${sample.ruleId}-${sample.line}-${idx}`"
        class="overflow-hidden rounded-lg border border-border bg-card"
      >
        <div
          class="flex items-center justify-between gap-2 border-b border-border-subtle bg-surface-2/50 px-3 py-1.5"
        >
          <span class="truncate text-micro font-medium text-foreground">
            {{ ruleLabel(sample.ruleId) }}
          </span>
          <AppButton
            type="button"
            variant="ghost"
            size="xs"
            class="h-6 max-w-64 shrink-0 truncate px-2 text-micro text-tone-brand-fg tabular-nums hover:bg-tone-brand-soft/70"
            @click="emit('jump-hit', { chapterId: sample.chapterId, line: sample.line })"
          >
            {{
              t('workbench.preview.diffChapterLine', {
                chapter: sampleChapterLabel(sample),
                line: String(sample.line + 1),
              })
            }}
          </AppButton>
        </div>

        <div
          class="grid grid-cols-1 divide-y divide-border-subtle md:grid-cols-2 md:divide-x md:divide-y-0"
        >
          <div class="bg-tone-danger-soft/35 p-3">
            <div class="mb-1 text-micro font-medium text-tone-danger-fg">
              {{ t('workbench.preview.diffBefore') }}
            </div>
            <pre class="font-mono text-caption break-all whitespace-pre-wrap text-foreground">{{
              sample.before
            }}</pre>
          </div>
          <div class="bg-tone-success-soft/35 p-3">
            <div class="mb-1 text-micro font-medium text-tone-success-fg">
              {{ t('workbench.preview.diffAfter') }}
            </div>
            <pre
              v-if="sample.after"
              class="font-mono text-caption break-all whitespace-pre-wrap text-foreground"
              >{{ sample.after }}</pre>
            <span v-else class="text-caption italic text-muted-foreground">
              {{ t('workbench.preview.diffDeletedLine') }}
            </span>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
