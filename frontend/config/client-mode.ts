export type ClientMode = 'wails' | 'preview'

interface ResolveClientModeInput {
  viteMode: string
  configuredMode?: string
}

export function resolveClientMode({
  viteMode,
  configuredMode,
}: ResolveClientModeInput): ClientMode {
  const normalized = configuredMode?.trim()

  if (viteMode === 'preview') {
    if (normalized !== 'preview') {
      throw new Error('preview mode requires VITE_LIBRIKIT_CLIENT_MODE=preview')
    }
    return 'preview'
  }

  if (normalized === 'preview') {
    throw new Error(
      `VITE_LIBRIKIT_CLIENT_MODE=preview is only allowed when Vite mode is preview (received: ${viteMode})`,
    )
  }

  if (!normalized || normalized === 'wails') {
    return 'wails'
  }

  throw new Error(`Unsupported VITE_LIBRIKIT_CLIENT_MODE: ${normalized}`)
}
