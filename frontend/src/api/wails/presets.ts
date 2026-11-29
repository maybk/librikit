import * as PresetAPI from '@bindings/librikit/internal/api/presetapi'
import type { PresetPort } from '@/api/ports'
import type {
  ImportConflictStrategy,
  ImportPreviewEntry,
  ImportResult,
  PresetItem,
  PresetKind,
  RuleMatchHit,
} from '@/types/preset'
import {
  normalizeImportPreviewEntry,
  normalizeImportResult,
  normalizePresetItem,
  normalizeRuleMatchHit,
  toNativePresetItem,
} from './mappers/taskPresetMapper'

export const presetApi: PresetPort = {
  async list(kind: PresetKind | '' = ''): Promise<PresetItem[]> {
    const items = await PresetAPI.List(kind)
    return Array.isArray(items) ? items.map(normalizePresetItem) : []
  },

  async get(id: string): Promise<PresetItem> {
    return normalizePresetItem(await PresetAPI.Get(id))
  },

  async save(item: PresetItem): Promise<PresetItem> {
    return normalizePresetItem(await PresetAPI.Save(toNativePresetItem(item)))
  },

  async reorder(kind: PresetKind, orderedIds: string[]): Promise<PresetItem[]> {
    const items = await PresetAPI.Reorder(kind, orderedIds)
    return Array.isArray(items) ? items.map(normalizePresetItem) : []
  },

  async duplicate(id: string, newName = ''): Promise<PresetItem> {
    return normalizePresetItem(await PresetAPI.Duplicate(id, newName))
  },

  async delete(id: string): Promise<void> {
    await PresetAPI.Delete(id)
  },

  async restoreDefaults(): Promise<void> {
    await PresetAPI.RestoreDefaults()
  },

  async testRule(item: PresetItem, sampleText: string): Promise<RuleMatchHit[]> {
    const hits = await PresetAPI.TestRule(toNativePresetItem(item), sampleText)
    return Array.isArray(hits) ? hits.map(normalizeRuleMatchHit) : []
  },

  async exportItems(ids: string[], includeRefs: boolean): Promise<string> {
    return String(await PresetAPI.Export(ids, includeRefs))
  },

  async previewImport(rawJson: string): Promise<ImportPreviewEntry[]> {
    const entries = await PresetAPI.PreviewImport(rawJson)
    return Array.isArray(entries) ? entries.map(normalizeImportPreviewEntry) : []
  },

  async confirmImport(rawJson: string, onConflict: ImportConflictStrategy): Promise<ImportResult> {
    return normalizeImportResult(await PresetAPI.ConfirmImport(rawJson, onConflict))
  },
}
