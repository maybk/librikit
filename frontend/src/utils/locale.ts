/** 按用户偏好顺序匹配已注册语言：精确地区优先，其次同语言，最后使用默认值。 */
export function resolveLocale<T extends string>(
  preferred: readonly string[],
  supported: readonly T[],
  fallback: T,
): T {
  for (const preference of preferred) {
    const tag = preference.trim().toLowerCase()
    const exact = supported.find((locale) => locale.toLowerCase() === tag)
    if (exact) return exact
    const language = tag.split('-')[0]
    const related = supported.find((locale) => locale.toLowerCase().split('-')[0] === language)
    if (related) return related
  }
  return fallback
}
