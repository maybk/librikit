/** 递归深拷贝纯数据结构，兼容 Vue 响应式 Proxy（避免 structuredClone 抛出 DataCloneError）。 */
export function deepClone<T>(value: T): T {
  if (value === null || typeof value !== 'object') return value
  if (Array.isArray(value)) {
    return value.map((item) => deepClone(item)) as T
  }
  const out: Record<string, unknown> = {}
  for (const [key, val] of Object.entries(value)) {
    out[key] = deepClone(val)
  }
  return out as T
}
