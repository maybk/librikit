import type { MessageSchema } from '../zh-CN'

export const notices: MessageSchema['notices'] = {
  errorTitle: 'Operation Failed',
  elevationCancelledTitle: 'Authorization Cancelled',
  loadSystemInfoFailed: 'Failed to load system information',
  loadSettingsFailed: 'Failed to load application settings',
  saveSettingsFailed: 'Failed to save settings',
  corruptSettingsRecovered:
    'A corrupted settings file was detected, backed up, and reset to defaults.',
}
