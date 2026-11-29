/** 内部响应的未知枚举不能被静默改写为另一个业务动作；仅展示态字段可显式传入安全兜底值。 */
export function responseValue<const T extends readonly string[]>(
  values: T,
  value: unknown,
  fallback?: T[number],
): T[number] {
  if (typeof value === 'string' && values.includes(value)) return value
  if (fallback !== undefined) return fallback
  throw new Error(JSON.stringify({ code: 'internal_error' }))
}

export function normalizeParams(
  raw?: Record<string, string | undefined> | null,
): Record<string, string> | undefined {
  if (!raw) return undefined
  const entries = Object.entries(raw).filter(
    (entry): entry is [string, string] => typeof entry[1] === 'string',
  )
  return entries.length > 0 ? Object.fromEntries(entries) : undefined
}
