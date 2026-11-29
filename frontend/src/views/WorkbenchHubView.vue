<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { BookPlus, Search, Trash2 } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import SearchField from '@/components/common/SearchField.vue'
import TopBarActions from '@/components/common/TopBarActions.vue'
import AddBookDialog from '@/components/workbench/AddBookDialog.vue'
import BookEditDialog from '@/components/workbench/BookEditDialog.vue'
import RecentBookCard from '@/components/workbench/RecentBookCard.vue'
import WorkbenchHubEmpty from '@/components/workbench/WorkbenchHubEmpty.vue'
import { useFileDropTarget } from '@/composables/useFileDropTarget'
import { t } from '@/lib/i18n'
import { formatBookGenre } from '@/presentation/format'
import { usePresetsStore } from '@/stores/usePresetsStore'
import { useSystemStore } from '@/stores/useSystemStore'
import { useWorkbenchStore } from '@/stores/useWorkbenchStore'
import type { BookMetadataPatch, RecentFile } from '@/types/workbench'

const router = useRouter()
const systemStore = useSystemStore()
const presetsStore = usePresetsStore()
const workbenchStore = useWorkbenchStore()

const searchQuery = ref('')
const addBookDialogOpen = ref(false)
const editDialogOpen = ref(false)
const editingBook = ref<RecentFile | null>(null)
const savingEdit = ref(false)

onMounted(async () => {
  if (!workbenchStore.metadataLoaded) {
    await workbenchStore.loadMetadata()
  }
  if (!presetsStore.loaded) {
    await presetsStore.loadAll()
  }
})

watch(
  () => workbenchStore.recentFiles.length,
  (len) => {
    if (len === 0) searchQuery.value = ''
  },
)

const filteredFiles = computed(() => {
  const kw = searchQuery.value.trim().toLowerCase()
  if (!kw) return workbenchStore.recentFiles
  return workbenchStore.recentFiles.filter((item) => {
    const genreLabel = formatBookGenre(item.genre).toLowerCase()
    return (
      item.name.toLowerCase().includes(kw) ||
      (item.author ?? '').toLowerCase().includes(kw) ||
      genreLabel.includes(kw) ||
      item.path.toLowerCase().includes(kw)
    )
  })
})

const activeSessionPath = computed(() =>
  workbenchStore.snapshot && !workbenchStore.snapshot.isMerge
    ? (workbenchStore.snapshot.source.path ?? '')
    : '',
)

const openAndEnterSession = async (path: string) => {
  if (activeSessionPath.value && activeSessionPath.value === path) {
    await router.push({ name: 'workbench-session' })
    return
  }
  if (await workbenchStore.openFile(path)) {
    await router.push({ name: 'workbench-session' })
  }
}

const handleOpenPaths = async (paths: string[]) => {
  const first = paths[0]
  if (!first || workbenchStore.isOpening) return
  await openAndEnterSession(first)
}

const handlePickSingleFile = async (): Promise<string | null> => {
  const paths = await systemStore.pickFiles()
  return paths[0] ?? null
}

const findExistingBook = (path: string) =>
  workbenchStore.recentFiles.find((item) => item.path === path)

const handleConfirmAddBook = async (payload: { path: string; meta: BookMetadataPatch }) => {
  if (await workbenchStore.addRecentBook(payload.path, payload.meta)) {
    addBookDialogOpen.value = false
  }
}

const handleOpenEditBook = (file: RecentFile) => {
  editingBook.value = file
  editDialogOpen.value = true
}

const handleSaveEditBook = async (payload: { path: string; meta: BookMetadataPatch }) => {
  savingEdit.value = true
  try {
    if (await workbenchStore.updateRecentMetadata(payload.path, payload.meta)) {
      editDialogOpen.value = false
    }
  } finally {
    savingEdit.value = false
  }
}

const { dropTargetAttrs, dropTargetClass } = useFileDropTarget({
  targetName: 'workbench',
  multiple: false,
  onDropPaths: handleOpenPaths,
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
    <TopBarActions v-if="workbenchStore.recentFiles.length > 0">
      <SearchField
        v-model="searchQuery"
        class="w-36 sm:w-44 lg:w-52"
        :placeholder="t('workbench.hub.searchPlaceholder')"
        test-id="workbench-recent-search"
      />
      <AppButton
        size="sm"
        data-testid="workbench-add-book-btn"
        :disabled="workbenchStore.isOpening || workbenchStore.isAddingBook"
        @click="addBookDialogOpen = true"
      >
        <BookPlus class="size-3.5" aria-hidden="true" />
        <span>{{ t('workbench.addBookBtn') }}</span>
      </AppButton>
    </TopBarActions>

    <div class="mx-auto flex w-full max-w-6xl flex-1 flex-col gap-4">
      <template v-if="workbenchStore.recentFiles.length > 0">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <p class="min-w-0 text-caption text-muted-foreground">
            {{ t('workbench.hub.subtitle') }}
          </p>
          <AppButton
            type="button"
            variant="ghost"
            size="xs"
            data-testid="recent-clear-btn"
            :disabled="workbenchStore.isOpening"
            @click="workbenchStore.clearRecentFiles()"
          >
            <Trash2 class="size-3.5" aria-hidden="true" />
            <span>{{ t('workbench.hub.clearRecentBtn') }}</span>
          </AppButton>
        </div>

        <div
          v-if="filteredFiles.length === 0"
          data-testid="workbench-recent-empty-filter"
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
          data-testid="workbench-recent-grid"
          class="grid grid-cols-[repeat(auto-fill,minmax(min(100%,var(--layout-card-min-width)),1fr))] gap-4"
        >
          <RecentBookCard
            v-for="file in filteredFiles"
            :key="file.path"
            :file="file"
            :active="Boolean(activeSessionPath && activeSessionPath === file.path)"
            :disabled="workbenchStore.isOpening"
            @open="openAndEnterSession($event)"
            @edit="handleOpenEditBook($event)"
            @remove="workbenchStore.removeRecentFile($event)"
          />
        </div>
      </template>

      <WorkbenchHubEmpty
        v-else
        :busy="workbenchStore.isOpening || workbenchStore.isAddingBook"
        @add-book="addBookDialogOpen = true"
      />
    </div>

    <AddBookDialog
      v-model:open="addBookDialogOpen"
      :busy="workbenchStore.isAddingBook"
      :pick-file="handlePickSingleFile"
      :parse-filename="workbenchStore.parseBookFilename"
      :find-existing="findExistingBook"
      @confirm="handleConfirmAddBook"
    />

    <BookEditDialog
      v-model:open="editDialogOpen"
      :file="editingBook"
      :busy="savingEdit"
      @save="handleSaveEditBook"
    />
  </div>
</template>
