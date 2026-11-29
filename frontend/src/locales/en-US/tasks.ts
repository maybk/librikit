import type { MessageSchema } from '../zh-CN'

export const tasks: MessageSchema['tasks'] = {
  emptyTitle: 'No Tasks Yet',
  emptyDesc:
    'Tasks queued from Workbench, Merge, and Batch appear here with live progress, output files, and retry controls.',
  filterStatus: 'Status',
  filterKind: 'Type',
  filterBatchActive: 'Filtered to batch',
  clearBatchFilter: 'Show All Tasks',
  clearFinishedBtn: 'Clear Finished',
  searchPlaceholder: 'Search tasks…',
  status: {
    queued: 'Queued',
    running: 'Running',
    completed: 'Completed',
    failed: 'Failed',
    cancelled: 'Cancelled',
  },
  kind: {
    single: 'Single',
    merge: 'Merge',
    batch: 'Batch',
  },
  persistenceWarning: 'History not saved',
  persistenceWarningHint:
    'Exported files are unaffected. Task history could not be saved yet and will retry automatically.',
  needsReviewBadge: 'Needs Review',
  actions: {
    cancel: 'Cancel',
    retry: 'Retry',
    delete: 'Delete',
    revealFile: 'Reveal in file manager',
    openFile: 'Open',
    openOutputDir: 'Open output folder',
  },
  detail: {
    closeAria: 'Close task details',
    summarySection: 'Summary',
    formatLabel: 'Format',
    splitLabel: 'Split Mode',
    totalSizeLabel: 'Total Size',
    createdAtLabel: 'Created',
    finishedAtLabel: 'Finished',
    needsReviewAlert:
      'Low recognition confidence or structural warnings detected. Consider reviewing in Workbench.',
    filesSection: 'Output Files ({count})',
    noFiles: 'No output files produced',
  },
  notices: {
    loadFailed: 'Failed to load task list',
    submitFailed: 'Failed to submit tasks',
    cancelFailed: 'Failed to cancel task',
    retryFailed: 'Failed to retry task',
    deleteFailed: 'Failed to delete task record',
    clearFailed: 'Failed to clear finished tasks',
    requeued: 'Task re-queued',
    clearedFinished: 'Cleared {count} finished task records',
  },
}
