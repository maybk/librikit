<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { BookPlus, Search } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import SearchField from '@/components/common/SearchField.vue'
import TopBarActions from '@/components/common/TopBarActions.vue'
import AddBookDialog from '@/components/workbench/AddBookDialog.vue'
import BookCard from '@/components/workbench/BookCard.vue'
import BookEditDialog from '@/components/workbench/BookEditDialog.vue'
import WorkbenchHubEmpty from '@/components/workbench/WorkbenchHubEmpty.vue'
import { useFileDropTarget } from '@/composables/useFileDropTarget'
import { t } from '@/lib/i18n'
import { formatBookGenre } from '@/presentation/format'
import { usePresetsStore } from '@/stores/usePresetsStore'
import { useSystemStore } from '@/stores/useSystemStore'
import { useWorkbenchStore } from '@/stores/useWorkbenchStore'
import type { BookMetadataPatch, BookSummary } from '@/types/workbench'

const router = useRouter()
const systemStore = useSystemStore()
const presetsStore = usePresetsStore()
const workbenchStore = useWorkbenchStore()

const searchQuery = ref('')
const addBookDialogOpen = ref(false)
const editDialogOpen = ref(false)
const editingBook = ref<BookSummary | null>(null)
const savingEdit = ref(false)
const deleteDialogOpen = ref(false)
const deletingBook = ref<BookSummary | null>(null)

onMounted(async () => {
  if (!workbenchStore.metadataLoaded) {
    await workbenchStore.loadMetadata()
  }
  if (!presetsStore.loaded) {
    await presetsStore.loadAll()
  }
})

watch(
  () => workbenchStore.books.length,
  (len) => {
    if (len === 0) searchQuery.value = ''
  },
)

const filteredBooks = computed(() => {
  const kw = searchQuery.value.trim().toLowerCase()
  if (!kw) return workbenchStore.books
  return workbenchStore.books.filter((item) => {
    const genreLabel = formatBookGenre(item.genre).toLowerCase()
    return (
      item.name.toLowerCase().includes(kw) ||
      (item.author ?? '').toLowerCase().includes(kw) ||
      genreLabel.includes(kw) ||
      (item.originPath ?? '').toLowerCase().includes(kw)
    )
  })
})

const openAndEnterBook = async (bookId: string) => {
  if (workbenchStore.activeBookId === bookId) {
    await router.push({ name: 'workbench-book', params: { bookId } })
    return
  }
  if (await workbenchStore.openBook(bookId)) {
    await router.push({ name: 'workbench-book', params: { bookId } })
  }
}

const handleDropPaths = async (paths: string[]) => {
  if (paths.length === 0 || workbenchStore.isImporting) return
  await workbenchStore.importBookPaths(paths)
}

const handlePickSingleFile = async (): Promise<string | null> => {
  const paths = await systemStore.pickFiles()
  return paths[0] ?? null
}

const findExistingBook = (path: string) =>
  workbenchStore.books.find((item) => item.originPath === path)

const handleConfirmAddBook = async (payload: { path: string; meta: BookMetadataPatch }) => {
  if (await workbenchStore.importBook(payload.path, payload.meta)) {
    addBookDialogOpen.value = false
  }
}

const handleOpenEditBook = (book: BookSummary) => {
  editingBook.value = book
  editDialogOpen.value = true
}

const handleSaveEditBook = async (payload: { bookId: string; meta: BookMetadataPatch }) => {
  savingEdit.value = true
  try {
    if (await workbenchStore.updateBookMeta(payload.bookId, payload.meta)) {
      editDialogOpen.value = false
    }
  } finally {
    savingEdit.value = false
  }
}

const handleRequestDeleteBook = (book: BookSummary) => {
  deletingBook.value = book
  deleteDialogOpen.value = true
}

const handleConfirmDeleteBook = async () => {
  const target = deletingBook.value
  if (!target) return
  const ok = await workbenchStore.deleteBook(target.id)
  if (ok) {
    deleteDialogOpen.value = false
    deletingBook.value = null
  }
}

