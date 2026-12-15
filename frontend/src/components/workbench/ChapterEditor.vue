<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from 'vue'
import { AlertTriangle, Check, Loader2, Save, ScissorsLineDashed, Search } from '@lucide/vue'
import AppInput from '@/components/base/AppInput.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import ChapterFindBar from '@/components/workbench/ChapterFindBar.vue'
import { useChapterEditorContextMenu } from '@/components/workbench/chapterEditorContextMenu'
import type { ChapterEditorEngine } from '@/components/workbench/chapterEditorEngine'
import { useDelayedLoading } from '@/composables/useDelayedLoading'
import { useEditorFindBar } from '@/composables/useEditorFindBar'
import { canSplitChapterAtLine } from '@/domain/workbench'
import { t } from '@/lib/i18n'
import { formatCount } from '@/presentation/format'
import type { ChapterFindOpenRequest, ChapterFindPromotePayload } from '@/types/search'
import type { ChapterEditorStatus, ChapterEntry } from '@/types/workbench'

let engineModulePromise: Promise<
  typeof import('@/components/workbench/chapterEditorEngine')
> | null = null

function loadEngineModule() {
  if (!engineModulePromise) {
    engineModulePromise = import('@/components/workbench/chapterEditorEngine')
  }
  return engineModulePromise
}

const props = withDefaults(
  defineProps<{
    bookId?: string
    chapter: ChapterEntry | null
    hasTitleLine: boolean
    title: string
    body: string
    status: ChapterEditorStatus
    loading: boolean
    oversize: boolean
    error: string
    cacheEpoch?: number
    findRequest?: ChapterFindOpenRequest | null
    seedFindQuery?: string
    busy?: boolean
  }>(),
  { bookId: '', cacheEpoch: 0, findRequest: null, seedFindQuery: '', busy: false },
)

const emit = defineEmits<{
  'update:title': [value: string]
  'update:body': [value: string]
  'save-now': []
  'switch-to-raw': []
  'promote-book-search': [payload: ChapterFindPromotePayload]
  'request-split': [payload: { line: number; text: string }]
}>()

const editorHost = useTemplateRef<HTMLDivElement>('editorHost')
const showSlowLoading = useDelayedLoading(() => props.loading)
const activeLine = ref(0)
let engine: ChapterEditorEngine | null = null
let mountSeq = 0

const canSplitLine = (line: number, totalLines: number): boolean =>
  Boolean(props.chapter) &&
  !props.busy &&
  canSplitChapterAtLine(line, totalLines, props.hasTitleLine)

const editorMenu = useChapterEditorContextMenu({
  getEngine: () => engine,
  canSplitLine,
  onSplit: (payload) => emit('request-split', payload),
})

const findBar = useEditorFindBar({
  getEngine: () => engine,
  getSeedQuery: () => props.seedFindQuery,
  onPromoteBookSearch: (payload) => emit('promote-book-search', payload),
})

const chapterKey = computed(() =>
  props.chapter ? `editor:${props.bookId}:${props.chapter.id}` : '',
)
const canMountEditor = computed(() => Boolean(props.chapter) && !props.loading && !props.oversize)
const lineCount = computed(() => (props.body ? props.body.split('\n').length : 0))
const runeCount = computed(() => Array.from(props.body).length)
const canSplitActiveLine = computed(() => canSplitLine(activeLine.value, lineCount.value))

const destroyEngine = () => {
  mountSeq += 1
  editorMenu.closeContextMenu()
  activeLine.value = 0
  engine?.destroy()
  engine = null
}

const mountEngine = async () => {
  if (!canMountEditor.value || !editorHost.value || engine) return
  const req = ++mountSeq
  const mod = await loadEngineModule()
  if (req !== mountSeq || !canMountEditor.value || !editorHost.value || engine) return
  engine = mod.createChapterEditorEngine({
    parent: editorHost.value,
    chapterKey: chapterKey.value,
    initialDoc: props.body,
    cacheEpoch: props.cacheEpoch,
    onDocChange: (nextDoc) => emit('update:body', nextDoc),
    onSave: () => emit('save-now'),
    onBlur: () => emit('save-now'),
    onCloseSearch: () => findBar.close(true),
    onSearchMetrics: findBar.applyMetrics,
    onCursorLineChange: (line) => {
      activeLine.value = line
    },
  })
  findBar.syncEngineOnReady()
}

