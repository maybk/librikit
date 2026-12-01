import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { presetApi } from '@/api/presets'
import { t } from '@/lib/i18n'
import { useNoticeStore } from '@/stores/useNoticeStore'
import type {
  ImportConflictStrategy,
  ImportPreviewEntry,
  ImportResult,
  PresetItem,
  PresetKind,
  RuleMatchHit,
} from '@/types/preset'
import { moveItem, reorderById } from '@/utils/list'

function sortPresets(list: readonly PresetItem[]): PresetItem[] {
  return [...list].sort((a, b) => {
    const orderDiff = (a.order ?? 0) - (b.order ?? 0)
    if (orderDiff !== 0) return orderDiff
    return a.id.localeCompare(b.id)
  })
}

const PRESET_MUTATION_NOTICE_KEY = 'presets:mutation'

export const usePresetsStore = defineStore('presets', () => {
  const noticeStore = useNoticeStore()
  const items = ref<PresetItem[]>([])
  const loading = ref(false)
  const loaded = ref(false)
  const pendingReorders = ref(0)
  const isReordering = computed(() => pendingReorders.value > 0)

  const stateSeqByKind: Record<PresetKind, number> = {
    rule: 0,
    cleanset: 0,
    naming: 0,
    recipe: 0,
  }
  const pendingByKind: Record<PresetKind, number> = {
    rule: 0,
    cleanset: 0,
    naming: 0,
    recipe: 0,
  }
  const rollbackSnapshotByKind: Partial<Record<PresetKind, PresetItem[]>> = {}
  const toggleSeqById = new Map<string, number>()
  let reorderQueue: Promise<void> = Promise.resolve()
  let inFlightLoad: Promise<void> | null = null
  let loadSeq = 0

  const invalidateKindReorder = (kind: PresetKind) => {
    stateSeqByKind[kind] += 1
    delete rollbackSnapshotByKind[kind]
  }

  const bumpAllReorderSeq = () => {
    invalidateKindReorder('rule')
    invalidateKindReorder('cleanset')
    invalidateKindReorder('naming')
    invalidateKindReorder('recipe')
  }

  const rules = computed(() => sortPresets(items.value.filter((i) => i.kind === 'rule')))
  const cleansets = computed(() => sortPresets(items.value.filter((i) => i.kind === 'cleanset')))
  const naming = computed(() => sortPresets(items.value.filter((i) => i.kind === 'naming')))
  const recipes = computed(() => sortPresets(items.value.filter((i) => i.kind === 'recipe')))

  const getById = (id: string): PresetItem | undefined => items.value.find((i) => i.id === id)

  const listByKind = (kind: PresetKind): PresetItem[] => {
    switch (kind) {
      case 'rule':
        return rules.value
      case 'cleanset':
        return cleansets.value
      case 'naming':
        return naming.value
      case 'recipe':
        return recipes.value
    }
  }

  const replaceKindItems = (kind: PresetKind, nextKindItems: readonly PresetItem[]) => {
    const others = items.value.filter((item) => item.kind !== kind)
    items.value = [...others, ...nextKindItems]
  }

  const loadAll = async (force = false): Promise<void> => {
    if (!force && inFlightLoad) return inFlightLoad
    const seq = ++loadSeq
    const showInitialLoading = !loaded.value
    if (showInitialLoading) loading.value = true
    const run = (async () => {
      try {
        const list = await presetApi.list('')
        if (seq !== loadSeq) return
        items.value = list
        toggleSeqById.clear()
        bumpAllReorderSeq()
        loaded.value = true
      } catch (err) {
        if (seq === loadSeq) {
          noticeStore.showError(err, t('presets.notices.loadFailed'))
        }
      } finally {
        if (seq === loadSeq) {
          if (showInitialLoading) loading.value = false
          inFlightLoad = null
        }
      }
    })()
    inFlightLoad = run
    return run
  }

  const upsertLocal = (saved: PresetItem) => {
    invalidateKindReorder(saved.kind)
    const idx = items.value.findIndex((i) => i.id === saved.id)
    if (idx >= 0) {
      items.value = items.value.map((i) => (i.id === saved.id ? saved : i))
    } else {
      items.value = [...items.value, saved]
    }
  }

  const saveItem = async (draft: PresetItem): Promise<PresetItem | null> => {
    try {
      const saved = await presetApi.save(draft)
      toggleSeqById.delete(saved.id)
      upsertLocal(saved)
      noticeStore.showSuccess(t('presets.notices.saved'), {
        replaceKey: PRESET_MUTATION_NOTICE_KEY,
      })
      return saved
    } catch (err) {
      noticeStore.showError(err, {
        title: t('presets.notices.saveFailed'),
        replaceKey: PRESET_MUTATION_NOTICE_KEY,
      })
      return null
    }
  }

  const toggleEnabled = async (item: PresetItem, enabled: boolean): Promise<void> => {
    const seq = (toggleSeqById.get(item.id) ?? 0) + 1
    toggleSeqById.set(item.id, seq)
    const previous = items.value.find((i) => i.id === item.id) ?? item
    const optimistic: PresetItem = { ...previous, enabled }
    upsertLocal(optimistic)
    try {
      const saved = await presetApi.save(optimistic)
      if (toggleSeqById.get(saved.id) === seq) {
        upsertLocal(saved)
      }
    } catch (err) {
      if (toggleSeqById.get(item.id) === seq) {
        upsertLocal(previous)
      }
      noticeStore.showError(err, {
        title: t('presets.notices.saveFailed'),
        replaceKey: PRESET_MUTATION_NOTICE_KEY,
      })
    }
  }

  const reorderKind = (kind: PresetKind, orderedIds: string[]): Promise<boolean> => {
    const current = listByKind(kind)
    if (current.length <= 1) return Promise.resolve(true)

    const reordered = reorderById(current, orderedIds)
    let changed = false
    const optimistic = reordered.map((item, idx) => {
      const nextOrder = (idx + 1) * 10
      if (item.order === nextOrder && current[idx]?.id === item.id) {
        return item
      }
      changed = true
      return item.order === nextOrder ? item : { ...item, order: nextOrder }
    })
    if (!changed) return Promise.resolve(true)

    if (!rollbackSnapshotByKind[kind]) {
      rollbackSnapshotByKind[kind] = current
    }
    const canonicalIds = optimistic.map((item) => item.id)
    const reqSeq = ++stateSeqByKind[kind]
    // 同步乐观落位，确保拖拽松手与 Vue 同帧完成渲染，杜绝先弹回再抖动。
    replaceKindItems(kind, optimistic)

    pendingByKind[kind] += 1
    pendingReorders.value += 1
    let succeeded = false
    const run = reorderQueue.then(async () => {
      try {
        const saved = await presetApi.reorder(kind, canonicalIds)
        if (stateSeqByKind[kind] === reqSeq) {
          delete rollbackSnapshotByKind[kind]
          replaceKindItems(kind, saved)
        } else if (pendingByKind[kind] > 1 && rollbackSnapshotByKind[kind]) {
          rollbackSnapshotByKind[kind] = saved
        }
        succeeded = true
      } catch (err) {
        noticeStore.showError(err, {
          title: t('presets.notices.reorderFailed'),
          replaceKey: PRESET_MUTATION_NOTICE_KEY,
        })
        if (pendingByKind[kind] === 1) {
          const rollback =
            stateSeqByKind[kind] === reqSeq ? rollbackSnapshotByKind[kind] : undefined
          delete rollbackSnapshotByKind[kind]
          if (rollback) {
            replaceKindItems(kind, rollback)
          }
          await loadAll(true)
        }
      } finally {
        pendingByKind[kind] = Math.max(0, pendingByKind[kind] - 1)
        pendingReorders.value = Math.max(0, pendingReorders.value - 1)
      }
    })
    reorderQueue = run
    return run.then(() => succeeded)
  }

  const moveKindItem = (kind: PresetKind, oldIndex: number, newIndex: number): Promise<boolean> => {
    const current = listByKind(kind)
    if (
      oldIndex < 0 ||
      oldIndex >= current.length ||
      newIndex < 0 ||
      newIndex >= current.length ||
      oldIndex === newIndex
    ) {
      return Promise.resolve(true)
    }
    const nextIds = moveItem(current, oldIndex, newIndex).map((item) => item.id)
    return reorderKind(kind, nextIds)
  }

  const duplicateItem = async (id: string, newName = ''): Promise<PresetItem | null> => {
    try {
      const copy = await presetApi.duplicate(id, newName)
      upsertLocal(copy)
      noticeStore.showSuccess(t('presets.notices.duplicated'), {
        replaceKey: PRESET_MUTATION_NOTICE_KEY,
      })
      return copy
    } catch (err) {
      noticeStore.showError(err, {
        title: t('presets.notices.duplicateFailed'),
        replaceKey: PRESET_MUTATION_NOTICE_KEY,
      })
      return null
    }
  }

  const deleteItem = async (id: string): Promise<boolean> => {
    try {
      await presetApi.delete(id)
      toggleSeqById.delete(id)
      items.value = items.value.filter((i) => i.id !== id)
      await loadAll(true)
      noticeStore.showSuccess(t('presets.notices.deleted'), {
        replaceKey: PRESET_MUTATION_NOTICE_KEY,
      })
      return true
    } catch (err) {
      noticeStore.showError(err, {
        title: t('presets.notices.deleteFailed'),
        replaceKey: PRESET_MUTATION_NOTICE_KEY,
      })
      return false
    }
  }

  const restoreDefaults = async (): Promise<boolean> => {
    try {
      await presetApi.restoreDefaults()
      await loadAll(true)
      noticeStore.showSuccess(t('presets.notices.restoredDefaults'), {
        replaceKey: PRESET_MUTATION_NOTICE_KEY,
      })
      return true
    } catch (err) {
      noticeStore.showError(err, {
        title: t('presets.notices.restoreFailed'),
        replaceKey: PRESET_MUTATION_NOTICE_KEY,
      })
      return false
    }
  }

  const testRule = async (item: PresetItem, sampleText: string): Promise<RuleMatchHit[]> => {
    return presetApi.testRule(item, sampleText)
  }

  const exportItems = async (ids: string[], includeRefs = true): Promise<string | null> => {
    try {
      return await presetApi.exportItems(ids, includeRefs)
    } catch (err) {
      noticeStore.showError(err, t('presets.notices.exportFailed'))
      return null
    }
  }

  const previewImport = async (rawJson: string): Promise<ImportPreviewEntry[] | null> => {
    try {
      return await presetApi.previewImport(rawJson)
    } catch (err) {
      noticeStore.showError(err, t('presets.notices.importFailed'))
      return null
    }
  }

  const confirmImport = async (
    rawJson: string,
    onConflict: ImportConflictStrategy,
  ): Promise<ImportResult | null> => {
    try {
      const res = await presetApi.confirmImport(rawJson, onConflict)
      await loadAll(true)
      noticeStore.showSuccess(
        t('presets.notices.importedCount', {
          imported: String(res.imported.length),
          skipped: String(res.skipped),
        }),
        { replaceKey: PRESET_MUTATION_NOTICE_KEY },
      )
      return res
    } catch (err) {
      noticeStore.showError(err, {
        title: t('presets.notices.importFailed'),
        replaceKey: PRESET_MUTATION_NOTICE_KEY,
      })
      return null
    }
  }

  return {
    items,
    loading,
    loaded,
    isReordering,
    rules,
    cleansets,
    naming,
    recipes,
    getById,
    listByKind,
    loadAll,
    saveItem,
    toggleEnabled,
    reorderKind,
    moveKindItem,
    duplicateItem,
    deleteItem,
    restoreDefaults,
    testRule,
    exportItems,
    previewImport,
    confirmImport,
  }
})
