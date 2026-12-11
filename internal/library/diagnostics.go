package library

import (
	"context"
	"io"
	"path/filepath"
	"slices"
	"unicode/utf8"

	"librikit/internal/apperr"
	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/diagnose"
	"librikit/libricore/outline"
)

type diagRefreshOptions struct {
	// touchedIDs 标记本次被用户编辑或直接结构操作确认过的章节，用于自动收敛 outline.recovered。
	touchedIDs map[string]struct{}
	// bodyCheckedIDs 标记本次正文发生变动的章节，仅对这些章节重检短章作者感言与异常章正文探针。
	bodyCheckedIDs map[string]struct{}
	// fullBodyProbe 为 true 时对全部候选章执行完整正文探针（导入 / 重识别场景）。
	fullBodyProbe bool
}

func idSet(ids ...string) map[string]struct{} {
	if len(ids) == 0 {
		return nil
	}
	set := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if id != "" {
			set[id] = struct{}{}
		}
	}
	return set
}

// OpenBook 在单次写锁下打开受管书籍：刷新最近打开时间、按需增量校准风格与诊断，并返回最新状态。
func (m *Manager) OpenBook(ctx context.Context, bookID string) (BookState, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return BookState{}, apperr.Wrap(apperr.CodeCanceled, "open book canceled", err)
	}
	unlock, err := m.lockBook(bookID)
	if err != nil {
		return BookState{}, err
	}
	defer unlock()

	dir, err := m.bookDir(bookID)
	if err != nil {
		return BookState{}, err
	}
	state, err := m.loadStateLocked(bookID)
	if err != nil {
		return BookState{}, err
	}
	state.Book.LastOpenedAt = m.nowRFC3339()
	if err := refreshBookDiagnostics(ctx, dir, &state.Book, state.Outline, diagRefreshOptions{}); err != nil {
		return BookState{}, err
	}
	if err := writeJSONPrivate(filepath.Join(dir, manifestFileName), state.Book); err != nil {
		return BookState{}, apperr.Wrap(apperr.CodeInternal, "save book manifest", err)
	}
	return state, nil
}

// refreshChapterOrdinal 根据当前展示标题重新提取章节序号（特殊章、前言与全文节点始终清空序号）。
func refreshChapterOrdinal(ch *ChapterEntry) {
	if ch == nil {
		return
	}
	if !ch.HasTitleLine ||
		ch.Kind == libricore.NodeSpecial ||
		ch.Kind == libricore.NodeFrontMatter ||
		ch.Kind == libricore.NodeFullText {
		ch.Ordinal = nil
		ch.OrdinalEnd = nil
		return
	}
	if ord, ordEnd, ok := outline.ExtractOrdinalRange(ch.Title); ok {
		ch.Ordinal = new(ord)
		ch.OrdinalEnd = ordEnd
		return
	}
	ch.Ordinal = nil
	ch.OrdinalEnd = nil
}

// refreshBookDiagnostics 以受管书库当前活跃章节为唯一事实源，统一委托 libricore/diagnose 刷新风格与诊断。
// 增量模式下复用未改动章节的历史正文感言与候选标题探针快照；若上下文在探针中途取消则直接返回取消错误，绝不写回不完整快照。
func refreshBookDiagnostics(
	ctx context.Context,
	bookDir string,
	manifest *BookManifest,
	bookOutline BookOutline,
	opts diagRefreshOptions,
) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return apperr.Wrap(apperr.CodeCanceled, "refresh book diagnostics canceled", err)
	}
	entries := buildDiagnoseEntries(bookOutline.Chapters)
	baseDiags, preservedBodyNotes, preservedProbes := collectPreservedDiagnostics(manifest.Diagnostics, opts.touchedIDs)

	var bodyCheckIDs map[string]struct{}
	if !opts.fullBodyProbe {
		if opts.bodyCheckedIDs != nil {
			bodyCheckIDs = opts.bodyCheckedIDs
		} else {
			// 空非 nil map：进入增量模式，未改动章复用 preservedBodyNotes / preservedProbes，仅对历史未迁移或新晋超大章补探。
			bodyCheckIDs = map[string]struct{}{}
		}
	}

	var opener diagnose.ContentOpener
	if bookDir != "" {
		opener = openManagedChapterContent(bookDir)
	}
	var extraProbeRules []*outline.CompiledRule
	if manifest.Recognition.Custom != nil {
		if cr, err := outline.CompileCustomProbeRule(*manifest.Recognition.Custom); err == nil {
			extraProbeRules = []*outline.CompiledRule{cr}
		}
	}

	rep := diagnose.Analyze(ctx, diagnose.Input{
		Entries:                  entries,
		RuleSummary:              manifest.RuleSummary,
		BaseDiagnostics:          baseDiags,
		OpenContent:              opener,
		ExtraProbeRules:          extraProbeRules,
		PreservedBodyAuthorNotes: preservedBodyNotes,
		PreservedProbes:          preservedProbes,
		BodyCheckIDs:             bodyCheckIDs,
	})
	if err := ctx.Err(); err != nil {
		return apperr.Wrap(apperr.CodeCanceled, "refresh book diagnostics canceled", err)
	}
	manifest.OutlineStyle = rep.Style
	manifest.Diagnostics = rep.Diagnostics
	return nil
}

