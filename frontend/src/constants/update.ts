export const UPDATE_PHASES = [
  'idle',
  'checking',
  'upToDate',
  'noRelease',
  'failed',
  'available',
  'downloading',
  'verifying',
  'ready',
  'installing',
] as const

export const UPDATE_STAGES = [
  'preparing',
  'downloading',
  'verifying',
  'ready',
  'installing',
  'restarting',
] as const

export const UP_TO_DATE_FEEDBACK_MS = 2500
