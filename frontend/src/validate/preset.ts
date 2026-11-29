import * as v from 'valibot'
import type { PresetItem } from '@/types/preset'

const NonEmptyName = v.pipe(v.string(), v.trim(), v.minLength(1), v.maxLength(120))
const RulePattern = v.pipe(v.string(), v.trim(), v.minLength(1), v.maxLength(2048))
const NamingTemplate = v.pipe(v.string(), v.trim(), v.minLength(1), v.maxLength(200))

export type PresetValidationIssue =
  | 'nameRequired'
  | 'patternRequired'
  | 'templateRequired'
  | 'invalidJson'
  | 'importTooLarge'

const MAX_IMPORT_BYTES = 1024 * 1024

export function validatePresetDraft(item: PresetItem): PresetValidationIssue | null {
  if (!item.builtin && !v.safeParse(NonEmptyName, item.name ?? '').success) {
    return 'nameRequired'
  }
  if (item.kind === 'rule' && !v.safeParse(RulePattern, item.pattern ?? '').success) {
    return 'patternRequired'
  }
  if (item.kind === 'naming' && !v.safeParse(NamingTemplate, item.template ?? '').success) {
    return 'templateRequired'
  }
  return null
}

export function validateImportPayload(raw: string): PresetValidationIssue | null {
  if (new TextEncoder().encode(raw).length > MAX_IMPORT_BYTES) {
    return 'importTooLarge'
  }
  try {
    JSON.parse(raw)
    return null
  } catch {
    return 'invalidJson'
  }
}
