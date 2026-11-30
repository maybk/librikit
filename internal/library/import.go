package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
	"uuid"

	"librikit/internal/apperr"
	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/codec"
	_ "librikit/libricore/codec/md"  // 注册 Markdown 读取器
	_ "librikit/libricore/codec/txt" // 注册 TXT 读取器
	"librikit/libricore/merge"
	"librikit/libricore/outline"
	"librikit/libricore/outline/builtin"
	"librikit/libricore/textio"
)

type extractedChaptersResult struct {
	encoding     libricore.Encoding
	outlineStyle libricore.Style
	ruleSummary  libricore.RuleSummary
	diagnostics  []libricore.Diagnostic
	chapters     []ChapterEntry
}

// ImportFile 将外部 TXT/Markdown 文件导入受管书库：流式归档原件、自动探测编码与识别切分，原子发布。
func (m *Manager) ImportFile(
	ctx context.Context,
	srcPath string,
	meta storage.BookMetadataPatch,
	encoding string,
	spec libricore.RecognitionSpec,
	extraRules []builtin.RuleDef,
) (BookState, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	cleanedSrc := filepath.Clean(strings.TrimSpace(srcPath))
	if cleanedSrc == "" || cleanedSrc == "." {
		return BookState{}, apperr.New(apperr.CodeInputNotFound, "source file path is required")
	}
	normalizedMeta := resolveImportMeta(cleanedSrc, meta)
	format := inferBookFormat(cleanedSrc)
	spec = normalizeRecognitionSpec(spec)

	bookID := uuid.NewV7().String()
	stage, err := m.newBookStage(".import-" + bookID + "-")
	if err != nil {
		return BookState{}, err
	}
	defer stage.cleanup()

	origTarget := stage.path(rawDirName, originalFileName)
	origSHA, origSize, err := storage.CopyFileContext(ctx, cleanedSrc, origTarget, 0o600)
	if err != nil {
		return BookState{}, mapCopyError(err)
	}

	now := m.nowRFC3339()
	extracted, err := m.extractChaptersToDir(ctx, origTarget, format, encoding, spec, extraRules, stage.path(chaptersDirName), now)
	if err != nil {
		return BookState{}, err
	}

	bookOutline := BookOutline{
		SchemaVersion: BookSchemaVersion,
		Chapters:      extracted.chapters,
		Trash:         []TrashedChapter{},
	}
	manifest := BookManifest{
		SchemaVersion:  BookSchemaVersion,
		ID:             bookID,
		Revision:       1,
		SourceRevision: 1,
		Name:           normalizedMeta.Name,
		Author:         normalizedMeta.Author,
		Genre:          normalizedMeta.Genre,
		Source: BookSourceInfo{
			OriginPath:     cleanedSrc,
			OriginDir:      filepath.Dir(cleanedSrc),
			FileName:       filepath.Base(cleanedSrc),
			Format:         format,
			Encoding:       extracted.encoding,
			OriginalSize:   origSize,
			OriginalSHA256: origSHA,
		},
		Recognition:  spec,
		RuleSummary:  extracted.ruleSummary,
		OutlineStyle: extracted.outlineStyle,
		Diagnostics:  extracted.diagnostics,
		Stats:        recomputeBookStats(bookOutline, 0, false),
		CreatedAt:    now,
		UpdatedAt:    now,
		LastOpenedAt: now,
	}

	if err := stage.writeMetadata(manifest, bookOutline); err != nil {
		return BookState{}, err
	}
	if err := stage.publishNew(filepath.Join(m.booksDir, bookID)); err != nil {
		return BookState{}, err
	}
	return BookState{Book: manifest, Outline: bookOutline}, nil
}

