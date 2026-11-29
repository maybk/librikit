import type { UserErrorPayload } from '@/types/error'

export function readUserError(error: unknown, depth = 0): UserErrorPayload | undefined {
  if (!error || depth > 8) return undefined
  if (typeof error === 'string') {
    if (!error.trim().startsWith('{')) return undefined
    try {
      return readUserError(JSON.parse(error), depth + 1)
    } catch {
      return undefined
    }
  }
  if (typeof error !== 'object') return undefined
  const value = error as Record<string, unknown>
  if (typeof value.code === 'string' && value.code) {
    return {
      code: value.code,
      reason: typeof value.reason === 'string' && value.reason ? value.reason : undefined,
      params:
        value.params && typeof value.params === 'object'
          ? Object.fromEntries(
              Object.entries(value.params).filter(
                (entry): entry is [string, string] => typeof entry[1] === 'string',
              ),
            )
          : undefined,
      title: typeof value.title === 'string' && value.title ? value.title : undefined,
      message: typeof value.message === 'string' && value.message ? value.message : undefined,
      hint: typeof value.hint === 'string' && value.hint ? value.hint : undefined,
    }
  }
  return readUserError(value.cause, depth + 1) ?? readUserError(value.message, depth + 1)
}

export function isElevationCancelledError(error: unknown): boolean {
  return readUserError(error)?.code === 'elevation_cancelled'
}

export function isUpdateCancelledError(error: unknown): boolean {
  return readUserError(error)?.code === 'update_cancelled'
}
