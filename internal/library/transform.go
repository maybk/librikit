package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"librikit/internal/apperr"
	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/clean"
	"librikit/libricore/outline"
	"librikit/libricore/outline/builtin"
)

const (
	maxFirstHitsPerRule = 20
	maxDiffSamplesRule  = 20
)

// InspectReRecognizeImpact 返回当前书籍执行重识别或切换编码前会受影响的编辑/清洗/回收站数量。
func (m *Manager) InspectReRecognizeImpact(bookID string, runningTasks int) (ReRecognizeImpact, error) {
	state, err := m.GetBookState(bookID)
	if err != nil {
		return ReRecognizeImpact{}, err
	}
	return ReRecognizeImpact{
		EditedChapters:    state.Book.Stats.EditedChapters,
		TrashedChapters:   state.Book.Stats.TrashedChapters,
		CleanAppliedCount: state.Book.Stats.CleanAppliedCount,
		RunningTasks:      runningTasks,
	}, nil
}

// ReRecognize 基于 raw/original 重新解码与识别切分，通过可恢复目录替换事务原子更新整本书。
// 若书籍存在未确认的编辑/清洗/回收站影响且 acknowledgeReset 为 false，则返回影响摘要并拒绝执行。
func (m *Manager) ReRecognize(
	ctx context.Context,
	bookID string,
	encoding string,
	spec libricore.RecognitionSpec,
	extraRules []builtin.RuleDef,
	acknowledgeReset bool,
) (BookState, ReRecognizeImpact, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	unlock, err := m.lockBook(bookID)
	if err != nil {
		return BookState{}, ReRecognizeImpact{}, err
	}
	defer unlock()

	dir, err := m.bookDir(bookID)
	if err != nil {
		return BookState{}, ReRecognizeImpact{}, err
	}
	state, err := m.loadStateLocked(bookID)
	if err != nil {
		return BookState{}, ReRecognizeImpact{}, err
	}

	impact := ReRecognizeImpact{
		EditedChapters:    state.Book.Stats.EditedChapters,
		TrashedChapters:   state.Book.Stats.TrashedChapters,
		CleanAppliedCount: state.Book.Stats.CleanAppliedCount,
	}
	if impact.RequiresConfirm() && !acknowledgeReset {
		return BookState{}, impact, apperr.New(apperr.CodeResetConfirmationRequired, "re-recognition requires confirmation to reset book edits")
	}

	origSrc := filepath.Join(dir, rawDirName, originalFileName)
	origHash, origSize, err := storage.FileSHA256AndSize(origSrc)
	if err != nil {
		return BookState{}, impact, apperr.Wrap(apperr.CodeInputNotFound, "archived original source missing", err)
	}
	if state.Book.Source.OriginalSHA256 != "" && (origHash != state.Book.Source.OriginalSHA256 || origSize != state.Book.Source.OriginalSize) {
		return BookState{}, impact, apperr.New(apperr.CodeInputChanged, "archived original source checksum mismatch")
	}

	targetEncoding := strings.TrimSpace(encoding)
	if targetEncoding == "" {
		targetEncoding = state.Book.Source.Encoding.Charset
	}
	if state.Book.Source.IsMerged {
		targetEncoding = "UTF-8"
	}
	spec = normalizeRecognitionSpec(spec)

	stage, err := m.newBookStage("." + bookID + ".staged-rerec-")
	if err != nil {
		return BookState{}, impact, err
	}
	defer stage.cleanup()

	stagedOrig := stage.path(rawDirName, originalFileName)
	if _, _, err := storage.CopyFileContext(ctx, origSrc, stagedOrig, 0o600); err != nil {
		return BookState{}, impact, mapCopyError(err)
	}
	if err := copyOptionalFile(ctx, filepath.Join(dir, recipeFileName), stage.path(recipeFileName)); err != nil {
		return BookState{}, impact, mapCopyError(err)
	}

	now := m.nowRFC3339()
	extracted, err := m.extractChaptersToDir(ctx, stagedOrig, state.Book.Source.Format, targetEncoding, spec, extraRules, stage.path(chaptersDirName), now)
	if err != nil {
		return BookState{}, impact, err
	}

	nextOutline := BookOutline{
		SchemaVersion: BookSchemaVersion,
		Chapters:      extracted.chapters,
		Trash:         []TrashedChapter{},
	}
	nextBook := state.Book
	nextBook.Revision++
	nextBook.SourceRevision++
	nextBook.Source.Encoding = extracted.encoding
	nextBook.Recognition = spec
	nextBook.RuleSummary = extracted.ruleSummary
	nextBook.OutlineStyle = extracted.outlineStyle
	nextBook.Diagnostics = extracted.diagnostics
	nextBook.Stats = recomputeBookStats(nextOutline, 0, false)
	nextBook.UpdatedAt = now

	if err := stage.writeMetadata(nextBook, nextOutline); err != nil {
		return BookState{}, impact, err
	}
	if err := stage.replaceExisting(dir); err != nil {
		return BookState{}, impact, err
	}
	return BookState{Book: nextBook, Outline: nextOutline}, impact, nil
}

