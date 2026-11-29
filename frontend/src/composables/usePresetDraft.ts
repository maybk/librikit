import { ref, watch, type Ref } from 'vue'
import type { PresetItem } from '@/types/preset'
import { deepClone } from '@/utils/clone'

function stripListMeta(item: PresetItem): Omit<PresetItem, 'order' | 'enabled' | 'updatedAt'> {
  const { order: _order, enabled: _enabled, updatedAt: _updatedAt, ...rest } = item
  return rest
}

function isDeepEqual(a: unknown, b: unknown): boolean {
  if (Object.is(a, b)) return true
  if (typeof a !== 'object' || typeof b !== 'object' || a === null || b === null) return false
  if (Array.isArray(a) || Array.isArray(b)) {
    if (!Array.isArray(a) || !Array.isArray(b) || a.length !== b.length) return false
    return a.every((item, idx) => isDeepEqual(item, b[idx]))
  }
  const mapA = new Map(Object.entries(a))
  const mapB = new Map(Object.entries(b))
  const keys = new Set([...mapA.keys(), ...mapB.keys()])
  for (const key of keys) {
    if (!isDeepEqual(mapA.get(key), mapB.get(key))) return false
  }
  return true
}

function isListMetaOnlyChange(prev: PresetItem, next: PresetItem): boolean {
  if (!prev.id || prev.id !== next.id) return false
  return isDeepEqual(stripListMeta(prev), stripListMeta(next))
}

/**
 * 预设编辑器草稿同步：
 * - 切换预设、保存内容或恢复默认时全量重建草稿；
 * - 左侧列表仅触发拖拽调序或启停开关时，仅同步 order/enabled/updatedAt，保留用户未保存的表单编辑并避免编辑器闪烁。
 */
export function usePresetDraft(
  source: () => PresetItem,
  normalize?: (item: PresetItem) => PresetItem,
): Ref<PresetItem> {
  const buildDraft = (item: PresetItem): PresetItem =>
    normalize ? normalize(item) : deepClone(item)

  const draft = ref<PresetItem>(buildDraft(source()))

  watch(source, (next, prev) => {
    if (prev && isListMetaOnlyChange(prev, next)) {
      draft.value.order = next.order
      draft.value.enabled = next.enabled
      draft.value.updatedAt = next.updatedAt
      return
    }
    draft.value = buildDraft(next)
  })

  return draft
}
