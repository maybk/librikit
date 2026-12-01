<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Loader2 } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import AppDialog from '@/components/common/AppDialog.vue'
import BookMetadataFields from '@/components/workbench/BookMetadataFields.vue'
import { t } from '@/lib/i18n'
import type { BookMetadataPatch, BookSummary } from '@/types/workbench'

const open = defineModel<boolean>('open', { required: true })

const props = withDefaults(
  defineProps<{
    book: BookSummary | null
    busy?: boolean
  }>(),
  { busy: false },
)

const emit = defineEmits<{
  save: [payload: { bookId: string; meta: BookMetadataPatch }]
}>()

const metadata = ref<BookMetadataPatch>({ name: '', author: '', genre: '' })
const nameError = ref('')

watch(
  () => [open.value, props.book] as const,
  ([isOpen, book]) => {
    if (!isOpen || !book) return
    metadata.value = {
      name: book.name,
      author: book.author ?? '',
      genre: book.genre ?? '',
    }
    nameError.value = ''
  },
  { immediate: true },
)

const hasChanged = computed(() => {
  const book = props.book
  if (!book) return false
  return (
    metadata.value.name.trim() !== book.name ||
    metadata.value.author.trim() !== (book.author ?? '') ||
    metadata.value.genre.trim() !== (book.genre ?? '')
  )
})

const handleMetadataUpdate = (next: BookMetadataPatch) => {
  metadata.value = next
  if (next.name.trim()) nameError.value = ''
}

const handleSave = () => {
  const book = props.book
  if (!book || props.busy) return
  const name = metadata.value.name.trim()
  if (!name) {
    nameError.value = t('workbench.bookDialog.titleRequired')
    return
  }
  if (!hasChanged.value) return
  emit('save', {
    bookId: book.id,
    meta: {
      name,
      author: metadata.value.author.trim(),
      genre: metadata.value.genre.trim(),
    },
  })
}
</script>

<template>
  <AppDialog
    v-model:open="open"
    :title="t('workbench.bookDialog.editTitle')"
    :description="book ? t('workbench.bookDialog.editDesc', { name: book.name }) : ''"
    :busy="busy"
    size="md"
    data-testid="edit-book-dialog"
  >
    <BookMetadataFields
      :model-value="metadata"
      :name-error="nameError"
      :disabled="busy"
      test-id-prefix="edit-book"
      @update:model-value="handleMetadataUpdate"
      @submit="handleSave"
    />

    <template #footer>
      <AppButton variant="outline" size="sm" :disabled="busy" @click="open = false">
        {{ t('common.cancel') }}
      </AppButton>
      <AppButton
        size="sm"
        :disabled="busy || !hasChanged"
        :aria-busy="busy || undefined"
        data-testid="edit-book-save-btn"
        @click="handleSave"
      >
        <Loader2 v-if="busy" class="size-3.5 motion-safe:animate-spin" aria-hidden="true" />
        <span>{{ t('common.save') }}</span>
      </AppButton>
    </template>
  </AppDialog>
</template>