// ImportPaths 扫描单文件、多文件或目录中的所有受支持文本文件并逐本导入书库，单本失败不阻断其余文件。
func (m *Manager) ImportPaths(
	ctx context.Context,
	paths []string,
	spec libricore.RecognitionSpec,
	extraRules []builtin.RuleDef,
) (ImportPathsResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	scanned, err := merge.Scan(ctx, paths)
	if err != nil {
		return ImportPathsResult{}, err
	}
	if len(scanned) == 0 {
		return ImportPathsResult{}, apperr.New(apperr.CodeInputEmpty, "no supported text or markdown files found")
	}

	res := ImportPathsResult{
		Imported: make([]BookSummary, 0, len(scanned)),
		Failed:   []ImportPathFailure{},
	}
	for _, f := range scanned {
		if ctx.Err() != nil {
			return res, libricore.WrapError(libricore.CodeCanceled, "batch import canceled", ctx.Err())
		}
		state, impErr := m.ImportFile(ctx, f.Path, storage.BookMetadataPatch{}, "", spec, extraRules)
		if impErr != nil {
			res.Failed = append(res.Failed, ImportPathFailure{
				Path:  f.Path,
				Error: impErr.Error(),
			})
			continue
		}
		res.Imported = append(res.Imported, state.Book.Summary())
	}
	return res, nil
}

// ImportMerged 将多文件合并流直接生成受管书籍并原子发布入库。
func (m *Manager) ImportMerged(
	ctx context.Context,
	name string,
	files []merge.InputFile,
	opts merge.Options,
	spec libricore.RecognitionSpec,
	extraRules []builtin.RuleDef,
) (BookState, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(files) == 0 {
		return BookState{}, apperr.New(apperr.CodeInputEmpty, "merge requires at least one file")
	}
	if opts.Name == "" {
		opts.Name = strings.TrimSpace(name)
	}
	mergedDoc, err := merge.Build(ctx, files, opts, m.cacheDir)
	if err != nil {
		return BookState{}, err
	}
	defer func() { _ = mergedDoc.Close() }()

	bookID := uuid.NewV7().String()
	stage, err := m.newBookStage(".import-" + bookID + "-")
	if err != nil {
		return BookState{}, err
	}
	defer stage.cleanup()

	origTarget := stage.path(rawDirName, originalFileName)
	origSHA, origSize, err := storage.CopyFileContext(ctx, mergedDoc.DataPath(), origTarget, 0o600)
	if err != nil {
		return BookState{}, mapCopyError(err)
	}

	format := mergedDoc.Source().Format
	if !format.Valid() {
		format = libricore.FormatTXT
	}
	spec = normalizeRecognitionSpec(spec)
	now := m.nowRFC3339()
	extracted, err := m.extractChaptersToDir(ctx, origTarget, format, textio.CharsetUTF8, spec, extraRules, stage.path(chaptersDirName), now)
	if err != nil {
		return BookState{}, err
	}

	bookName := strings.TrimSpace(name)
	if bookName == "" {
		bookName = strings.TrimSpace(mergedDoc.Source().Name)
	}
	if bookName == "" {
		bookName = "Merged Book"
	}
	ext := ".txt"
	if format == libricore.FormatMarkdown {
		ext = ".md"
	}
	bookOutline := BookOutline{
		SchemaVersion: BookSchemaVersion,
		Chapters:      extracted.chapters,
		Trash:         []TrashedChapter{},
	}
	manifest := BookManifest{
		SchemaVersion:  BookSchemaVersion,
		ID:             bookID,
		Revision:       1,
		SourceRevision: 1,
		Name:           bookName,
		Source: BookSourceInfo{
			OriginDir:      commonParentDir(files),
			FileName:       bookName + ext,
			Format:         format,
			IsMerged:       true,
			Encoding:       extracted.encoding,
			OriginalSize:   origSize,
			OriginalSHA256: origSHA,
		},
		Recognition:  spec,
		RuleSummary:  extracted.ruleSummary,
		OutlineStyle: extracted.outlineStyle,
		Diagnostics:  extracted.diagnostics,
		Stats:        recomputeBookStats(bookOutline, 0, false),
		CreatedAt:    now,
		UpdatedAt:    now,
		LastOpenedAt: now,
	}

	if err := stage.writeMetadata(manifest, bookOutline); err != nil {
		return BookState{}, err
	}
	if err := stage.publishNew(filepath.Join(m.booksDir, bookID)); err != nil {
		return BookState{}, err
	}
	return BookState{Book: manifest, Outline: bookOutline}, nil
}

