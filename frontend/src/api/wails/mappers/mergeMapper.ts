import type * as mergeModels from '@bindings/librikit/libricore/merge/models'
import type * as serviceModels from '@bindings/librikit/internal/service/models'
import type { FilePreviewResult, ScannedFile } from '@/types/merge'
import type { DocumentFormat } from '@/types/recipe'
import { responseValue } from './response'
import { normalizeEncoding } from './workbenchMapper'

const FORMATS: readonly DocumentFormat[] = ['txt', 'md']

export function normalizeFilePreview(src: serviceModels.FilePreviewResult): FilePreviewResult {
  return {
    path: src.path ?? '',
    name: src.name ?? '',
    encoding: normalizeEncoding(src.encoding),
    totalLines: src.totalLines ?? 0,
    text: src.text ?? '',
    truncated: Boolean(src.truncated),
  }
}

export function normalizeScannedFile(src: mergeModels.ScannedFile): ScannedFile {
  return {
    path: src.path,
    name: src.name,
    format: responseValue(FORMATS, src.format, 'txt'),
    size: src.size,
    encoding: normalizeEncoding(src.encoding),
  }
}