func buildDiagnoseEntries(chapters []ChapterEntry) []diagnose.Entry {
	entries := make([]diagnose.Entry, len(chapters))
	for i, ch := range chapters {
		entries[i] = diagnose.Entry{
			ID:           ch.ID,
			Kind:         ch.Kind,
			Title:        ch.Title,
			RawTitle:     ch.RawTitle,
			Ordinal:      ch.Ordinal,
			OrdinalEnd:   ch.OrdinalEnd,
			Level:        ch.Level,
			HasTitleLine: ch.HasTitleLine,
			Runes:        ch.Runes,
			BodyRunes:    chapterBodyRunes(ch),
			HasBodyRunes: true,
			RuleID:       ch.RuleID,
			Edited:       ch.Edited,
		}
	}
	return entries
}

func collectPreservedDiagnostics(
	existing []libricore.Diagnostic,
	touchedIDs map[string]struct{},
) (
	base []libricore.Diagnostic,
	bodyAuthorNotes map[string]struct{},
	probes map[string]diagnose.PreservedProbe,
) {
	bodyAuthorNotes = make(map[string]struct{})
	probes = make(map[string]diagnose.PreservedProbe)
	for _, d := range existing {
		switch d.Code {
		case libricore.DiagTextIOLowConfidence,
			libricore.DiagTextIOMaybeWrongCharset,
			libricore.DiagOutlineLowStructureScore:
			base = append(base, d)
		case libricore.DiagOutlineRecovered:
			if d.NodeID == "" {
				continue
			}
			if _, touched := touchedIDs[d.NodeID]; touched {
				continue
			}
			base = append(base, d)
		case libricore.DiagOutlineAuthorNote:
			if d.NodeID != "" {
				bodyAuthorNotes[d.NodeID] = struct{}{}
			}
		case libricore.DiagOutlineOversized, libricore.DiagOutlineOversizedFrontMatter:
			// 仅复用由新版 diagnose 引擎产出过的探针快照；历史旧书（Source 为空）将在首次 OpenBook 时自动迁移补探一次。
			if d.NodeID == "" || d.Source != libricore.SourceDiagnose {
				continue
			}
			var splitActions []libricore.DiagnosticAction
			for _, a := range d.Actions {
				if a.Kind == libricore.DiagActionSplitAtLine {
					splitActions = append(splitActions, a)
				}
			}
			probes[d.NodeID] = diagnose.PreservedProbe{
				Candidates: slices.Clone(d.Candidates),
				Actions:    splitActions,
			}
		}
	}
	return base, bodyAuthorNotes, probes
}

func openManagedChapterContent(bookDir string) diagnose.ContentOpener {
	return func(_ context.Context, entry diagnose.Entry) (io.ReadCloser, error) {
		chPath, err := chapterFilePath(bookDir, entry.ID)
		if err != nil {
			return nil, err
		}
		f, _, err := storage.OpenRegularFileNoFollow(chPath)
		if err != nil {
			return nil, err
		}
		return f, nil
	}
}

func chapterBodyRunes(ch ChapterEntry) int {
	if ch.Bytes <= 0 || ch.Lines <= 0 {
		return 0
	}
	if !ch.HasTitleLine {
		return max(0, ch.Runes)
	}
	return max(0, ch.Runes-utf8.RuneCountInString(ch.Title))
}
