import type { AppLanguage, ThemeAccent, ThemeMode } from './appearance'

export type CloseAction = 'tray' | 'quit'
export type DefaultOutputMode = 'beside' | 'custom'
export type ConflictPolicy = 'rename' | 'overwrite'

export interface DefaultOutput {
  mode: DefaultOutputMode
  path: string
}

export interface Settings {
  revision?: number
  language: AppLanguage
  closeAction: CloseAction
  defaultOutput: DefaultOutput
  conflict: ConflictPolicy
  defaultRecipe: string
  taskConcurrency: number
  theme: ThemeMode
  accent: ThemeAccent
  autoCheckUpdate: boolean
  skippedUpdateVersion: string
  debugLogging: boolean
}

export type SettingsPatch = Partial<Omit<Settings, 'revision'>>
