import * as MergeAPI from '@bindings/librikit/internal/api/mergeapi'
import * as mergeModels from '@bindings/librikit/libricore/merge/models'
import type { MergePort } from '@/api/ports'
import type {
  FilePreviewResult,
  MergeHeadingMode,
  MergeOpenRequest,
  ScannedFile,
} from '@/types/merge'
import type { BookState } from '@/types/workbench'
import { normalizeFilePreview, normalizeScannedFile } from './mappers/mergeMapper'
import { normalizeBookState } from './mappers/workbenchMapper'

const NATIVE_HEADING_MODE: Record<MergeHeadingMode, mergeModels.HeadingMode> = {
  none: mergeModels.HeadingMode.HeadingNone,
  volume: mergeModels.HeadingMode.HeadingVolume,
  chapter: mergeModels.HeadingMode.HeadingChapter,
}

export const mergeApi: MergePort = {
  async scan(paths: string[]): Promise<ScannedFile[]> {
    const files = await MergeAPI.Scan(paths)
    return Array.isArray(files) ? files.map(normalizeScannedFile) : []
  },

  async previewFile(path: string, encoding = ''): Promise<FilePreviewResult> {
    return normalizeFilePreview(await MergeAPI.PreviewFile(path, encoding))
  },

  async importMerged(req: MergeOpenRequest): Promise<BookState> {
    return normalizeBookState(
      await MergeAPI.ImportMerged({
        name: req.name,
        files: req.files.map((f) => ({
          path: f.path,
          encoding: f.encoding,
          title: f.title,
        })),
        options: {
          name: req.options.name,
          headingMode: NATIVE_HEADING_MODE[req.options.headingMode],
          blankLinesBetween: req.options.blankLinesBetween,
        },
      }),
    )
  },
}
