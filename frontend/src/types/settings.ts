import type {
  AppLanguage,
  ReadingContentWidth,
  ReadingFontFamily,
  ReadingLineHeight,
  ReadingThemeId,
  ThemeAccent,
  ThemeMode,
} from './appearance'

export type CloseAction = 'tray' | 'quit'
export type DefaultOutputMode = 'beside' | 'custom'
export type ConflictPolicy = 'rename' | 'overwrite'

export interface DefaultOutput {
  mode: DefaultOutputMode
  path: string
}

export interface ReadingSettings {
  theme: ReadingThemeId
  fontFamily: ReadingFontFamily
  fontSize: number
  lineHeight: ReadingLineHeight
  contentWidth: ReadingContentWidth
  firstLineIndent: boolean
  focusOutlinePinned: boolean
}

export type ReadingSettingsPatch = Partial<ReadingSettings>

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
  reading: ReadingSettings
  autoCheckUpdate: boolean
  skippedUpdateVersion: string
  debugLogging: boolean
}

export type SettingsPatch = Partial<Omit<Settings, 'revision' | 'reading'>> & {
  reading?: ReadingSettingsPatch
}
