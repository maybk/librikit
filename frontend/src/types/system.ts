import type { ResolvedLocale } from './appearance'

export interface SystemInfo {
  version: string
  os: string
  arch: string
  dataDir: string
  systemLocale?: ResolvedLocale
  corruptSettingsBackup?: string
}

export interface DroppedFilesEvent {
  target: string
  paths: string[]
}
