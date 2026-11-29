import type { PresetPort } from '@/api/ports'
import type {
  ImportConflictStrategy,
  ImportPreviewEntry,
  ImportResult,
  PresetItem,
  PresetKind,
  RuleMatchHit,
} from '@/types/preset'
import { deepClone } from '@/utils/clone'
import { reorderById } from '@/utils/list'
import { createPreviewPresets } from './fixtures/bookFixture'

let items: PresetItem[] = createPreviewPresets()
let userSeq = 1

export function resetPreviewPresets() {
  items = createPreviewPresets()
  userSeq = 1
}

function compilePattern(item: PresetItem): RegExp {
  const raw = item.pattern?.trim() || ''
  if (!raw) throw new Error(JSON.stringify({ code: 'preset.invalid' }))
  if (item.syntax === 'template') {
    const escaped = raw.replace(/[.*+?^${}()|[\]\\]/g, '\\$&').replace(/\\\*/g, '.+')
    return new RegExp(`^\\s*${escaped}\\s*$`, item.ignoreCase ? 'i' : '')
  }
  return new RegExp(raw, item.ignoreCase ? 'i' : '')
}

function parseImportEntries(rawJson: string): ImportPreviewEntry[] {
  const parsed: unknown = JSON.parse(rawJson)
  const candidates: Array<{ item: PresetItem; sourceKind: 'librikit' | 'legado' }> = []
  if (Array.isArray(parsed)) {
    for (const entry of parsed) {
      if (entry && typeof entry === 'object' && 'rule' in entry) {
        const obj = entry as Record<string, unknown>
        candidates.push({
          sourceKind: 'legado',
          item: {
            schema: 'librikit/preset',
            version: 1,
            kind: 'rule',
            id: `user:legado-${userSeq++}`,
            name: typeof obj.name === 'string' && obj.name.trim() ? obj.name : 'Imported Rule',
            enabled: obj.enable !== false,
            level: 'chapter',
            syntax: 'regex',
            pattern: typeof obj.rule === 'string' ? obj.rule : '',
            example: typeof obj.example === 'string' ? obj.example : undefined,
          },
        })
      }
    }
  } else if (parsed && typeof parsed === 'object') {
    const obj = parsed as Record<string, unknown>
    if (obj.schema === 'librikit/bundle' && Array.isArray(obj.items)) {
      for (const entry of obj.items) {
        if (entry && typeof entry === 'object') {
          candidates.push({ sourceKind: 'librikit', item: entry as PresetItem })
        }
      }
    } else if (obj.schema === 'librikit/preset' && typeof obj.kind === 'string') {
      const candidate: PresetItem = {
        schema: 'librikit/preset',
        version: typeof obj.version === 'number' ? obj.version : 1,
        kind:
          obj.kind === 'cleanset' || obj.kind === 'naming' || obj.kind === 'recipe'
            ? obj.kind
            : 'rule',
        id: typeof obj.id === 'string' ? obj.id : `user:import-${userSeq++}`,
        name: typeof obj.name === 'string' ? obj.name : undefined,
        enabled: obj.enabled !== false,
        pattern: typeof obj.pattern === 'string' ? obj.pattern : undefined,
        template: typeof obj.template === 'string' ? obj.template : undefined,
      }
      candidates.push({ sourceKind: 'librikit', item: candidate })
    }
  }

  return candidates.map(({ item, sourceKind }) => {
    const conflict = items.some((existing) => existing.name && existing.name === item.name)
    return {
      item: { ...item, builtin: false },
      status: conflict ? 'conflict' : 'new',
      sourceKind,
    }
  })
}

