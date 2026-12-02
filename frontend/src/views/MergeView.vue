<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { ArrowDownAZ, Combine, FilePlus, FolderPlus, Trash2 } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import DataPanel from '@/components/common/DataPanel.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import SplitWorkspace from '@/components/common/SplitWorkspace.vue'
import MergeFilePreviewDialog from '@/components/merge/MergeFilePreviewDialog.vue'
import MergeInputList from '@/components/merge/MergeInputList.vue'
import MergeOptions from '@/components/merge/MergeOptions.vue'
import { useFileDropTarget } from '@/composables/useFileDropTarget'
import { t } from '@/lib/i18n'
import { formatBytes, formatCount } from '@/presentation/format'
import { useMergeStore } from '@/stores/useMergeStore'
import { useSystemStore } from '@/stores/useSystemStore'
import { useWorkbenchStore } from '@/stores/useWorkbenchStore'

const router = useRouter()
const systemStore = useSystemStore()
const mergeStore = useMergeStore()
const workbenchStore = useWorkbenchStore()

onMounted(async () => {
  if (!workbenchStore.metadataLoaded) {
    await workbenchStore.loadMetadata()
  }
})

const isEmpty = computed(() => mergeStore.files.length === 0)
const totalBytes = computed(() => mergeStore.files.reduce((sum, item) => sum + item.size, 0))
const allMarkdown = computed(
  () => mergeStore.files.length > 0 && mergeStore.files.every((f) => f.format === 'md'),
)

const handleAddFiles = async () => {
  const paths = await systemStore.pickFiles()
  await mergeStore.addPaths(paths)
}

const handleAddFolder = async () => {
  const dir = await systemStore.pickDirectory()
  if (dir) await mergeStore.addPaths([dir])
}

const handlePreview = async () => {
  const bookId = await mergeStore.importToWorkbench()
  if (bookId) {
    await router.push({ name: 'workbench-book', params: { bookId } })
  }
}

const { dropTargetAttrs, dropTargetClass } = useFileDropTarget({
  targetName: 'merge',
  multiple: true,
  onDropPaths: (paths) => mergeStore.addPaths(paths),
})
</script>

<template>
  <SplitWorkspace v-bind="dropTargetAttrs" data-testid="merge-dropzone" :class="dropTargetClass">
    <DataPanel :hide-toolbar="isEmpty" class="min-w-0 flex-1">
      <template #toolbar>
        <div class="flex items-center gap-2">
          <AppButton
            size="sm"
            variant="outline"
            data-testid="merge-add-files-btn"
            @click="handleAddFiles"
          >
            <FilePlus class="size-3.5" aria-hidden="true" />
            <span>{{ t('merge.addFilesBtn') }}</span>
          </AppButton>
          <AppButton
            size="sm"
            variant="outline"
            data-testid="merge-add-folder-btn"
            @click="handleAddFolder"
          >
            <FolderPlus class="size-3.5" aria-hidden="true" />
            <span>{{ t('merge.addFolderBtn') }}</span>
          </AppButton>
          <AppButton
            v-if="mergeStore.files.length > 1"
            size="sm"
            variant="ghost"
            data-testid="merge-natural-sort-btn"
            @click="mergeStore.sortNaturally()"
          >
            <ArrowDownAZ class="size-3.5" aria-hidden="true" />
            <span>{{ t('merge.naturalSortBtn') }}</span>
          </AppButton>
        </div>

        <div class="flex items-center gap-2.5">
          <span class="text-caption text-muted-foreground tabular-nums">
            {{
              t('merge.fileCount', {
                count: formatCount(mergeStore.files.length),
                size: formatBytes(totalBytes),
              })
            }}
          </span>
          <AppButton size="sm" variant="ghost" @click="mergeStore.clear()">
            <Trash2 class="size-3.5" aria-hidden="true" />
            <span>{{ t('merge.clearBtn') }}</span>
          </AppButton>
        </div>
      </template>

      <EmptyState
        v-if="isEmpty"
        :icon="Combine"
        :title="t('merge.emptyTitle')"
        :description="t('merge.emptyDesc')"
      >
        <template #actions>
          <AppButton size="sm" data-testid="merge-add-files-btn" @click="handleAddFiles">
            <FilePlus class="size-3.5" aria-hidden="true" />
            <span>{{ t('merge.addFilesBtn') }}</span>
          </AppButton>
          <AppButton
            size="sm"
            variant="outline"
            data-testid="merge-add-folder-btn"
            @click="handleAddFolder"
          >
            <FolderPlus class="size-3.5" aria-hidden="true" />
            <span>{{ t('merge.addFolderBtn') }}</span>
          </AppButton>
        </template>
      </EmptyState>

      <MergeInputList
        v-else
        :files="mergeStore.files"
        :supported-charsets="workbenchStore.supportedCharsets"
        @reorder="(from, to) => mergeStore.reorderFiles(from, to)"
        @remove="mergeStore.removeFile($event)"
        @preview="mergeStore.previewFile($event)"
        @change-encoding="(path, charset) => mergeStore.setFileEncoding(path, charset)"
      />
    </DataPanel>

    <template #rail>
      <MergeOptions
        :book-name="mergeStore.bookName"
        :heading-mode="mergeStore.headingMode"
        :blank-lines-between="mergeStore.blankLinesBetween"
        :sample-file-name="mergeStore.files[0]?.name ?? ''"
        :all-markdown="allMarkdown"
        :disabled="isEmpty"
        :opening="mergeStore.isOpening"
        @update:book-name="mergeStore.bookName = $event"
        @update:heading-mode="mergeStore.headingMode = $event"
        @update:blank-lines-between="mergeStore.blankLinesBetween = $event"
        @preview="handlePreview"
      />
    </template>

    <MergeFilePreviewDialog
      :preview="mergeStore.filePreview"
      :loading="mergeStore.filePreviewLoading"
      :supported-charsets="workbenchStore.supportedCharsets"
      @close="mergeStore.closeFilePreview()"
      @change-encoding="
        (charset) =>
          mergeStore.filePreview && mergeStore.setFileEncoding(mergeStore.filePreview.path, charset)
      "
    />
  </SplitWorkspace>
</template>