const { dropTargetAttrs, dropTargetClass } = useFileDropTarget({
  targetName: 'workbench',
  multiple: true,
  onDropPaths: handleDropPaths,
})
</script>

<template>
  <div
    v-bind="dropTargetAttrs"
    data-testid="workbench-dropzone"
    :class="[
      'flex h-full w-full flex-col overflow-y-auto px-(--layout-page-px) pt-(--layout-page-pt) pb-(--layout-page-pb)',
      dropTargetClass,
    ]"
  >
    <TopBarActions v-if="workbenchStore.books.length > 0">
      <SearchField
        v-model="searchQuery"
        class="w-36 sm:w-44 lg:w-52"
        :placeholder="t('workbench.hub.searchPlaceholder')"
        test-id="workbench-book-search"
      />
      <AppButton
        size="sm"
        data-testid="workbench-add-book-btn"
        :disabled="workbenchStore.isOpening || workbenchStore.isImporting"
        @click="addBookDialogOpen = true"
      >
        <BookPlus class="size-3.5" aria-hidden="true" />
        <span>{{ t('workbench.addBookBtn') }}</span>
      </AppButton>
    </TopBarActions>

    <div class="mx-auto flex w-full max-w-6xl flex-1 flex-col gap-4">
      <template v-if="workbenchStore.books.length > 0">
        <p class="min-w-0 text-caption text-muted-foreground">
          {{ t('workbench.hub.subtitle') }}
        </p>

        <div
          v-if="filteredBooks.length === 0"
          data-testid="workbench-books-empty-filter"
          class="flex flex-col items-center justify-center rounded-xl border border-border-subtle bg-card/70 px-6 py-14 text-center"
        >
          <Search class="mb-2.5 size-7 text-muted-foreground/45" aria-hidden="true" />
          <p class="text-caption text-muted-foreground">
            {{ t('workbench.hub.searchEmpty', { query: searchQuery.trim() }) }}
          </p>
          <AppButton
            type="button"
            variant="outline"
            size="xs"
            class="mt-3"
            @click="searchQuery = ''"
          >
            {{ t('common.clearFilter') }}
          </AppButton>
        </div>

        <div
          v-else
          data-testid="workbench-books-grid"
          class="grid grid-cols-[repeat(auto-fill,minmax(min(100%,var(--layout-card-min-width)),1fr))] gap-4"
        >
          <BookCard
            v-for="book in filteredBooks"
            :key="book.id"
            :book="book"
            :active="workbenchStore.activeBookId === book.id"
            :disabled="workbenchStore.isOpening || workbenchStore.isDeletingBook"
            @open="openAndEnterBook($event)"
            @edit="handleOpenEditBook($event)"
            @delete="handleRequestDeleteBook($event)"
          />
        </div>
      </template>

      <WorkbenchHubEmpty
        v-else
        :busy="workbenchStore.isOpening || workbenchStore.isImporting"
        @add-book="addBookDialogOpen = true"
      />
    </div>

    <AddBookDialog
      v-model:open="addBookDialogOpen"
      :busy="workbenchStore.isImporting"
      :pick-file="handlePickSingleFile"
      :parse-filename="workbenchStore.parseBookFilename"
      :find-existing="findExistingBook"
      @confirm="handleConfirmAddBook"
    />

    <BookEditDialog
      v-model:open="editDialogOpen"
      :book="editingBook"
      :busy="savingEdit"
      @save="handleSaveEditBook"
    />

    <ConfirmDialog
      v-model:open="deleteDialogOpen"
      :title="t('workbench.hub.deleteConfirmTitle')"
      :description="
        deletingBook ? t('workbench.hub.deleteConfirmDesc', { name: deletingBook.name }) : ''
      "
      :confirm-text="t('workbench.hub.deleteConfirmBtn')"
      variant="destructive"
      :busy="workbenchStore.isDeletingBook"
      :close-on-confirm="false"
      confirm-test-id="book-delete-confirm-btn"
      @confirm="handleConfirmDeleteBook"
    />
  </div>
</template>
