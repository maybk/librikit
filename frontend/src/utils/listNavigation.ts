/** 计算虚拟列表的键盘位置；非导航键返回 undefined。 */
export function listNavigationIndex(
  key: string,
  current: number,
  count: number,
  page: number,
): number | undefined {
  if (count <= 0) return undefined
  let next: number
  switch (key) {
    case 'Home':
      next = 0
      break
    case 'End':
      next = count - 1
      break
    case 'ArrowUp':
      next = current - 1
      break
    case 'ArrowDown':
      next = current + 1
      break
    case 'PageUp':
      next = current - page
      break
    case 'PageDown':
      next = current + page
      break
    default:
      return undefined
  }
  return Math.min(count - 1, Math.max(0, next))
}
