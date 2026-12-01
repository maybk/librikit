import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { presetApi } from '@/api/presets'
import { useNoticeStore } from '@/stores/useNoticeStore'
import { usePresetsStore } from '@/stores/usePresetsStore'
import type { PresetItem } from '@/types/preset'

function createDeferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason?: unknown) => void
  const promise = new Promise<T>((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

describe('usePresetsStore', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })
  it('supports builtin duplicate, rule test, Legado JSON import, and restoreDefaults', async () => {
    const store = usePresetsStore()
    await store.loadAll()

    expect(store.rules.length).toBeGreaterThan(0)
    expect(store.recipes.length).toBeGreaterThan(0)

    const dup = await store.duplicateItem('builtin:cn-chapter', 'Custom Chapter Rule')
    expect(dup).not.toBeNull()
    expect(dup?.builtin).toBe(false)

    const hits = await store.testRule(dup!, '第一章 启程\n正文内容\n第二章 风暴')
    expect(hits.length).toBe(2)

    const legadoJson = JSON.stringify([
      { name: 'Legado Test', rule: '^Episode\\s+\\d+', enable: true },
    ])
    const preview = await store.previewImport(legadoJson)
    expect(preview?.length).toBe(1)
    expect(preview?.[0]?.sourceKind).toBe('legado')

    const imported = await store.confirmImport(legadoJson, 'rename')
    expect(imported?.imported.length).toBe(1)

    await store.restoreDefaults()
    expect(store.rules.some((r) => r.name === 'Custom Chapter Rule')).toBe(true)
  })

  it('reorders synchronously with optimistic update and persists in a single atomic IPC call', async () => {
    const store = usePresetsStore()
    await store.loadAll()
    const initialIds = store.rules.map((item) => item.id)
    expect(initialIds.length).toBeGreaterThanOrEqual(3)

    const deferred = createDeferred<PresetItem[]>()
    const reorderSpy = vi.spyOn(presetApi, 'reorder').mockReturnValueOnce(deferred.promise)

    const pending = store.moveKindItem('rule', 0, 2)

    // 同步完成乐观重排，无需等待 IPC 返回即可渲染新顺序。
    const expectedIds = [initialIds[1]!, initialIds[2]!, initialIds[0]!, ...initialIds.slice(3)]
    expect(store.rules.map((item) => item.id)).toEqual(expectedIds)
    expect(store.isReordering).toBe(true)

    const canonical = store.rules.map((item, idx) => ({ ...item, order: (idx + 1) * 10 }))
    deferred.resolve(canonical)
    const ok = await pending

    expect(ok).toBe(true)
    expect(store.isReordering).toBe(false)
    expect(reorderSpy).toHaveBeenCalledTimes(1)
    expect(reorderSpy).toHaveBeenCalledWith('rule', expectedIds)
    expect(store.rules.map((item) => item.id)).toEqual(expectedIds)
  })

  it('serializes rapid reorders and ignores stale responses without flickering', async () => {
    const store = usePresetsStore()
    await store.loadAll()
    const initialIds = store.rules.map((item) => item.id)
    expect(initialIds.length).toBeGreaterThanOrEqual(3)

    const firstDeferred = createDeferred<PresetItem[]>()
    const secondDeferred = createDeferred<PresetItem[]>()
    const reorderSpy = vi
      .spyOn(presetApi, 'reorder')
      .mockReturnValueOnce(firstDeferred.promise)
      .mockReturnValueOnce(secondDeferred.promise)

    const p1 = store.moveKindItem('rule', 0, 1)
    const afterFirstIds = store.rules.map((item) => item.id)
    const afterFirstSnapshot = store.rules.map((item) => ({ ...item }))

    const p2 = store.moveKindItem('rule', 1, 2)
    const afterSecondIds = store.rules.map((item) => item.id)
    const afterSecondSnapshot = store.rules.map((item) => ({ ...item }))

    // 第二次请求必须排队等待第一次完成后再派发。
    await Promise.resolve()
    expect(reorderSpy).toHaveBeenCalledTimes(1)
    expect(reorderSpy).toHaveBeenNthCalledWith(1, 'rule', afterFirstIds)

    // 第一次返回旧顺序时，前端必须保持最新乐观顺序不回跳。
    firstDeferred.resolve(afterFirstSnapshot)
    await p1
    await Promise.resolve()
    expect(store.rules.map((item) => item.id)).toEqual(afterSecondIds)
    expect(reorderSpy).toHaveBeenCalledTimes(2)
    expect(reorderSpy).toHaveBeenNthCalledWith(2, 'rule', afterSecondIds)

    secondDeferred.resolve(afterSecondSnapshot)
    await p2
    expect(store.rules.map((item) => item.id)).toEqual(afterSecondIds)
    expect(store.isReordering).toBe(false)
  })

  it('rolls back order and shows error notice when reorder persistence fails', async () => {
    const store = usePresetsStore()
    const noticeStore = useNoticeStore()
    await store.loadAll()
    const initialIds = store.rules.map((item) => item.id)
    expect(initialIds.length).toBeGreaterThanOrEqual(2)

    vi.spyOn(presetApi, 'reorder').mockRejectedValueOnce(new Error('disk full'))

    const ok = await store.moveKindItem('rule', 0, 1)
    expect(ok).toBe(false)
    expect(store.isReordering).toBe(false)
    expect(store.rules.map((item) => item.id)).toEqual(initialIds)
    expect(noticeStore.notices.at(-1)?.tone).toBe('error')
  })

  it('skips IPC when reorder produces no order change', async () => {
    const store = usePresetsStore()
    await store.loadAll()
    const reorderSpy = vi.spyOn(presetApi, 'reorder')

    const ok = await store.moveKindItem('rule', 0, 0)
    expect(ok).toBe(true)
    expect(reorderSpy).not.toHaveBeenCalled()
  })

  it('does not overwrite an interleaved duplicate or toggle when an earlier reorder resolves', async () => {
    const store = usePresetsStore()
    await store.loadAll()
    const deferred = createDeferred<PresetItem[]>()
    vi.spyOn(presetApi, 'reorder').mockReturnValueOnce(deferred.promise)

    const reorderPromise = store.moveKindItem('rule', 0, 1)
    const staleSnapshot = store.rules.map((item) => ({ ...item }))

    // 重排请求尚未返回期间插入一次复制操作。
    const duplicated = await store.duplicateItem(store.rules[0]!.id, 'Interleaved Copy')
    expect(duplicated).not.toBeNull()

    // 旧重排结果不含新建副本，返回后必须被修订号守卫忽略，不得覆盖副本。
    deferred.resolve(staleSnapshot)
    await reorderPromise
    expect(store.rules.some((item) => item.id === duplicated!.id)).toBe(true)
  })

  it('applies toggleEnabled optimistically, rolls back on failure, and keeps refresh loadAll silent', async () => {
    const store = usePresetsStore()
    await store.loadAll()
    const target = store.rules[0]!
    const initialEnabled = target.enabled

    // 刷新列表时不再置 loading=true，避免侧栏列表控件整体闪灰。
    const listDeferred = createDeferred<PresetItem[]>()
    vi.spyOn(presetApi, 'list').mockReturnValueOnce(listDeferred.promise)
    const refreshPromise = store.loadAll()
    expect(store.loading).toBe(false)
    listDeferred.resolve(store.items)
    await refreshPromise

    // 切换开关立即同步更新，无需等待后端回包；失败时精准回滚。
    const saveDeferred = createDeferred<PresetItem>()
    vi.spyOn(presetApi, 'save').mockReturnValueOnce(saveDeferred.promise)
    const togglePromise = store.toggleEnabled(target, !initialEnabled)
    expect(store.getById(target.id)?.enabled).toBe(!initialEnabled)

    saveDeferred.reject(new Error('save failed'))
    await togglePromise
    expect(store.getById(target.id)?.enabled).toBe(initialEnabled)

    // 连续 ABA 切换时，更早一次失败回包不得回滚覆盖最新一次切换结果。
    const d1 = createDeferred<PresetItem>()
    const d2 = createDeferred<PresetItem>()
    const d3 = createDeferred<PresetItem>()
    vi.spyOn(presetApi, 'save')
      .mockReturnValueOnce(d1.promise)
      .mockReturnValueOnce(d2.promise)
      .mockReturnValueOnce(d3.promise)

    const p1 = store.toggleEnabled(target, !initialEnabled)
    const p2 = store.toggleEnabled(target, initialEnabled)
    const p3 = store.toggleEnabled(target, !initialEnabled)
    expect(store.getById(target.id)?.enabled).toBe(!initialEnabled)

    d2.resolve({ ...target, enabled: initialEnabled })
    d3.resolve({ ...target, enabled: !initialEnabled })
    d1.reject(new Error('stale toggle failed'))
    await Promise.all([p1, p2, p3])
    expect(store.getById(target.id)?.enabled).toBe(!initialEnabled)
  })

  it('deduplicates concurrent loadAll calls while allowing forced post-mutation reloads', async () => {
    const store = usePresetsStore()
    const firstDeferred = createDeferred<PresetItem[]>()
    const listSpy = vi.spyOn(presetApi, 'list').mockReturnValueOnce(firstDeferred.promise)

    const p1 = store.loadAll()
    const p2 = store.loadAll()
    expect(listSpy).toHaveBeenCalledTimes(1)

    const initialItem: PresetItem = {
      schema: 'librikit/preset',
      version: 1,
      kind: 'rule',
      id: 'rule-1',
      name: 'Rule 1',
      enabled: true,
    }
    firstDeferred.resolve([initialItem])
    await Promise.all([p1, p2])
    expect(store.items).toEqual([initialItem])

    // 强制刷新（例如删除/恢复默认后）必须发起新请求，且旧请求晚归不得覆盖新结果。
    const slowDeferred = createDeferred<PresetItem[]>()
    const freshDeferred = createDeferred<PresetItem[]>()
    listSpy.mockReturnValueOnce(slowDeferred.promise).mockReturnValueOnce(freshDeferred.promise)

    const slow = store.loadAll()
    const fresh = store.loadAll(true)
    expect(listSpy).toHaveBeenCalledTimes(3)

    const freshItem: PresetItem = { ...initialItem, id: 'rule-2', name: 'Rule 2' }
    freshDeferred.resolve([freshItem])
    await fresh
    expect(store.items).toEqual([freshItem])

    slowDeferred.resolve([initialItem])
    await slow
    expect(store.items).toEqual([freshItem])
  })

  it('reuses a single presets:mutation toast slot across rapid consecutive preset actions', async () => {
    const store = usePresetsStore()
    const notice = useNoticeStore()
    notice.dismiss()
    await store.loadAll()

    const copy = await store.duplicateItem(store.rules[0]!.id)
    expect(copy).not.toBeNull()
    expect(await store.deleteItem(copy!.id)).toBe(true)

    const presetNotices = notice.notices.filter((n) => n.replaceKey === 'presets:mutation')
    expect(presetNotices).toHaveLength(1)
  })
})
