<script setup lang="ts">
import { computed } from 'vue'
import { AlertTriangle, BookOpen, FileText, Pencil, Trash2 } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import { useRelativeNow } from '@/composables/useRelativeNow'
import { t } from '@/lib/i18n'
import {
  formatBookGenre,
  formatBytes,
  formatCompactRunes,
  formatCount,
  formatDateTime,
} from '@/presentation/format'
import { formatDurationSince } from '@/presentation/time'
import type { BookSummary } from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    book: BookSummary
    active?: boolean
    disabled?: boolean
  }>(),
  { active: false, disabled: false },
)

const emit = defineEmits<{
  open: [bookId: string]
  edit: [book: BookSummary]
  delete: [book: BookSummary]
}>()

const now = useRelativeNow()

const subtitle = computed(() => {
  const parts: string[] = []
  const author = (props.book.author ?? '').trim()
  const genreLabel = formatBookGenre(props.book.genre)
  if (author) parts.push(author)
  if (genreLabel) parts.push(genreLabel)
  return parts.join(' · ')
})

const hasMetrics = computed(
  () => props.book.chapters > 0 || props.book.runes > 0 || props.book.bytes > 0,
)

const healthLabel = computed(() =>
  props.book.diagnosticsCount === 0
    ? t('workbench.stats.noDiagnostics')
    : t('workbench.stats.diagnosticsCount', {
        count: formatCount(props.book.diagnosticsCount),
      }),
)

const openedRelativeLabel = computed(() => formatDurationSince(props.book.lastOpenedAt, now.value))
const openedExactLabel = computed(() => formatDateTime(props.book.lastOpenedAt))
</script>

<template>
  <article
    :class="[
      'group relative flex flex-col overflow-hidden rounded-xl border bg-card shadow-[var(--shadow-card)] transition-[border-color,box-shadow] duration-150 ease-out hover:shadow-[var(--shadow-card-hover)]',
      active
        ? 'border-tone-brand-border ring-1 ring-tone-brand-border'
        : 'border-border hover:border-border-strong',
    ]"
  >
    <div
      class="absolute top-2.5 right-2.5 z-10 flex items-center gap-0.5 opacity-0 transition-opacity duration-150 focus-within:opacity-100 group-hover:opacity-100 [@media(hover:none)]:opacity-75"
    >
      <AppButton
        type="button"
        variant="ghost"
        size="icon-xs"
        :disabled="disabled"
        :aria-label="t('workbench.hub.editBookAria')"
        :title="t('workbench.hub.editBookAria')"
        :data-testid="`book-edit-${book.name}`"
        class="text-muted-foreground hover:bg-muted hover:text-foreground"
        @click="emit('edit', book)"
      >
        <Pencil class="size-3.5" aria-hidden="true" />
      </AppButton>
      <AppButton
        type="button"
        variant="ghost"
        size="icon-xs"
        :disabled="disabled"
        :aria-label="t('workbench.deleteBookAria')"
        :title="t('workbench.deleteBookAria')"
        :data-testid="`book-delete-${book.name}`"
        class="text-muted-foreground hover:bg-tone-danger-soft hover:text-tone-danger-fg"
        @click="emit('delete', book)"
      >
        <Trash2 class="size-3.5" aria-hidden="true" />
      </AppButton>
    </div>

    <button
      type="button"
      :disabled="disabled"
      :title="book.originPath || book.name"
      :data-testid="`book-card-${book.name}`"
      class="flex flex-1 cursor-pointer flex-col justify-between text-left transition-transform duration-150 ease-out outline-none focus-visible:ring-2 focus-visible:ring-ring/45 focus-visible:ring-inset active:scale-[0.99] disabled:pointer-events-none disabled:opacity-50"
      @click="emit('open', book.id)"
    >
      <div class="px-4 pt-4 pb-3.5">
        <div class="flex min-w-0 items-center gap-2 pr-14">
          <h3 class="min-w-0 truncate text-body font-semibold text-foreground" :title="book.name">
            {{ book.name }}
          </h3>
          <StatusBadge
            v-if="active"
            tone="brand"
            variant="soft"
            size="xs"
            dot
            data-testid="book-active-badge"
          >
            {{ t('workbench.hub.activeBadge') }}
          </StatusBadge>
        </div>

        <p v-if="subtitle" class="mt-1 truncate pr-14 text-caption text-muted-foreground">
          {{ subtitle }}
        </p>

        <div
          v-if="hasMetrics"
          class="mt-3 flex flex-wrap items-center gap-x-4 gap-y-1.5 text-caption text-muted-foreground tabular-nums"
        >
          <span v-if="book.chapters > 0" class="inline-flex items-center gap-1.5">
            <BookOpen class="size-3.5 shrink-0" aria-hidden="true" />
            <span>{{
              t('workbench.stats.chaptersCount', { count: formatCount(book.chapters) })
            }}</span>
          </span>
          <span v-if="book.runes > 0" class="inline-flex items-center gap-1.5">
            <FileText class="size-3.5 shrink-0" aria-hidden="true" />
            <span>{{ formatCompactRunes(book.runes) }}</span>
          </span>
          <span v-else-if="book.bytes > 0" class="inline-flex items-center gap-1.5">
            <FileText class="size-3.5 shrink-0" aria-hidden="true" />
            <span>{{ formatBytes(book.bytes) }}</span>
          </span>
          <StatusBadge v-if="book.editedChapters > 0" tone="info" variant="soft" size="xs">
            {{ t('workbench.hub.editedBadge', { count: formatCount(book.editedChapters) }) }}
          </StatusBadge>
          <StatusBadge v-if="book.trashedChapters > 0" tone="neutral" variant="soft" size="xs">
            {{ t('workbench.hub.trashedBadge', { count: formatCount(book.trashedChapters) }) }}
          </StatusBadge>
        </div>
      </div>

      <div
        class="flex items-center justify-between gap-3 border-t border-border-subtle px-4 py-2.5 text-micro"
      >
        <div class="min-w-0 truncate">
          <span v-if="book.diagnosticsCount === 0" class="font-medium text-tone-success-fg">
            {{ healthLabel }}
          </span>
          <span
            v-else
            :class="[
              'inline-flex items-center gap-1 font-medium tabular-nums',
              book.hasErrors ? 'text-tone-danger-fg' : 'text-tone-warning-fg',
            ]"
          >
            <AlertTriangle class="size-3 shrink-0" aria-hidden="true" />
            <span>{{ healthLabel }}</span>
          </span>
        </div>

        <span class="shrink-0 text-muted-foreground tabular-nums" :title="openedExactLabel">
          {{ openedRelativeLabel }}
        </span>
      </div>
    </button>
  </article>
</template>