// PreviewClean 对受管书籍全部活跃章节执行非破坏清洗预览，汇总带章节定位的命中统计与 Diff 样本。
func (m *Manager) PreviewClean(ctx context.Context, bookID string, spec libricore.CleanSpec) (BookCleanReport, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	unlock, err := m.rlockBook(bookID)
	if err != nil {
		return BookCleanReport{}, err
	}
	defer unlock()

	dir, err := m.bookDir(bookID)
	if err != nil {
		return BookCleanReport{}, err
	}
	state, err := m.loadStateLocked(bookID)
	if err != nil {
		return BookCleanReport{}, err
	}
	_, report, err := runCleanAcrossChapters(ctx, dir, state.Outline.Chapters, spec, false)
	return report, err
}

// ApplyClean 对受管书籍全部活跃章节执行清洗并通过可恢复目录替换事务原子落盘。
func (m *Manager) ApplyClean(ctx context.Context, bookID string, spec libricore.CleanSpec) (BookState, BookCleanReport, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	unlock, err := m.lockBook(bookID)
	if err != nil {
		return BookState{}, BookCleanReport{}, err
	}
	defer unlock()

	dir, err := m.bookDir(bookID)
	if err != nil {
		return BookState{}, BookCleanReport{}, err
	}
	state, err := m.loadStateLocked(bookID)
	if err != nil {
		return BookState{}, BookCleanReport{}, err
	}

	cleanedBodies, report, err := runCleanAcrossChapters(ctx, dir, state.Outline.Chapters, spec, true)
	if err != nil {
		return BookState{}, BookCleanReport{}, err
	}
	if !report.Changed {
		return state, report, nil
	}

	stage, err := m.newBookStage("." + bookID + ".staged-clean-")
	if err != nil {
		return BookState{}, BookCleanReport{}, err
	}
	defer stage.cleanup()

	if _, _, err := storage.CopyFileContext(ctx, filepath.Join(dir, rawDirName, originalFileName), stage.path(rawDirName, originalFileName), 0o600); err != nil {
		return BookState{}, BookCleanReport{}, mapCopyError(err)
	}
	if err := copyOptionalFile(ctx, filepath.Join(dir, recipeFileName), stage.path(recipeFileName)); err != nil {
		return BookState{}, BookCleanReport{}, mapCopyError(err)
	}
	for _, trashed := range state.Outline.Trash {
		src, sErr := trashFilePath(dir, trashed.ID)
		dst, dErr := trashFilePath(stage.dir, trashed.ID)
		if sErr != nil {
			return BookState{}, BookCleanReport{}, sErr
		}
		if dErr != nil {
			return BookState{}, BookCleanReport{}, dErr
		}
		if err := copyOptionalFile(ctx, src, dst); err != nil {
			return BookState{}, BookCleanReport{}, mapCopyError(err)
		}
		baseSrc, bsErr := baselineFilePath(dir, trashed.ID)
		baseDst, bdErr := baselineFilePath(stage.dir, trashed.ID)
		if bsErr == nil && bdErr == nil {
			if info, statErr := os.Lstat(baseSrc); statErr == nil && info.Mode().IsRegular() {
				if mkErr := os.MkdirAll(stage.path(baselinesDirName), 0o700); mkErr != nil {
					return BookState{}, BookCleanReport{}, apperr.Wrap(apperr.CodeInternal, "prepare clean staging baselines dir", mkErr)
				}
				if err := copyOptionalFile(ctx, baseSrc, baseDst); err != nil {
					return BookState{}, BookCleanReport{}, mapCopyError(err)
				}
			}
		}
	}

	now := m.nowRFC3339()
	nextChapters := make([]ChapterEntry, len(state.Outline.Chapters))
	for i, ch := range state.Outline.Chapters {
		next := ch
		dstPath, pathErr := chapterFilePath(stage.dir, ch.ID)
		if pathErr != nil {
			return BookState{}, BookCleanReport{}, pathErr
		}
		if updatedBody, ok := cleanedBodies[ch.ID]; ok {
			rawBytes := []byte(updatedBody)
			if err := storage.WritePrivateFile(dstPath, rawBytes); err != nil {
				return BookState{}, BookCleanReport{}, apperr.Wrap(apperr.CodeInternal, "write cleaned chapter", err)
			}
			next.Runes = countChapterRunes(next.Title, next.HasTitleLine, updatedBody)
			next.Lines = countTextLines(updatedBody)
			next.Bytes = int64(len(rawBytes))
			next.ContentSHA256 = storage.SHA256Hex(rawBytes)
			next.Cleaned = true
			next.UpdatedAt = now
		} else {
			srcPath, sErr := chapterFilePath(dir, ch.ID)
			if sErr != nil {
				return BookState{}, BookCleanReport{}, sErr
			}
			if _, _, cErr := storage.CopyFileContext(ctx, srcPath, dstPath, 0o600); cErr != nil {
				return BookState{}, BookCleanReport{}, mapCopyError(cErr)
			}
		}
		// 全书清洗应用后以最新状态建立基线，避免全书数百章同时亮编辑蓝点（原件仍可通过重新识别恢复）。
		next.OriginalSHA256 = next.ContentSHA256
		next.OriginalDisplay = next.Title
		next.Edited = false
		nextChapters[i] = next
	}

	nextOutline := BookOutline{
		SchemaVersion: BookSchemaVersion,
		Chapters:      nextChapters,
		Trash:         state.Outline.Trash,
	}
	nextBook := state.Book
	nextBook.Revision++
	nextBook.Stats = recomputeBookStats(nextOutline, state.Book.Stats.CleanAppliedCount+1, state.Book.Stats.StructureModified)
	nextBook.UpdatedAt = now

	if err := stage.writeMetadata(nextBook, nextOutline); err != nil {
		return BookState{}, BookCleanReport{}, err
	}
	if err := stage.replaceExisting(dir); err != nil {
		return BookState{}, BookCleanReport{}, err
	}
	return BookState{Book: nextBook, Outline: nextOutline}, report, nil
}

