import type * as NativeEvents from '@bindings/events'

export const SETTINGS_CHANGED_EVENT: typeof NativeEvents.SettingsChanged = 'settings:changed'
export const UPDATE_STATE_EVENT: typeof NativeEvents.UpdateState = 'update:state'
export const APP_NAVIGATE_EVENT: typeof NativeEvents.AppNavigate = 'app:navigate'
export const WINDOW_FILES_DROPPED_EVENT: typeof NativeEvents.WindowFilesDropped =
  'window:files-dropped'
export const SESSION_UPDATED_EVENT: typeof NativeEvents.SessionUpdated = 'session:updated'
export const TASK_CHANGED_EVENT: typeof NativeEvents.TaskChanged = 'task:changed'
export const TASK_PROGRESS_EVENT: typeof NativeEvents.TaskProgress = 'task:progress'
