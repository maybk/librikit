import type { MessageSchema } from '../zh-CN'

export const common: MessageSchema['common'] = {
  localeName: 'English',
  undo: 'Undo',
  add: 'Add',
  view: 'Review',
  viewAll: 'View all',
  cancel: 'Cancel',
  save: 'Save',
  confirm: 'Confirm',
  close: 'Close',
  closeNotice: 'Dismiss notification',
  dialogDetails: 'Dialog details',
  selectPlaceholder: 'Select',
  delete: 'Delete',
  enable: 'Enable',
  enabled: 'Enabled',
  optional: 'Optional',
  auto: 'Auto',
  yes: 'Yes',
  builtIn: 'Built-in',
  searchPlaceholder: 'Search…',
  clearSearch: 'Clear search',
  filterSearchPlaceholder: 'Filter options…',
  filterEmpty: 'No matching options',
  filterSelectedCount: '{count} selected',
  clearFilter: 'Clear filter',
  copied: 'Copied',
  copyFailed: 'Copy failed. Please check clipboard permissions.',
  decrease: 'Decrease',
  increase: 'Increase',
  dragToReorder: 'Drag to reorder',
}

export const format: MessageSchema['format'] = {
  justNow: 'just now',
  minutesAgo: '{count}m ago',
  hoursAgo: '{count}h ago',
  daysAgo: '{count}d ago',
  weeksAgo: '{count}w ago',
  monthsAgo: '{count}mo ago',
  yearsAgo: '{count}y ago',
  defaultError: 'Operation failed, please try again',
}

export const chrome: MessageSchema['chrome'] = {
  toggleSidebar: 'Toggle sidebar',
  windowControls: 'Window controls',
  minimize: 'Minimize window',
  maximize: 'Maximize window',
  restore: 'Restore window',
  close: 'Close window',
}