export const presetApi: PresetPort = {
  async list(kind: PresetKind | '' = ''): Promise<PresetItem[]> {
    const filtered = kind ? items.filter((item) => item.kind === kind) : items
    return filtered.map((item) => deepClone(item))
  },

  async get(id: string): Promise<PresetItem> {
    const found = items.find((item) => item.id === id)
    if (!found) throw new Error(JSON.stringify({ code: 'not_found' }))
    return deepClone(found)
  },

  async save(item: PresetItem): Promise<PresetItem> {
    const existing = items.find((entry) => entry.id === item.id)
    if (existing?.builtin) {
      existing.enabled = item.enabled
      existing.order = item.order ?? existing.order
      return deepClone(existing)
    }
    const now = new Date().toISOString()
    const next: PresetItem = {
      ...deepClone(item),
      schema: 'librikit/preset',
      version: 1,
      builtin: false,
      id: item.id || `user:preview-${userSeq++}`,
      createdAt: existing?.createdAt ?? now,
      updatedAt: now,
    }
    if (existing) {
      items = items.map((entry) => (entry.id === next.id ? next : entry))
    } else {
      items = [...items, next]
    }
    return deepClone(next)
  },

  async reorder(kind: PresetKind, orderedIds: string[]): Promise<PresetItem[]> {
    const currentKind = items
      .filter((entry) => entry.kind === kind)
      .sort((a, b) => (a.order ?? 0) - (b.order ?? 0) || a.id.localeCompare(b.id))
    const reordered = reorderById(currentKind, orderedIds).map((entry, idx) => ({
      ...entry,
      order: (idx + 1) * 10,
    }))
    const byId = new Map(reordered.map((entry) => [entry.id, entry]))
    items = items.map((entry) => byId.get(entry.id) ?? entry)
    return reordered.map((entry) => deepClone(entry))
  },

  async duplicate(id: string, newName = ''): Promise<PresetItem> {
    const src = items.find((entry) => entry.id === id)
    if (!src) throw new Error(JSON.stringify({ code: 'not_found' }))
    const now = new Date().toISOString()
    const copy: PresetItem = {
      ...deepClone(src),
      id: `user:preview-${userSeq++}`,
      builtin: false,
      nameKey: undefined,
      name: newName.trim() || `${src.name || src.id.replace(/^builtin:/, '')} (Copy)`,
      createdAt: now,
      updatedAt: now,
    }
    items = [...items, copy]
    return deepClone(copy)
  },

  async delete(id: string): Promise<void> {
    const found = items.find((entry) => entry.id === id)
    if (found?.builtin) throw new Error(JSON.stringify({ code: 'preset.read_only' }))
    items = items.filter((entry) => entry.id !== id)
  },

  async restoreDefaults(): Promise<void> {
    const userItems = items.filter((entry) => !entry.builtin)
    items = [...createPreviewPresets(), ...userItems]
  },

  async testRule(item: PresetItem, sampleText: string): Promise<RuleMatchHit[]> {
    const re = compilePattern(item)
    const lines = sampleText.split(/\r?\n/)
    const hits: RuleMatchHit[] = []
    for (let i = 0; i < lines.length; i += 1) {
      const line = lines[i] ?? ''
      if (!line.trim()) continue
      if (re.test(line)) {
        const numMatch = line.match(/\d+/)
        hits.push({
          line: i,
          raw: line,
          display: line.trim(),
          ordinal: numMatch ? Number.parseInt(numMatch[0], 10) : null,
        })
      }
    }
    return hits
  },

  async exportItems(ids: string[], _includeRefs: boolean): Promise<string> {
    const selected = items.filter((entry) => ids.includes(entry.id))
    return JSON.stringify(
      {
        schema: 'librikit/bundle',
        version: 1,
        items: selected,
      },
      null,
      2,
    )
  },

  async previewImport(rawJson: string): Promise<ImportPreviewEntry[]> {
    return parseImportEntries(rawJson)
  },

  async confirmImport(rawJson: string, onConflict: ImportConflictStrategy): Promise<ImportResult> {
    const entries = parseImportEntries(rawJson)
    const imported: PresetItem[] = []
    let skipped = 0
    for (const entry of entries) {
      if (entry.status === 'invalid') {
        skipped += 1
        continue
      }
      if (entry.status === 'conflict' && onConflict === 'skip') {
        skipped += 1
        continue
      }
      const next: PresetItem = {
        ...entry.item,
        id: `user:import-${userSeq++}`,
        name:
          entry.status === 'conflict' && onConflict === 'rename'
            ? `${entry.item.name} (Imported)`
            : entry.item.name,
      }
      items = [...items, next]
      imported.push(deepClone(next))
    }
    return { imported, skipped }
  },
}
