import { t } from '@/lib/i18n'

export function formatDurationSince(isoTime?: string, nowMs: number = Date.now()): string {
  if (!isoTime) return '-'
  const started = Date.parse(isoTime)
  if (Number.isNaN(started)) return isoTime

  const totalSec = Math.max(0, Math.floor((nowMs - started) / 1000))
  if (totalSec < 60) {
    return t('format.justNow')
  }

  const minutes = Math.floor(totalSec / 60)
  if (minutes < 60) return t('format.minutesAgo', { count: minutes })

  const hours = Math.floor(minutes / 60)
  if (hours < 24) return t('format.hoursAgo', { count: hours })

  const days = Math.floor(hours / 24)
  if (days < 7) return t('format.daysAgo', { count: days })
  if (days < 30) return t('format.weeksAgo', { count: Math.floor(days / 7) })
  if (days < 365) return t('format.monthsAgo', { count: Math.floor(days / 30) })

  return t('format.yearsAgo', { count: Math.floor(days / 365) })
}
