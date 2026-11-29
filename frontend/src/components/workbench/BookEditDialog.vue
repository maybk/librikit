<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Loader2 } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import AppDialog from '@/components/common/AppDialog.vue'
import BookMetadataFields from '@/components/workbench/BookMetadataFields.vue'
import { t } from '@/lib/i18n'
import type { BookMetadataPatch, RecentFile } from '@/types/workbench'

const open = defineModel<boolean>('open', { required: true })

const props = withDefaults(
  defineProps<{
    file: RecentFile | null
    busy?: boolean
  }>(),
  { busy: false },
)

const emit = defineEmits<{
  save: [payload: { path: string; meta: BookMetadataPatch }]
}>()

const metadata = ref<BookMetadataPatch>({ name: '', author: '', genre: '' })
const nameError = ref('')

watch(
  () => [open.value, props.file] as const,
  ([isOpen, file]) => {
    if (!isOpen || !file) return
    metadata.value = {
      name: file.name,
      author: file.author ?? '',
      genre: file.genre ?? '',
    }
    nameError.value = ''
  },
  { immediate: true },
)

const hasChanged = computed(() => {
  const file = props.file
  if (!file) return false
  return (
    metadata.value.name.trim() !== file.name ||
    metadata.value.author.trim() !== (file.author ?? '') ||
    metadata.value.genre.trim() !== (file.genre ?? '')
  )
})

const handleMetadataUpdate = (next: BookMetadataPatch) => {
  metadata.value = next
  if (next.name.trim()) nameError.value = ''
}

const handleSave = () => {
  const file = props.file
  if (!file || props.busy) return
  const name = metadata.value.name.trim()
  if (!name) {
    nameError.value = t('workbench.bookDialog.titleRequired')
    return
  }
  if (!hasChanged.value) return
  emit('save', {
    path: file.path,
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
    :description="file ? t('workbench.bookDialog.editDesc', { name: file.name }) : ''"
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
        data-testid="edit-book-save-btn"
        @click="handleSave"
      >
        <Loader2 v-if="busy" class="size-3.5 motion-safe:animate-spin" aria-hidden="true" />
        <span>{{ t('common.save') }}</span>
      </AppButton>
    </template>
  </AppDialog>
</template>