func runCleanAcrossChapters(
	ctx context.Context,
	bookDir string,
	chapters []ChapterEntry,
	spec libricore.CleanSpec,
	collectBodies bool,
) (map[string]string, BookCleanReport, error) {
	if len(spec.Rules) == 0 {
		return nil, BookCleanReport{Rules: []BookCleanRuleReport{}}, nil
	}

	var bodies map[string]string
	if collectBodies {
		bodies = make(map[string]string)
	}

	ruleOrder := make([]string, 0, len(spec.Rules))
	ruleMap := make(map[string]*BookCleanRuleReport, len(spec.Rules))
	samplesPerRule := make(map[string]int, len(spec.Rules))
	samples := make([]BookCleanDiffSample, 0)
	diags := make([]libricore.Diagnostic, 0)
	changedChapters := 0
	anyChanged := false

	opts := clean.Options{
		IsHeadingCandidate: func(line string) bool {
			return outline.IsCandidateLine(line, outline.DefaultMaxTitleRunes)
		},
	}

	for _, ch := range chapters {
		if ctx.Err() != nil {
			return nil, BookCleanReport{}, libricore.WrapError(libricore.CodeCanceled, "clean canceled", ctx.Err())
		}
		chPath, err := chapterFilePath(bookDir, ch.ID)
		if err != nil {
			return nil, BookCleanReport{}, err
		}
		raw, err := storage.ReadRegularFileBounded(chPath, MaxSaveChapterBytes*4)
		if err != nil {
			return nil, BookCleanReport{}, apperr.Wrap(apperr.CodeInternal, "read chapter for clean", err)
		}
		lines := splitLinesNormalized(string(raw))
		outLines, rep, err := clean.ApplyLines(ctx, lines, spec, opts)
		if err != nil {
			return nil, BookCleanReport{}, err
		}

		for _, rr := range rep.Rules {
			agg, exists := ruleMap[rr.RuleID]
			if !exists {
				agg = &BookCleanRuleReport{RuleID: rr.RuleID}
				ruleMap[rr.RuleID] = agg
				ruleOrder = append(ruleOrder, rr.RuleID)
			}
			agg.Hits += rr.Hits
			agg.LinesDel += rr.LinesDel
			if agg.Err == "" && rr.Err != "" {
				agg.Err = rr.Err
			}
			for _, ln := range rr.FirstLines {
				if len(agg.FirstHits) >= maxFirstHitsPerRule {
					break
				}
				agg.FirstHits = append(agg.FirstHits, BookCleanRuleHit{ChapterID: ch.ID, Line: ln})
			}
		}

		for _, s := range rep.Samples {
			if samplesPerRule[s.RuleID] >= maxDiffSamplesRule {
				continue
			}
			samplesPerRule[s.RuleID]++
			samples = append(samples, BookCleanDiffSample{
				ChapterID:    ch.ID,
				ChapterTitle: ch.Title,
				RuleID:       s.RuleID,
				Line:         s.Line,
				Before:       s.Before,
				After:        s.After,
			})
		}

		for _, d := range rep.Diagnostics {
			if len(diags) >= 100 {
				break
			}
			mapped := d
			mapped.NodeID = ch.ID
			diags = append(diags, mapped)
		}

		if rep.Changed {
			anyChanged = true
			changedChapters++
			if collectBodies {
				bodies[ch.ID] = strings.Join(outLines, "\n")
			}
		}
	}

	rules := make([]BookCleanRuleReport, 0, len(ruleOrder))
	for _, id := range ruleOrder {
		rules = append(rules, *ruleMap[id])
	}
	return bodies, BookCleanReport{
		Rules:           rules,
		Changed:         anyChanged,
		ChangedChapters: changedChapters,
		Samples:         samples,
		Diagnostics:     diags,
	}, nil
}

func copyOptionalFile(ctx context.Context, src, dst string) error {
	if _, err := os.Lstat(src); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	_, _, err := storage.CopyFileContext(ctx, src, dst, 0o600)
	return err
}