onMounted(() => {
  void mountEngine()
})

onBeforeUnmount(() => {
  destroyEngine()
})

watch(
  () => props.cacheEpoch,
  (epoch) => {
    engine?.setCacheEpoch(epoch)
  },
)

watch(
  () => props.bookId,
  (nextId, prevId) => {
    if (prevId && nextId !== prevId) findBar.reset()
  },
)

watch(
  [canMountEditor, editorHost],
  ([ready, host]) => {
    if (!ready || !host) {
      destroyEngine()
      return
    }
    if (!engine) void mountEngine()
  },
  { flush: 'post' },
)

watch([chapterKey, () => props.body], ([nextKey, nextBody], [prevKey]) => {
  if (!engine || !nextKey) return
  if (nextKey !== prevKey) {
    editorMenu.closeContextMenu()
    engine.switchChapter(nextKey, nextBody)
  } else {
    engine.syncExternalDoc(nextBody)
  }
})

watch(
  () => props.findRequest?.seq ?? 0,
  (seq, prev) => {
    if (!seq || seq === prev || !props.findRequest) return
    const editorHasFocus = Boolean(
      typeof document !== 'undefined' && editorHost.value?.contains(document.activeElement),
    )
    const initialQuery =
      props.findRequest.initialQuery ||
      (editorHasFocus ? engine?.getSelectedSingleLine() : undefined)
    findBar.openFind(props.findRequest.replaceMode, initialQuery)
  },
  { flush: 'sync' },
)

const handleTitleShortcutSave = (ev: KeyboardEvent) => {
  if ((ev.metaKey || ev.ctrlKey) && ev.key.toLowerCase() === 's') {
    ev.preventDefault()
    emit('save-now')
  }
}

const handleSplitActiveLine = () => {
  if (!engine) return
  const current = engine.getActiveLine()
  if (!canSplitLine(current.line, current.totalLines)) return
  emit('request-split', { line: current.line, text: current.lineText })
}
</script>

