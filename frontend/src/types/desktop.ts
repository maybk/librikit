import type { DESKTOP_PLATFORMS, WINDOW_CONTROL_REGIONS } from '@/constants/desktop'

export type DesktopPlatform = (typeof DESKTOP_PLATFORMS)[number]
export type WailsWindowControlRegion = (typeof WINDOW_CONTROL_REGIONS)[number]
