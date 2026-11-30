<script setup lang="ts">
import { computed } from 'vue'
import { AlertTriangle, BookOpen, FileText, Pencil, Trash2 } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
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

type CardStatusTone = 'brand' | 'danger' | 'warning' | 'info' | 'neutral' | 'success'

interface CardStatusItem {
  key: string
  label: string
  tone: CardStatusTone
  dot?: boolean
  warn?: boolean
  testId?: string
}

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

const statusItems = computed<CardStatusItem[]>(() => {
  const items: CardStatusItem[] = []
  if (props.active) {
    items.push({
      key: 'active',
      label: t('workbench.hub.activeBadge'),
      tone: 'brand',
      dot: true,
      testId: 'book-active-badge',
    })
  }
  if (props.book.diagnosticsCount > 0) {
    items.push({
      key: 'diagnostics',
      label: t('workbench.stats.diagnosticsCount', {
        count: formatCount(props.book.diagnosticsCount),
      }),
      tone: props.book.hasErrors ? 'danger' : 'warning',
      warn: true,
    })
  }
  if (props.book.editedChapters > 0) {
    items.push({
      key: 'edited',
      label: t('workbench.hub.editedBadge', { count: formatCount(props.book.editedChapters) }),
      tone: 'info',
    })
  }
  if (props.book.trashedChapters > 0) {
    items.push({
      key: 'trash',
      label: t('workbench.hub.trashedBadge', { count: formatCount(props.book.trashedChapters) }),
      tone: 'neutral',
    })
  }
  if (items.length === 0) {
    items.push({
      key: 'healthy',
      label: t('workbench.stats.noDiagnostics'),
      tone: 'success',
    })
  }
  return items
})

const statusSummaryTooltip = computed(() => statusItems.value.map((item) => item.label).join(' · '))

const statusColor = (tone: CardStatusTone): string => {
  switch (tone) {
    case 'brand':
      return 'text-tone-brand-fg'
    case 'danger':
      return 'text-tone-danger-fg'
    case 'warning':
      return 'text-tone-warning-fg'
    case 'info':
      return 'text-tone-info-fg'
    case 'success':
      return 'text-tone-success-fg'
    default:
      return 'text-muted-foreground'
  }
}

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
      class="absolute top-2.5 right-2.5 z-10 flex items-center gap-0.5 rounded-md bg-card/95 pl-1 opacity-0 backdrop-blur-xs transition-opacity duration-150 focus-within:opacity-100 group-hover:opacity-100 [@media(hover:none)]:opacity-85"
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
        <h3 class="truncate text-body font-semibold text-foreground" :title="book.name">
          {{ book.name }}
        </h3>

        <p v-if="subtitle" class="mt-1 truncate text-caption text-muted-foreground">
          {{ subtitle }}
        </p>

        <div
          v-if="hasMetrics"
          class="mt-3 flex items-center gap-4 text-caption text-muted-foreground tabular-nums"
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
        </div>
      </div>

      <div
        class="flex items-center justify-between gap-3 border-t border-border-subtle px-4 py-2.5 text-micro"
      >
        <div
          class="flex min-w-0 flex-1 items-center gap-1.5 overflow-hidden tabular-nums"
          :title="statusSummaryTooltip"
        >
          <template v-for="(item, idx) in statusItems" :key="item.key">
            <span v-if="idx > 0" aria-hidden="true" class="shrink-0 text-muted-foreground/45">
              ·
            </span>
            <span
              :data-testid="item.testId"
              :class="[
                'inline-flex items-center gap-1 font-medium',
                idx === statusItems.length - 1 ? 'min-w-0 truncate' : 'shrink-0',
                statusColor(item.tone),
              ]"
            >
              <span
                v-if="item.dot"
                class="size-1.5 shrink-0 rounded-full bg-current"
                aria-hidden="true"
              />
              <AlertTriangle v-else-if="item.warn" class="size-3 shrink-0" aria-hidden="true" />
              <span class="truncate">{{ item.label }}</span>
            </span>
          </template>
        </div>

        <span class="shrink-0 text-muted-foreground tabular-nums" :title="openedExactLabel">
          {{ openedRelativeLabel }}
        </span>
      </div>
    </button>
  </article>
</template>