func (m *Manager) extractChaptersToDir(
	ctx context.Context,
	originalPath string,
	format libricore.Format,
	encoding string,
	spec libricore.RecognitionSpec,
	extraRules []builtin.RuleDef,
	chaptersDir string,
	now string,
) (extractedChaptersResult, error) {
	reader, ok := codec.LookupReader(format)
	if !ok {
		return extractedChaptersResult{}, libricore.NewError(libricore.CodeRecipeInvalid, "no codec reader registered", "format", string(format))
	}
	stream, err := reader.Open(ctx, originalPath, codec.ReadOptions{
		Encoding: strings.TrimSpace(encoding),
		CacheDir: m.cacheDir,
	})
	if err != nil {
		return extractedChaptersResult{}, err
	}
	defer func() { _ = stream.Document.Close() }()

	hints := make([]outline.HeadingHint, len(stream.HeadingHints))
	for i, h := range stream.HeadingHints {
		hints[i] = outline.HeadingHint{Line: h.Line, Level: h.Level, Raw: h.Raw, Title: h.Title}
	}
	out, err := outline.Recognize(ctx, stream.Document, spec, outline.RecognizeOptions{
		ExtraRules:   extraRules,
		HeadingHints: hints,
	})
	if err != nil {
		return extractedChaptersResult{}, err
	}

	docReader, err := stream.Document.OpenReader()
	if err != nil {
		return extractedChaptersResult{}, err
	}
	defer func() { _ = docReader.Close() }()

	chapters := make([]ChapterEntry, 0, len(out.Nodes))
	nodeIDMap := make(map[string]string, len(out.Nodes))
	for _, node := range out.Nodes {
		if ctx.Err() != nil {
			return extractedChaptersResult{}, libricore.WrapError(libricore.CodeCanceled, "chapter extraction canceled", ctx.Err())
		}
		chID := uuid.NewV7().String()
		nodeIDMap[node.ID] = chID

		hasTitleLine := (node.Kind == libricore.NodeHeading || node.Kind == libricore.NodeSpecial) && node.Title.Line >= node.Range.StartLine && node.Title.Line <= node.Range.EndLine
		bodyStartLine := node.Range.StartLine
		if hasTitleLine && node.Title.Line == node.Range.StartLine {
			bodyStartLine++
		}

		var bodyLines []string
		if bodyStartLine <= node.Range.EndLine {
			bodyLines = make([]string, 0, node.Range.EndLine-bodyStartLine+1)
			for ln := bodyStartLine; ln <= node.Range.EndLine; ln++ {
				if hasTitleLine && ln == node.Title.Line {
					continue
				}
				lineText, readErr := stream.Document.ReadLineAt(docReader, ln)
				if readErr != nil {
					return extractedChaptersResult{}, readErr
				}
				bodyLines = append(bodyLines, lineText)
			}
		}

		bodyStr := strings.Join(bodyLines, "\n")
		bodyBytes := []byte(bodyStr)
		chPath := filepath.Join(chaptersDir, chID+".txt")
		if err := storage.WritePrivateFile(chPath, bodyBytes); err != nil {
			return extractedChaptersResult{}, apperr.Wrap(apperr.CodeInternal, "write extracted chapter", err)
		}

		displayTitle := strings.TrimSpace(node.Title.Display)
		if displayTitle == "" {
			displayTitle = strings.TrimSpace(node.Title.Raw)
		}
		level := node.Level
		if (node.Kind == libricore.NodeHeading || node.Kind == libricore.NodeSpecial) && !level.Valid() {
			level = libricore.LevelChapter
		}
		contentSHA := storage.SHA256Hex(bodyBytes)
		chapters = append(chapters, ChapterEntry{
			ID:              chID,
			Kind:            node.Kind,
			Title:           displayTitle,
			RawTitle:        node.Title.Raw,
			OriginalDisplay: displayTitle,
			Ordinal:         cloneIntPtr(node.Title.Ordinal),
			OrdinalEnd:      cloneIntPtr(node.Title.OrdinalEnd),
			Level:           level,
			HasTitleLine:    hasTitleLine,
			Runes:           countChapterRunes(displayTitle, hasTitleLine, bodyStr),
			Lines:           len(bodyLines),
			Bytes:           int64(len(bodyBytes)),
			ContentSHA256:   contentSHA,
			OriginalSHA256:  contentSHA,
			RuleID:          node.RuleID,
			Confidence:      node.Confidence,
			UpdatedAt:       now,
		})
	}

	diags := make([]libricore.Diagnostic, 0, len(stream.Document.Diagnostics())+len(out.Diagnostics))
	diags = append(diags, stream.Document.Diagnostics()...)
	for _, d := range out.Diagnostics {
		mapped := d
		if newID, ok := nodeIDMap[d.NodeID]; ok {
			mapped.NodeID = newID
		}
		diags = append(diags, mapped)
	}

	return extractedChaptersResult{
		encoding:     stream.Document.Encoding(),
		outlineStyle: out.Style,
		ruleSummary:  out.Rule,
		diagnostics:  diags,
		chapters:     chapters,
	}, nil
}

