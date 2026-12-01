import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { mergeApi } from '@/api/merge'
import { t } from '@/lib/i18n'
import { useNoticeStore } from '@/stores/useNoticeStore'
import { usePresetsStore } from '@/stores/usePresetsStore'
import { useSettingsStore } from '@/stores/useSettingsStore'
import { useTasksStore } from '@/stores/useTasksStore'
import type { ScannedFile } from '@/types/merge'
import type { ConflictPolicy, DefaultOutputMode } from '@/types/settings'

export const useBatchStore = defineStore('batch', () => {
  const noticeStore = useNoticeStore()
  const presetsStore = usePresetsStore()
  const settingsStore = useSettingsStore()
  const tasksStore = useTasksStore()

  const files = ref<ScannedFile[]>([])
  const recipeId = ref('')
  const useCustomOutput = ref(false)
  const outputMode = ref<DefaultOutputMode>('beside')
  const outputPath = ref('')
  const conflictOverride = ref<ConflictPolicy | ''>('')
  const isScanning = ref(false)
  const isSubmitting = ref(false)

  const selectedRecipe = computed(() =>
    recipeId.value ? presetsStore.getById(recipeId.value) : undefined,
  )

  const hasBrokenRecipeRefs = computed(() => (selectedRecipe.value?.brokenRefs?.length ?? 0) > 0)

  const needsCustomOutputPath = computed(
    () => useCustomOutput.value && outputMode.value === 'custom' && !outputPath.value.trim(),
  )

  const canSubmit = computed(
    () =>
      files.value.length > 0 &&
      Boolean(recipeId.value) &&
      !hasBrokenRecipeRefs.value &&
      !needsCustomOutputPath.value &&
      !isSubmitting.value,
  )

  const ensureDefaultRecipe = () => {
    if (recipeId.value) return
    const pref = settingsStore.settings.defaultRecipe
    if (pref && presetsStore.getById(pref)) {
      recipeId.value = pref
      return
    }
    if (presetsStore.recipes[0]) {
      recipeId.value = presetsStore.recipes[0].id
    }
  }

  const addPaths = async (paths: string[]): Promise<void> => {
    if (paths.length === 0) return
    isScanning.value = true
    try {
      const scanned = await mergeApi.scan(paths)
      const existing = new Set(files.value.map((f) => f.path))
      const appended = scanned.filter((item) => !existing.has(item.path))
      files.value = [...files.value, ...appended]
      ensureDefaultRecipe()
    } catch (err) {
      noticeStore.showError(err, t('batch.notices.scanFailed'))
    } finally {
      isScanning.value = false
    }
  }

  const removeFile = (path: string) => {
    files.value = files.value.filter((item) => item.path !== path)
  }

  const clear = () => {
    files.value = []
  }

  const submit = async (): Promise<string | null> => {
    if (!canSubmit.value) return null
    isSubmitting.value = true
    try {
      const created = await tasksStore.submitBatch({
        paths: files.value.map((f) => f.path),
        recipeId: recipeId.value,
        outputOverride: useCustomOutput.value
          ? { mode: outputMode.value, path: outputPath.value.trim(), createSubdir: true }
          : null,
        conflictOverride: conflictOverride.value,
      })
      if (!created || created.length === 0) return null
      const batchId = created[0]?.batchId ?? ''
      noticeStore.showSuccess(t('batch.notices.submitted', { count: String(created.length) }))
      files.value = []
      return batchId
    } finally {
      isSubmitting.value = false
    }
  }

  return {
    files,
    recipeId,
    useCustomOutput,
    outputMode,
    outputPath,
    conflictOverride,
    isScanning,
    isSubmitting,
    selectedRecipe,
    hasBrokenRecipeRefs,
    needsCustomOutputPath,
    canSubmit,
    ensureDefaultRecipe,
    addPaths,
    removeFile,
    clear,
    submit,
  }
})
