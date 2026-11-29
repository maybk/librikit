const pad2 = (n: number) => String(n).padStart(2, '0')

function parseValidDate(isoTime?: string | Date): Date | null {
  if (!isoTime) return null
  const date = typeof isoTime === 'string' ? new Date(isoTime) : isoTime
  return Number.isNaN(date.getTime()) ? null : date
}

export function pickNewerIsoTime(a?: string, b?: string): string | undefined {
  const ta = a ? Date.parse(a) : Number.NaN
  const tb = b ? Date.parse(b) : Number.NaN
  if (Number.isFinite(ta) && Number.isFinite(tb)) {
    return tb >= ta ? b : a
  }
  if (Number.isFinite(tb)) return b
  if (Number.isFinite(ta)) return a
  return undefined
}

export function formatFullDateTime(isoTime?: string | Date): string {
  const date = parseValidDate(isoTime)
  if (!date) return ''
  return `${date.getFullYear()}-${pad2(date.getMonth() + 1)}-${pad2(date.getDate())} ${pad2(date.getHours())}:${pad2(date.getMinutes())}:${pad2(date.getSeconds())}`
}

export function formatClockTime(isoTime?: string | Date): string {
  const date = parseValidDate(isoTime)
  if (!date) return '—'
  return `${pad2(date.getHours())}:${pad2(date.getMinutes())}:${pad2(date.getSeconds())}`
}

export function formatActivityTime(isoTime?: string | Date): string {
  const date = parseValidDate(isoTime)
  if (!date) return '—'
  return `${pad2(date.getMonth() + 1)}/${pad2(date.getDate())} ${pad2(date.getHours())}:${pad2(date.getMinutes())}:${pad2(date.getSeconds())}`
}
