export function formatBytes(bytes?: number): string {
  if (bytes === undefined || bytes === null || Number.isNaN(bytes) || bytes <= 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let val = bytes
  let idx = 0
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024
    idx++
  }
  return idx === 0 ? `${Math.round(val)} ${units[idx]}` : `${val.toFixed(1)} ${units[idx]}`
}

export function formatRate(bps?: number): string {
  return `${formatBytes(bps)}/s`
}

export function formatUptime(seconds: number): string {
  const safeSec = Math.max(0, Math.floor(seconds || 0))
  const hours = Math.floor(safeSec / 3600)
  const minutes = Math.floor((safeSec % 3600) / 60)
  const secs = safeSec % 60
  const pad2 = (n: number) => String(n).padStart(2, '0')
  if (hours > 0) {
    return `${hours}:${pad2(minutes)}:${pad2(secs)}`
  }
  return `${minutes}:${pad2(secs)}`
}

export function formatLatency(ms?: number): string {
  if (ms === undefined || ms === null || Number.isNaN(ms) || ms <= 0) return '-'
  return `${Math.round(ms).toLocaleString('en-US')} ms`
}

export function formatFileTimestamp(date = new Date()): string {
  const pad = (value: number) => String(value).padStart(2, '0')
  return (
    String(date.getFullYear()) +
    pad(date.getMonth() + 1) +
    pad(date.getDate()) +
    '-' +
    pad(date.getHours()) +
    pad(date.getMinutes()) +
    pad(date.getSeconds())
  )
}

export function formatHostPort(host: string, port: number | string): string {
  const trimmed = host.trim()
  const cleanHost =
    trimmed.startsWith('[') && trimmed.endsWith(']') ? trimmed.slice(1, -1).trim() : trimmed
  if (!cleanHost) return `:${port}`
  return cleanHost.includes(':') ? `[${cleanHost}]:${port}` : `${cleanHost}:${port}`
}

export function formatParentDir(filePath?: string): string {
  const trimmed = (filePath ?? '').trim().replace(/[\\/]+$/, '')
  if (!trimmed) return ''
  const sepIdx = Math.max(trimmed.lastIndexOf('/'), trimmed.lastIndexOf('\\'))
  if (sepIdx < 0) return ''
  if (sepIdx === 0) return trimmed.slice(0, 1)
  const parent = trimmed.slice(0, sepIdx)
  if (/^[A-Za-z]:$/.test(parent)) return `${parent}${trimmed[sepIdx]}`
  return parent
}

export function formatDisplayPath(fullPath?: string, dataDir?: string): string {
  const path = (fullPath ?? '').trim()
  if (!path) return ''
  const base = (dataDir ?? '').trim().replace(/[/\\]+$/, '')
  const home = base.match(/^(.*)[/\\]\.librikit$/i)?.[1]
  if (!home) return path
  const isWin = /^[A-Za-z]:[/\\]/.test(home) || home.includes('\\')
  const normPath = isWin ? path.replace(/\\/g, '/').toLowerCase() : path
  const normHome = isWin ? home.replace(/\\/g, '/').toLowerCase() : home
  if (normPath === normHome) return '~'
  if (normPath.startsWith(`${normHome}/`)) {
    return `~${path.slice(home.length)}`
  }
  return path
}
