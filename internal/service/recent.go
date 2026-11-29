package service

import (
	"context"
	"strings"

	"librikit/internal/apperr"
	"librikit/internal/session"
	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/pipeline"
)

func (s *Service) ListRecentFiles() []storage.RecentFile {
	return s.recentStore.ListFiles()
}

func (s *Service) RemoveRecentFile(path string) ([]storage.RecentFile, error) {
	return s.recentStore.RemoveFile(path)
}

func (s *Service) ClearRecentFiles() error {
	return s.recentStore.ClearFiles()
}

func (s *Service) ParseBookFilename(path string) storage.BookMetadataPatch {
	title, author := storage.ParseBookFilename(path)
	return storage.BookMetadataPatch{Name: title, Author: author}
}

func (s *Service) UpdateRecentMetadata(path string, patch storage.BookMetadataPatch) ([]storage.RecentFile, error) {
	if strings.TrimSpace(path) == "" {
		return nil, apperr.New(apperr.CodeInvalidConfig, "book path is required")
	}
	normalized := storage.NormalizeBookMetadata(patch)
	if normalized.Name == "" {
		return nil, apperr.New(apperr.CodeInvalidConfig, "book title is required")
	}
	files, found, err := s.recentStore.UpdateMetadata(path, normalized)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, apperr.New(apperr.CodeNotFound, "recent book not found")
	}
	return files, nil
}

// AddRecentBook 扫描本地文件并按指定元数据原子写入最近书籍列表，不占用工作台活跃会话槽位。
func (s *Service) AddRecentBook(
	ctx context.Context,
	path string,
	meta storage.BookMetadataPatch,
) ([]storage.RecentFile, error) {
	if strings.TrimSpace(path) == "" {
		return nil, apperr.New(apperr.CodeInvalidConfig, "book path is required")
	}
	normalized := storage.NormalizeBookMetadata(meta)
	if normalized.Name == "" {
		return nil, apperr.New(apperr.CodeInvalidConfig, "book title is required")
	}
	pipeSess, err := pipeline.Inspect(ctx, pipeline.Input{
		Path:     path,
		CacheDir: storage.CacheDir(s.rootDir),
	}, s.defaultRecognitionSpec(), s.presetStore.ExtraRuleDefs())
	if err != nil {
		return nil, err
	}
	defer func() { _ = pipeSess.Close() }()

	src := pipeSess.Source()
	summary := buildRecentSummaryParts(src.Encoding.Charset, pipeSess.Stats(), pipeSess.Diagnostics())
	return s.recentStore.UpsertFile(storage.RecentFile{
		Path:    src.Path,
		Name:    normalized.Name,
		Author:  normalized.Author,
		Genre:   normalized.Genre,
		Format:  string(src.Format),
		Size:    src.Size,
		Summary: &summary,
	}, true)
}

func (s *Service) OpenWorkbenchFile(ctx context.Context, path, encoding string) (session.Snapshot, error) {
	spec := s.defaultRecognitionSpec()
	extra := s.presetStore.ExtraRuleDefs()
	snap, err := s.sessionMgr.Open(ctx, path, encoding, spec, extra)
	if err != nil {
		return session.Snapshot{}, err
	}
	s.recordRecentFromSnapshot(snap)
	return snap, nil
}

func buildRecentSummaryParts(charset string, stats libricore.DocumentStats, diags []libricore.Diagnostic) storage.RecentSummary {
	hasErrors := false
	for _, diag := range diags {
		if diag.Severity == libricore.SeverityError {
			hasErrors = true
			break
		}
	}
	return storage.RecentSummary{
		Encoding:         charset,
		Chapters:         stats.Chapters,
		Runes:            stats.Runes,
		DiagnosticsCount: len(diags),
		HasErrors:        hasErrors,
	}
}

func buildRecentSummary(snap session.Snapshot) storage.RecentSummary {
	return buildRecentSummaryParts(snap.Source.Encoding.Charset, snap.Stats, snap.Diagnostics)
}

func (s *Service) recordRecentFromSnapshot(snap session.Snapshot) {
	if snap.IsMerge || strings.TrimSpace(snap.Source.Path) == "" {
		return
	}
	title, author := storage.ParseBookFilename(snap.Source.Path)
	if title == "" {
		title = strings.TrimSpace(snap.Source.Name)
	}
	summary := buildRecentSummary(snap)
	_, _ = s.recentStore.UpsertFile(storage.RecentFile{
		Path:    snap.Source.Path,
		Name:    title,
		Author:  author,
		Format:  string(snap.Source.Format),
		Size:    snap.Source.Size,
		Summary: &summary,
	}, false)
}

func (s *Service) updateRecentSummaryFromSnapshot(snap session.Snapshot) {
	if snap.IsMerge || strings.TrimSpace(snap.Source.Path) == "" {
		return
	}
	_ = s.recentStore.UpdateSummary(snap.Source.Path, buildRecentSummary(snap))
}
