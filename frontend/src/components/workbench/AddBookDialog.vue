<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { FileText, Loader2 } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import AppDialog from '@/components/common/AppDialog.vue'
import FieldGroup from '@/components/common/FieldGroup.vue'
import BookMetadataFields from '@/components/workbench/BookMetadataFields.vue'
import { t } from '@/lib/i18n'
import type { BookMetadataPatch, BookSummary } from '@/types/workbench'

const open = defineModel<boolean>('open', { required: true })

const props = withDefaults(
  defineProps<{
    busy?: boolean
    pickFile: () => Promise<string | null>
    parseFilename: (path: string) => Promise<BookMetadataPatch>
    findExisting?: (path: string) => BookSummary | undefined
  }>(),
  {
    busy: false,
    findExisting: undefined,
  },
)

const emit = defineEmits<{
  confirm: [payload: { path: string; meta: BookMetadataPatch }]
}>()

const filePath = ref('')
const picking = ref(false)
const fileError = ref('')
const nameError = ref('')
const metadata = ref<BookMetadataPatch>({ name: '', author: '', genre: '' })
let pickSeq = 0

const fileBaseName = computed(() => {
  const trimmed = filePath.value.trim().replace(/[\\/]+$/, '')
  return trimmed.split(/[\\/]/).pop() ?? ''
})

const resetForm = () => {
  pickSeq += 1
  filePath.value = ''
  fileError.value = ''
  nameError.value = ''
  metadata.value = { name: '', author: '', genre: '' }
}

watch(open, (isOpen) => {
  if (!isOpen) resetForm()
})

const handlePickFile = async () => {
  if (picking.value || props.busy) return
  const token = ++pickSeq
  picking.value = true
  fileError.value = ''
  try {
    const picked = await props.pickFile()
    if (!picked || !open.value || token !== pickSeq) return
    filePath.value = picked
    nameError.value = ''
    const existing = props.findExisting?.(picked)
    if (existing) {
      metadata.value = {
        name: existing.name,
        author: existing.author ?? '',
        genre: existing.genre ?? '',
      }
      return
    }
    const parsed = await props.parseFilename(picked)
    if (!open.value || token !== pickSeq) return
    metadata.value = {
      name: parsed.name,
      author: parsed.author,
      genre: '',
    }
  } finally {
    if (token === pickSeq) {
      picking.value = false
    }
  }
}

const handleMetadataUpdate = (next: BookMetadataPatch) => {
  metadata.value = next
  if (next.name.trim()) nameError.value = ''
}

const handleSubmit = () => {
  if (props.busy || picking.value) return
  fileError.value = ''
  nameError.value = ''
  const path = filePath.value.trim()
  const name = metadata.value.name.trim()
  if (!path) fileError.value = t('workbench.bookDialog.fileRequired')
  if (!name) nameError.value = t('workbench.bookDialog.titleRequired')
  if (!path || !name) return
  emit('confirm', {
    path,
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
    :title="t('workbench.bookDialog.addTitle')"
    :description="t('workbench.bookDialog.addDesc')"
    :busy="busy"
    size="md"
    data-testid="add-book-dialog"
  >
    <div class="space-y-4">
      <FieldGroup :label="t('workbench.bookDialog.fileLabel')" :error="fileError" vertical>
        <template #default="{ fieldId, errorId, invalid }">
          <button
            :id="fieldId"
            type="button"
            data-testid="add-book-pick-file"
            :disabled="picking || busy"
            :aria-invalid="invalid"
            :aria-describedby="errorId"
            :class="[
              'flex w-full min-w-0 cursor-pointer items-center gap-3 overflow-hidden rounded-lg border border-dashed px-3.5 py-3 text-left transition-[border-color,background-color] duration-150 outline-none focus-visible:ring-2 focus-visible:ring-ring/45 disabled:pointer-events-none disabled:opacity-50',
              filePath
                ? 'border-tone-brand-border bg-tone-brand-soft/45'
                : 'border-border-strong bg-card hover:border-tone-brand-border hover:bg-surface-2/40',
            ]"
            @click="handlePickFile"
          >
            <Loader2
              v-if="picking"
              class="size-4 shrink-0 text-muted-foreground motion-safe:animate-spin"
              aria-hidden="true"
            />
            <FileText v-else class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
            <span class="min-w-0 flex-1">
              <span class="block truncate text-body font-medium text-foreground">
                {{ fileBaseName || t('workbench.bookDialog.filePlaceholder') }}
              </span>
              <span class="block truncate text-micro text-muted-foreground">
                {{ filePath || t('workbench.bookDialog.fileHint') }}
              </span>
            </span>
          </button>
        </template>
      </FieldGroup>

      <BookMetadataFields
        :model-value="metadata"
        :name-error="nameError"
        :disabled="busy || picking"
        test-id-prefix="add-book"
        @update:model-value="handleMetadataUpdate"
        @submit="handleSubmit"
      />
    </div>

    <template #footer>
      <AppButton variant="outline" size="sm" :disabled="busy" @click="open = false">
        {{ t('common.cancel') }}
      </AppButton>
      <AppButton
        size="sm"
        :disabled="busy || picking"
        :aria-busy="busy || undefined"
        data-testid="add-book-confirm-btn"
        @click="handleSubmit"
      >
        <Loader2 v-if="busy" class="size-3.5 motion-safe:animate-spin" aria-hidden="true" />
        <span>{{ busy ? t('workbench.bookDialog.addingBtn') : t('workbench.addBookBtn') }}</span>
      </AppButton>
    </template>
  </AppDialog>
</template>
