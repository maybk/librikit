import type { MergePort } from '@/api/ports'
import { naturalCompareNames } from '@/domain/workbench'
import type { FilePreviewResult, MergeOpenRequest, ScannedFile } from '@/types/merge'
import type { SessionSnapshot } from '@/types/workbench'
import { deepClone } from '@/utils/clone'
import { createPreviewSnapshot, PREVIEW_BOOK_LINES } from './fixtures/bookFixture'
import { registerPreviewSession } from './workbench'

export const mergeApi: MergePort = {
  async scan(paths: string[]): Promise<ScannedFile[]> {
    return paths
      .map((path, index): ScannedFile => {
        const name = path.split(/[\\/]/).pop() || `file-${index + 1}.txt`
        const isMd = name.toLowerCase().endsWith('.md')
        return {
          path,
          name,
          format: isMd ? 'md' : 'txt',
          size: 32768 + index * 12288,
          encoding: { charset: 'UTF-8', confidence: 1, method: 'utf8' },
        }
      })
      .sort((a, b) => naturalCompareNames(a.name, b.name))
  },

  async previewFile(path: string, encoding = ''): Promise<FilePreviewResult> {
    const name = path.split(/[\\/]/).pop() || path
    const slice = PREVIEW_BOOK_LINES.slice(0, 80)
    return {
      path,
      name,
      encoding: {
        charset: encoding || 'UTF-8',
        confidence: 1,
        method: encoding ? 'manual' : 'utf8',
      },
      totalLines: PREVIEW_BOOK_LINES.length,
      text: slice.join('\n'),
      truncated: PREVIEW_BOOK_LINES.length > 80,
    }
  },

  async open(req: MergeOpenRequest): Promise<SessionSnapshot> {
    const snap = createPreviewSnapshot(req.files[0]?.path || 'merged.txt', {
      isMerge: true,
      name: req.name || req.options.name || 'MergedBook',
    })
    registerPreviewSession(snap)
    return deepClone(snap)
  },
}
