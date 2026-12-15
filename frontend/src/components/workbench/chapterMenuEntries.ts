import {
  CornerLeftDown,
  CornerLeftUp,
  GitCompareArrows,
  Merge,
  Pencil,
  RotateCcw,
  Trash2,
} from '@lucide/vue'
import type { MenuEntry } from '@/components/base/context-menu'
import { t } from '@/lib/i18n'
import type { HeadingLevel } from '@/types/recipe'

const CHAPTER_LEVELS: readonly { value: HeadingLevel; key: string }[] = [
  { value: 1, key: 'workbench.outline.levelPart' },
  { value: 2, key: 'workbench.outline.levelVolume' },
  { value: 3, key: 'workbench.outline.levelChapter' },
  { value: 4, key: 'workbench.outline.levelSection' },
]

export interface SingleChapterMenuOptions {
  headerLabel?: string
  level: HeadingLevel
  edited: boolean
  allowLevelEdit: boolean
  canAttachPrevious: boolean
  canAttachNext: boolean
  canDelete: boolean
  testIdPrefix: 'outline-ctx' | 'chapter-action'
  onRename: () => void
  onViewDiff: () => void
  onRevert: () => void
  onAttachPrevious: () => void
  onAttachNext: () => void
  onSetLevel: (level: HeadingLevel) => void
  onDelete: () => void
}

export interface MultiChapterMenuOptions {
  targetCount: number
  totalChapters: number
  canMerge: boolean
  onMerge: () => void
  onDelete: () => void
}

/** 构造单章菜单项（目录树右键菜单与行尾 `...` 下拉菜单共用单一事实来源）。 */
export function buildSingleChapterMenuEntries(options: SingleChapterMenuOptions): MenuEntry[] {
  const prefix = options.testIdPrefix
  const entries: MenuEntry[] = []

  if (options.headerLabel) {
    entries.push({
      type: 'label',
      key: 'header',
      label: options.headerLabel,
      truncate: true,
    })
  }

  entries.push({
    type: 'item',
    key: 'rename',
    label: t('workbench.outline.renameChapter'),
    icon: Pencil,
    testId: `${prefix}-rename`,
    onSelect: options.onRename,
  })

  if (options.edited) {
    entries.push(
      {
        type: 'item',
        key: 'view-diff',
        label: t('workbench.outline.viewChanges'),
        icon: GitCompareArrows,
        testId: `${prefix}-view-diff`,
        onSelect: options.onViewDiff,
      },
      {
        type: 'item',
        key: 'revert',
        label: t('workbench.outline.revertChapter'),
        icon: RotateCcw,
        testId: `${prefix}-revert`,
        onSelect: options.onRevert,
      },
    )
  }

  entries.push(
    {
      type: 'item',
      key: 'attach-prev',
      label: t('workbench.outline.attachPrevious'),
      icon: CornerLeftUp,
      disabled: !options.canAttachPrevious,
      testId: `${prefix}-attach-prev`,
      onSelect: options.onAttachPrevious,
    },
    {
      type: 'item',
      key: 'attach-next',
      label: t('workbench.outline.attachNext'),
      icon: CornerLeftDown,
      disabled: !options.canAttachNext,
      testId: `${prefix}-attach-next`,
      onSelect: options.onAttachNext,
    },
  )

  if (options.allowLevelEdit) {
    entries.push(
      { type: 'separator', key: 'sep-level' },
      { type: 'label', key: 'label-level', label: t('workbench.outline.changeLevel') },
      ...CHAPTER_LEVELS.map((item): MenuEntry => ({
        type: 'item',
        key: `level-${item.value}`,
        label: t(item.key),
        checked: options.level === item.value,
        onSelect: () => options.onSetLevel(item.value),
      })),
    )
  }

  entries.push(
    { type: 'separator', key: 'sep-danger' },
    {
      type: 'item',
      key: 'delete',
      label: t('workbench.outline.deleteChapter'),
      icon: Trash2,
      danger: true,
      disabled: !options.canDelete,
      title: !options.canDelete ? t('workbench.outline.deleteLastProtectedHint') : undefined,
      testId: `${prefix}-delete`,
      onSelect: options.onDelete,
    },
  )

  return entries
}

/** 构造目录多选批量右键菜单项。 */
export function buildMultiChapterMenuEntries(options: MultiChapterMenuOptions): MenuEntry[] {
  const canDelete = options.targetCount > 0 && options.targetCount < options.totalChapters
  return [
    {
      type: 'label',
      key: 'selected-count',
      label: t('workbench.outline.selectedCount', { count: String(options.targetCount) }),
      mono: true,
    },
    {
      type: 'item',
      key: 'merge',
      label: t('workbench.outline.mergeSelectedBtn'),
      icon: Merge,
      disabled: !options.canMerge,
      testId: 'outline-ctx-merge',
      onSelect: options.onMerge,
    },
    { type: 'separator', key: 'sep-danger' },
    {
      type: 'item',
      key: 'delete-multi',
      label: t('workbench.outline.deleteSelectedChapters', {
        count: String(options.targetCount),
      }),
      icon: Trash2,
      danger: true,
      disabled: !canDelete,
      title: !canDelete ? t('workbench.outline.deleteLastProtectedHint') : undefined,
      testId: 'outline-ctx-delete-multi',
      onSelect: options.onDelete,
    },
  ]
}
