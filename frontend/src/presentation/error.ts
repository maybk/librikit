import type { UserErrorPayload, UserNotice } from '@/types/error'
import { isElevationCancelledError, readUserError } from '@/domain/error'
import { t } from '@/lib/i18n'

export function resolveUserErrorPayload(payload?: UserErrorPayload | null): UserNotice | undefined {
  if (!payload) return undefined
  const title = payload.title?.trim() || t('notices.errorTitle')
  const hint = payload.message?.trim() || payload.hint?.trim() || t('format.defaultError')
  return {
    ...payload,
    title,
    hint,
  }
}

export function errorMessage(error: unknown): string {
  const payload = readUserError(error)
  if (payload) return resolveUserErrorPayload(payload)!.hint
  if (error instanceof Error && error.message) return error.message
  if (typeof error === 'string' && error.trim()) return error.trim()
  return t('format.defaultError')
}

export function resolveErrorNotice(
  error: unknown,
  explicitTitle = '',
): { title: string; message: string } {
  const trimmedTitle = explicitTitle.trim()
  const payload = readUserError(error)
  if (payload) {
    const resolved = resolveUserErrorPayload(payload)!
    return {
      title: trimmedTitle || payload.title?.trim() || '',
      message: resolved.hint,
    }
  }
  return {
    title: trimmedTitle,
    message: errorMessage(error),
  }
}

export function normalizeLastError(error: unknown): string | undefined {
  if (!error || (typeof error === 'string' && !error.trim()) || isElevationCancelledError(error)) {
    return undefined
  }
  return errorMessage(error)
}