<template>
  <div
    v-if="!chapter"
    class="flex min-h-0 flex-1 items-center justify-center px-6 text-center text-caption text-muted-foreground"
  >
    {{ t('workbench.preview.empty') }}
  </div>

  <div
    v-else-if="loading"
    class="flex min-h-0 flex-1 items-center justify-center text-muted-foreground"
  >
    <Loader2 v-if="showSlowLoading" class="size-5 motion-safe:animate-spin" aria-hidden="true" />
  </div>

  <div
    v-else-if="oversize"
    data-testid="chapter-editor-oversize"
    class="flex min-h-0 flex-1 items-center justify-center p-6"
  >
    <EmptyState
      :icon="AlertTriangle"
      :title="t('workbench.editor.oversizeTitle')"
      :description="t('workbench.editor.oversizeDesc')"
    >
      <template #actions>
        <AppButton
          size="sm"
          variant="outline"
          data-testid="editor-switch-to-raw"
          @click="emit('switch-to-raw')"
        >
          {{ t('workbench.editor.switchToRawBtn') }}
        </AppButton>
      </template>
    </EmptyState>
  </div>

  <div v-else data-testid="chapter-editor" class="flex min-h-0 flex-1 flex-col bg-background">
    <div class="flex min-h-0 flex-1 flex-col gap-3 p-4">
      <div v-if="hasTitleLine" class="shrink-0 space-y-1">
        <label
          for="chapter-editor-title-input"
          class="block text-micro font-medium text-muted-foreground"
        >
          {{ t('workbench.editor.titleLabel') }}
        </label>
        <AppInput
          id="chapter-editor-title-input"
          :model-value="title"
          size="sm"
          :placeholder="t('workbench.editor.titlePlaceholder')"
          data-testid="chapter-editor-title"
          @update:model-value="emit('update:title', String($event))"
          @keydown="handleTitleShortcutSave"
          @blur="emit('save-now')"
        />
      </div>

      <div class="relative flex min-h-0 flex-1 flex-col overflow-hidden">
        <ChapterFindBar
          :find="findBar.find"
          replaceable
          :replace-open="findBar.replaceOpen.value"
          :replace-text="findBar.replaceText.value"
          :replace-focus-seq="findBar.replaceFocusSeq.value"
          @update:query="findBar.setQuery"
          @update:match-case="findBar.setMatchCase"
          @update:regex="findBar.setRegex"
          @update:replace-open="findBar.setReplaceOpen"
          @update:replace-text="findBar.setReplaceText"
          @prev="findBar.findPrev"
          @next="findBar.findNext"
          @replace-one="findBar.replaceOne"
          @replace-all="findBar.replaceAll"
          @promote-book-search="findBar.promoteToBookSearch"
          @close="findBar.close(true)"
        />
        <div
          ref="editorHost"
          class="flex min-h-0 flex-1 flex-col overflow-hidden"
          @contextmenu="editorMenu.openFromEvent"
        />
      </div>
    </div>

    <div
      data-testid="chapter-editor-status-bar"
      class="flex h-9 shrink-0 items-center justify-between gap-3 border-t border-border bg-card/70 px-4 text-micro text-muted-foreground tabular-nums"
    >
      <div class="flex items-center gap-2.5">
        <span>{{ t('workbench.editor.linesCount', { count: formatCount(lineCount) }) }}</span>
        <span aria-hidden="true">·</span>
        <span>{{ t('workbench.editor.runesCount', { count: formatCount(runeCount) }) }}</span>
      </div>

      <div class="flex items-center gap-2">
        <span
          v-if="status === 'saving'"
          data-testid="editor-status-saving"
          class="inline-flex items-center gap-1 text-muted-foreground"
        >
          <Loader2 class="size-3 motion-safe:animate-spin" aria-hidden="true" />
          <span>{{ t('workbench.editor.statusSaving') }}</span>
        </span>
        <span
          v-else-if="status === 'saved'"
          data-testid="editor-status-saved"
          class="inline-flex items-center gap-1 text-tone-success-fg"
        >
          <Check class="size-3" aria-hidden="true" />
          <span>{{ t('workbench.editor.statusSaved') }}</span>
        </span>
        <span
          v-else-if="status === 'dirty'"
          data-testid="editor-status-dirty"
          class="text-tone-warning-fg"
        >
          {{ t('workbench.editor.statusDirty') }}
        </span>
        <span
          v-else-if="status === 'error'"
          data-testid="editor-status-error"
          :title="error || undefined"
          class="max-w-52 truncate text-tone-danger-fg"
        >
          {{ error || t('workbench.editor.statusError') }}
        </span>

        <AppButton
          type="button"
          size="icon-xs"
          variant="ghost"
          :disabled="!canSplitActiveLine"
          :aria-label="t('workbench.preview.contextSplitHere')"
          :title="t('workbench.preview.contextSplitHere')"
          data-testid="chapter-editor-split-btn"
          class="size-6 text-muted-foreground hover:text-foreground"
          @click="handleSplitActiveLine"
        >
          <ScissorsLineDashed class="size-3.5" aria-hidden="true" />
        </AppButton>

        <AppButton
          type="button"
          size="icon-xs"
          variant="ghost"
          :aria-label="t('workbench.editor.findBtn')"
          :title="t('workbench.editor.findBtn')"
          data-testid="chapter-editor-find-btn"
          class="size-6 text-muted-foreground hover:text-foreground"
          @click="findBar.openFind(false)"
        >
          <Search class="size-3.5" aria-hidden="true" />
        </AppButton>

        <AppButton
          v-if="status === 'dirty' || status === 'error'"
          type="button"
          size="xs"
          variant="outline"
          data-testid="chapter-editor-save-btn"
          class="h-6 px-2 text-micro"
          @click="emit('save-now')"
        >
          <Save class="size-3" aria-hidden="true" />
          <span>
            {{
              status === 'error'
                ? t('workbench.editor.retrySave')
                : t('workbench.editor.saveNowBtn')
            }}
          </span>
        </AppButton>
      </div>
    </div>
  </div>
</template>
