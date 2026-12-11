import type { Ref } from 'vue'
import type { HeadingLevel, RecognitionSpec } from '@/types/recipe'
import type { BookManifest, ChapterEntry } from '@/types/workbench'

interface DiagnosticActionsDeps {
  activeBook: () => BookManifest | null
  activeBookId: () => string | null
  selectedChapterId: () => string | null
  chapters: () => readonly ChapterEntry[]
  jumpToChapterLine: (chapterId: string, line: number | null) => void
  splitChapter: (
    chapterId: string,
    line: number,
    title: string,
    level: HeadingLevel,
  ) => Promise<boolean>
  attachChapter: (chapterId: string, direction: 'previous' | 'next') => Promise<boolean>
  deleteChapters: (chapterIds: string[]) => Promise<boolean>
  requestReRecognize: (encoding: string, spec: RecognitionSpec) => Promise<void>
  openRecognitionStep: () => void
  isBusy: Ref<boolean>
}

/** 集中编排诊断面板发出的章内定位、候选拆章、并章、删章与切规则动作。 */
export function useWorkbenchDiagnosticActions(deps: DiagnosticActionsDeps) {
  const handleJumpChapter = (id: string, line: number | null) => {
    if (id) deps.jumpToChapterLine(id, line)
  }

  const handleSplitAtLine = async (payload: {
    line: number
    title: string
    level: HeadingLevel
  }): Promise<boolean> => {
    const chapterId = deps.selectedChapterId()
    if (!chapterId) return false
    return deps.splitChapter(chapterId, payload.line, payload.title, payload.level)
  }

  const handleSplitCandidate = async (
    chapterId: string,
    line: number,
    title: string,
    level: HeadingLevel = 3,
  ) => {
    if (!chapterId || deps.isBusy.value) return
    await deps.splitChapter(chapterId, line, title, level)
  }

  const handleAttachSingleChapter = async (chapterId: string) => {
    if (!chapterId || deps.isBusy.value) return
    await deps.attachChapter(chapterId, 'previous')
  }

  const handleDeleteChapters = async (chapterIds: string[]) => {
    if (chapterIds.length === 0 || deps.isBusy.value) return
    await deps.deleteChapters(chapterIds)
  }

  const handleAttachSuspicious = async (chapterIds: string[]) => {
    const bookId = deps.activeBookId()
    if (!bookId || deps.isBusy.value) return
    const indexMap = new Map(deps.chapters().map((ch, idx) => [ch.id, idx]))
    const orderedDesc = [...chapterIds].sort(
      (a, b) => (indexMap.get(b) ?? -1) - (indexMap.get(a) ?? -1),
    )
    for (const id of orderedDesc) {
      if (deps.activeBookId() !== bookId) break
      const currentIdx = deps.chapters().findIndex((ch) => ch.id === id)
      if (currentIdx <= 0) continue
      const ok = await deps.attachChapter(id, 'previous')
      if (!ok) break
    }
  }

  const handleSwitchDiagnosticRule = async (ruleId: string) => {
    const book = deps.activeBook()
    if (!book || !ruleId || deps.isBusy.value) return
    await deps.requestReRecognize(book.source.encoding.charset, {
      ...book.recognition,
      mode: 'manual',
      rules: [ruleId],
      custom: null,
    })
  }

  const handleOpenRecognitionStep = () => {
    deps.openRecognitionStep()
  }

  return {
    handleJumpChapter,
    handleSplitAtLine,
    handleSplitCandidate,
    handleAttachSingleChapter,
    handleDeleteChapters,
    handleAttachSuspicious,
    handleSwitchDiagnosticRule,
    handleOpenRecognitionStep,
  }
}
