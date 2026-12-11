package library

import (
	"bufio"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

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
	maxCleanChapterSize = MaxSaveChapterBytes * 4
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

// ReRecognize 基于 raw/original.<ext> 重新解码与识别切分，通过可恢复目录替换事务原子更新整本书。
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

	origName := originalFileNameForFormat(state.Book.Source.Format)
	origSrc := filepath.Join(dir, rawDirName, origName)
	origHash, origSize, err := storage.FileSHA256AndSizeContext(ctx, origSrc)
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

	stagedOrig := stage.path(rawDirName, origName)
	if err := storage.LinkOrCopyStagedContext(ctx, origSrc, stagedOrig, 0o600); err != nil {
		return BookState{}, impact, mapCopyError(err)
	}
	if err := linkOrCopyOptionalStagedFile(ctx, filepath.Join(dir, recipeFileName), stage.path(recipeFileName)); err != nil {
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
	if err := refreshBookDiagnostics(ctx, stage.dir, &nextBook, nextOutline, diagRefreshOptions{fullBodyProbe: true}); err != nil {
		return BookState{}, impact, err
	}
	nextBook.Stats = recomputeBookStats(nextOutline, 0, false)
	nextBook.UpdatedAt = now

	if err := stage.writeMetadata(nextBook, nextOutline); err != nil {
		return BookState{}, impact, err
	}
	if err := stage.replaceExisting(dir, m.journalsDir); err != nil {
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
	if !hasEnabledCleanRule(spec) {
		if _, err := m.loadManifestAt(dir); err != nil {
			return BookCleanReport{}, err
		}
		return BookCleanReport{Rules: []BookCleanRuleReport{}}, nil
	}
	state, err := m.loadStateLocked(bookID)
	if err != nil {
		return BookCleanReport{}, err
	}

	acc := newCleanAccumulator(len(spec.Rules))
	opts := defaultCleanOptions()
	for _, ch := range state.Outline.Chapters {
		if ctx.Err() != nil {
			return BookCleanReport{}, libricore.WrapError(libricore.CodeCanceled, "clean canceled", ctx.Err())
		}
		chPath, err := chapterFilePath(dir, ch.ID)
		if err != nil {
			return BookCleanReport{}, err
		}
		raw, err := storage.ReadRegularFileBounded(chPath, maxCleanChapterSize)
		if err != nil {
			return BookCleanReport{}, apperr.Wrap(apperr.CodeInternal, "read chapter for clean", err)
		}
		_, rep, err := clean.ApplyLines(ctx, splitLinesNormalized(string(raw)), spec, opts)
		if err != nil {
			return BookCleanReport{}, err
		}
		acc.record(ch, rep)
	}
	return acc.finish(), nil
}

// ApplyClean 对受管书籍全部活跃章节执行流式清洗并通过可恢复目录替换事务原子落盘：
// 仅在命中首个改动章时惰性创建暂存目录，改动章流式直写、未改动章优先同卷硬链接，内存峰值控制在单章级别。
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
	if !hasEnabledCleanRule(spec) {
		return state, BookCleanReport{Rules: []BookCleanRuleReport{}}, nil
	}

	var stage *bookStage
	defer func() {
		stage.cleanup()
	}()

	now := m.nowRFC3339()
	acc := newCleanAccumulator(len(spec.Rules))
	opts := defaultCleanOptions()
	bw := bufio.NewWriterSize(nil, stagedWriteBufferBytes)
	nextChapters := make([]ChapterEntry, len(state.Outline.Chapters))
	bodyChangedIDs := make(map[string]struct{})

	ensureStage := func(priorCount int) error {
		if stage != nil {
			return nil
		}
		s, err := m.newBookStage("." + bookID + ".staged-clean-")
		if err != nil {
			return err
		}
		stage = s
		if err := linkCleanStaticAssets(ctx, dir, stage, state.Book.Source.Format, state.Outline.Trash); err != nil {
			return err
		}
		for k := range priorCount {
			prev := state.Outline.Chapters[k]
			srcPath, sErr := chapterFilePath(dir, prev.ID)
			if sErr != nil {
				return sErr
			}
			dstPath, dErr := chapterFilePath(stage.dir, prev.ID)
			if dErr != nil {
				return dErr
			}
			if err := storage.LinkOrCopyStagedContext(ctx, srcPath, dstPath, 0o600); err != nil {
				return mapCopyError(err)
			}
		}
		return nil
	}

	for i, ch := range state.Outline.Chapters {
		if ctx.Err() != nil {
			return BookState{}, BookCleanReport{}, libricore.WrapError(libricore.CodeCanceled, "clean canceled", ctx.Err())
		}
		chPath, err := chapterFilePath(dir, ch.ID)
		if err != nil {
			return BookState{}, BookCleanReport{}, err
		}
		raw, err := storage.ReadRegularFileBounded(chPath, maxCleanChapterSize)
		if err != nil {
			return BookState{}, BookCleanReport{}, apperr.Wrap(apperr.CodeInternal, "read chapter for clean", err)
		}
		outLines, rep, err := clean.ApplyLines(ctx, splitLinesNormalized(string(raw)), spec, opts)
		if err != nil {
			return BookState{}, BookCleanReport{}, err
		}
		acc.record(ch, rep)

		next := ch
		if rep.Changed {
			if err := ensureStage(i); err != nil {
				return BookState{}, BookCleanReport{}, err
			}
			dstPath, pathErr := chapterFilePath(stage.dir, ch.ID)
			if pathErr != nil {
				return BookState{}, BookCleanReport{}, pathErr
			}
			shaHex, nBytes, bodyRunes, writeErr := writeStagedLines(dstPath, outLines, bw)
			if writeErr != nil {
				return BookState{}, BookCleanReport{}, apperr.Wrap(apperr.CodeInternal, "write cleaned chapter", writeErr)
			}
			totalRunes := bodyRunes
			if next.HasTitleLine {
				totalRunes += utf8.RuneCountInString(next.Title)
			}
			next.Runes = totalRunes
			next.Lines = len(outLines)
			next.Bytes = nBytes
			next.ContentSHA256 = shaHex
			next.Cleaned = true
			next.UpdatedAt = now
			bodyChangedIDs[ch.ID] = struct{}{}
		} else if stage != nil {
			dstPath, pathErr := chapterFilePath(stage.dir, ch.ID)
			if pathErr != nil {
				return BookState{}, BookCleanReport{}, pathErr
			}
			if err := storage.LinkOrCopyStagedContext(ctx, chPath, dstPath, 0o600); err != nil {
				return BookState{}, BookCleanReport{}, mapCopyError(err)
			}
		}
		// 全书清洗应用后以最新状态建立基线，避免全书数百章同时亮编辑蓝点（原件仍可通过重新识别恢复）。
		next.OriginalSHA256 = next.ContentSHA256
		next.OriginalDisplay = next.Title
		next.Edited = false
		nextChapters[i] = next
	}

	report := acc.finish()
	if stage == nil || !report.Changed {
		return state, report, nil
	}

	nextOutline := BookOutline{
		SchemaVersion: BookSchemaVersion,
		Chapters:      nextChapters,
		Trash:         state.Outline.Trash,
	}
	nextBook := state.Book
	nextBook.Revision++
	if err := refreshBookDiagnostics(ctx, stage.dir, &nextBook, nextOutline, diagRefreshOptions{bodyCheckedIDs: bodyChangedIDs}); err != nil {
		return BookState{}, BookCleanReport{}, err
	}
	nextBook.Stats = recomputeBookStats(nextOutline, state.Book.Stats.CleanAppliedCount+1, state.Book.Stats.StructureModified)
	nextBook.UpdatedAt = now

	if err := stage.writeMetadata(nextBook, nextOutline); err != nil {
		return BookState{}, BookCleanReport{}, err
	}
	if err := stage.replaceExisting(dir, m.journalsDir); err != nil {
		return BookState{}, BookCleanReport{}, err
	}
	return BookState{Book: nextBook, Outline: nextOutline}, report, nil
}

func linkCleanStaticAssets(ctx context.Context, dir string, stage *bookStage, format libricore.Format, trash []TrashedChapter) error {
	origName := originalFileNameForFormat(format)
	if err := storage.LinkOrCopyStagedContext(ctx, filepath.Join(dir, rawDirName, origName), stage.path(rawDirName, origName), 0o600); err != nil {
		return mapCopyError(err)
	}
	if err := linkOrCopyOptionalStagedFile(ctx, filepath.Join(dir, recipeFileName), stage.path(recipeFileName)); err != nil {
		return mapCopyError(err)
	}
	if err := linkOrCopyOptionalStagedFile(ctx, filepath.Join(dir, readingFileName), stage.path(readingFileName)); err != nil {
		return mapCopyError(err)
	}
	if len(trash) > 0 {
		if err := os.MkdirAll(stage.path(trashDirName), 0o700); err != nil {
			return apperr.Wrap(apperr.CodeInternal, "prepare clean staging trash dir", err)
		}
	}
	for _, trashed := range trash {
		src, sErr := trashFilePath(dir, trashed.ID)
		if sErr != nil {
			return sErr
		}
		dst, dErr := trashFilePath(stage.dir, trashed.ID)
		if dErr != nil {
			return dErr
		}
		if err := linkOrCopyOptionalStagedFile(ctx, src, dst); err != nil {
			return mapCopyError(err)
		}
		baseSrc, bsErr := baselineFilePath(dir, trashed.ID)
		baseDst, bdErr := baselineFilePath(stage.dir, trashed.ID)
		if bsErr == nil && bdErr == nil {
			if info, statErr := os.Lstat(baseSrc); statErr == nil && info.Mode().IsRegular() {
				if mkErr := os.MkdirAll(stage.path(baselinesDirName), 0o700); mkErr != nil {
					return apperr.Wrap(apperr.CodeInternal, "prepare clean staging baselines dir", mkErr)
				}
				if err := linkOrCopyOptionalStagedFile(ctx, baseSrc, baseDst); err != nil {
					return mapCopyError(err)
				}
			}
		}
	}
	return nil
}

func hasEnabledCleanRule(spec libricore.CleanSpec) bool {
	for _, r := range spec.Rules {
		if r.Enabled {
			return true
		}
	}
	return false
}

func defaultCleanOptions() clean.Options {
	return clean.Options{
		IsHeadingCandidate: func(line string) bool {
			return outline.IsCandidateLine(line, outline.DefaultMaxTitleRunes)
		},
	}
}

type cleanAccumulator struct {
	ruleOrder       []string
	ruleMap         map[string]*BookCleanRuleReport
	samplesPerRule  map[string]int
	samples         []BookCleanDiffSample
	diags           []libricore.Diagnostic
	changedChapters int
	anyChanged      bool
}

func newCleanAccumulator(ruleHint int) *cleanAccumulator {
	return &cleanAccumulator{
		ruleOrder:      make([]string, 0, ruleHint),
		ruleMap:        make(map[string]*BookCleanRuleReport, ruleHint),
		samplesPerRule: make(map[string]int, ruleHint),
		samples:        make([]BookCleanDiffSample, 0),
		diags:          make([]libricore.Diagnostic, 0),
	}
}

func (a *cleanAccumulator) record(ch ChapterEntry, rep clean.Report) {
	for _, rr := range rep.Rules {
		agg, exists := a.ruleMap[rr.RuleID]
		if !exists {
			agg = &BookCleanRuleReport{RuleID: rr.RuleID}
			a.ruleMap[rr.RuleID] = agg
			a.ruleOrder = append(a.ruleOrder, rr.RuleID)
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
		if a.samplesPerRule[s.RuleID] >= maxDiffSamplesRule {
			continue
		}
		a.samplesPerRule[s.RuleID]++
		a.samples = append(a.samples, BookCleanDiffSample{
			ChapterID:    ch.ID,
			ChapterTitle: ch.Title,
			RuleID:       s.RuleID,
			RuleKind:     s.RuleKind,
			RulePattern:  s.RulePattern,
			Line:         s.Line,
			Before:       s.Before,
			After:        s.After,
		})
	}
	for _, d := range rep.Diagnostics {
		if len(a.diags) >= 100 {
			break
		}
		mapped := d
		mapped.NodeID = ch.ID
		a.diags = append(a.diags, mapped)
	}
	if rep.Changed {
		a.anyChanged = true
		a.changedChapters++
	}
}

func (a *cleanAccumulator) finish() BookCleanReport {
	rules := make([]BookCleanRuleReport, 0, len(a.ruleOrder))
	for _, id := range a.ruleOrder {
		rules = append(rules, *a.ruleMap[id])
	}
	return BookCleanReport{
		Rules:           rules,
		Changed:         a.anyChanged,
		ChangedChapters: a.changedChapters,
		Samples:         a.samples,
		Diagnostics:     a.diags,
	}
}

func linkOrCopyOptionalStagedFile(ctx context.Context, src, dst string) error {
	if _, err := os.Lstat(src); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return storage.LinkOrCopyStagedContext(ctx, src, dst, 0o600)
}