func resolveImportMeta(srcPath string, meta storage.BookMetadataPatch) storage.BookMetadataPatch {
	normalized := storage.NormalizeBookMetadata(meta)
	parsedTitle, parsedAuthor := storage.ParseBookFilename(srcPath)
	if normalized.Name == "" {
		normalized.Name = parsedTitle
	}
	if normalized.Name == "" {
		base := filepath.Base(srcPath)
		normalized.Name = strings.TrimSuffix(base, filepath.Ext(base))
	}
	if normalized.Author == "" {
		normalized.Author = parsedAuthor
	}
	return normalized
}

func inferBookFormat(path string) libricore.Format {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown":
		return libricore.FormatMarkdown
	default:
		return libricore.FormatTXT
	}
}

func normalizeRecognitionSpec(spec libricore.RecognitionSpec) libricore.RecognitionSpec {
	if strings.TrimSpace(spec.Mode) == "" {
		spec.Mode = libricore.RecognitionModeAuto
	}
	if strings.TrimSpace(spec.MarkdownHeadings) == "" {
		spec.MarkdownHeadings = libricore.MarkdownHeadingsUseSource
	}
	return spec
}

func commonParentDir(files []merge.InputFile) string {
	if len(files) == 0 {
		return ""
	}
	firstDir := filepath.Dir(filepath.Clean(files[0].Path))
	for _, f := range files[1:] {
		if filepath.Dir(filepath.Clean(f.Path)) != firstDir {
			return firstDir
		}
	}
	return firstDir
}

func mapCopyError(err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return apperr.Wrap(apperr.CodeInputNotFound, "source file not found", err)
	}
	return apperr.Wrap(apperr.CodeInternal, "copy source file into library", err)
}

func countChapterRunes(title string, hasTitleLine bool, body string) int {
	n := countNonNewlineRunes(body)
	if hasTitleLine {
		n += utf8.RuneCountInString(title)
	}
	return n
}

func countNonNewlineRunes(s string) int {
	n := 0
	for _, r := range s {
		if r != '\n' && r != '\r' {
			n++
		}
	}
	return n
}

func cloneIntPtr(v *int) *int {
	if v == nil {
		return nil
	}
	cp := *v
	return &cp
}
