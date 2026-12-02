package library

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"

	"librikit/internal/apperr"
	"librikit/internal/storage"
	"librikit/libricore"
)

const (
	manifestFileName = "book.json"
	outlineFileName  = "outline.json"
	recipeFileName   = "recipe.json"
	rawDirName       = "raw"
	chaptersDirName  = "chapters"
	baselinesDirName = "baselines"
	trashDirName     = "trash"
)

type bookLockEntry struct {
	mu   sync.RWMutex
	refs int
}

// Manager 负责受管书库的线程安全读写、每书串行化锁、启动恢复与目录生命周期管理。
type Manager struct {
	rootDir     string
	booksDir    string
	journalsDir string
	scratchDir  string
	stagingDir  string
	mu          sync.Mutex
	bookLocks   map[string]*bookLockEntry
	nowFn       func() time.Time
}

// NewManager 创建受管书库管理器；若 runID 为空或非法则自动生成一次性 UUIDv7 沙箱标识。
func NewManager(rootDir, runID string) *Manager {
	trimmedRunID := strings.TrimSpace(runID)
	if trimmedRunID == "" || storage.ValidateSafeID(trimmedRunID) != nil {
		trimmedRunID = uuid.NewV7().String()
	}
	return &Manager{
		rootDir:     rootDir,
		booksDir:    storage.BooksDir(rootDir),
		journalsDir: storage.JournalsDir(rootDir),
		scratchDir:  storage.RunScratchDir(rootDir, trimmedRunID),
		stagingDir:  storage.RunStagingDir(rootDir, trimmedRunID),
		bookLocks:   make(map[string]*bookLockEntry),
		nowFn:       time.Now,
	}
}

// BooksDir 返回受管书库根目录绝对路径。
func (m *Manager) BooksDir() string {
	return m.booksDir
}

// BootstrapRecover 初始化书库与事务日志目录，并逐本持书锁恢复未完成的目录原子替换事务。
func (m *Manager) BootstrapRecover(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := storage.EnsurePrivateDir(m.booksDir); err != nil {
		return err
	}
	if err := storage.EnsurePrivateDir(m.journalsDir); err != nil {
		return err
	}
	targets, err := storage.PendingReplacementTargets(m.journalsDir)
	if err != nil {
		return err
	}
	var errs error
	for _, targetBase := range targets {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		id, idErr := validateID(targetBase, "bookId")
		if idErr != nil {
			continue
		}
		unlock, lockErr := m.lockBook(id)
		if lockErr != nil {
			errs = errors.Join(errs, lockErr)
			continue
		}
		recErr := storage.RecoverDirectoryReplacement(filepath.Join(m.booksDir, id), m.journalsDir)
		unlock()
		if recErr != nil {
			errs = errors.Join(errs, recErr)
		}
	}
	return errs
}

// ListBooks 返回书库中全部有效受管书籍摘要，按最近打开与更新时间倒序排列。
func (m *Manager) ListBooks() ([]BookSummary, error) {
	entries, err := os.ReadDir(m.booksDir)
	if errors.Is(err, os.ErrNotExist) {
		return []BookSummary{}, nil
	}
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "read books directory", err)
	}
	books := make([]BookSummary, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if _, parseErr := uuid.Parse(entry.Name()); parseErr != nil {
			continue
		}
		manifest, loadErr := m.loadManifest(entry.Name())
		if loadErr != nil {
			continue
		}
		books = append(books, manifest.Summary())
	}
	slices.SortFunc(books, func(a, b BookSummary) int {
		if c := strings.Compare(b.LastOpenedAt, a.LastOpenedAt); c != 0 {
			return c
		}
		if c := strings.Compare(b.UpdatedAt, a.UpdatedAt); c != 0 {
			return c
		}
		return strings.Compare(b.ID, a.ID)
	})
	return books, nil
}

// GetBookState 读取指定书籍的完整清单与目录事实。
func (m *Manager) GetBookState(bookID string) (BookState, error) {
	unlock, err := m.rlockBook(bookID)
	if err != nil {
		return BookState{}, err
	}
	defer unlock()
	return m.loadStateLocked(bookID)
}

// TouchLastOpened 刷新书籍的最近打开时间（不递增内容 Revision）。
func (m *Manager) TouchLastOpened(bookID string) (BookManifest, error) {
	unlock, err := m.lockBook(bookID)
	if err != nil {
		return BookManifest{}, err
	}
	defer unlock()
	dir, err := m.bookDir(bookID)
	if err != nil {
		return BookManifest{}, err
	}
	manifest, err := m.loadManifestAt(dir)
	if err != nil {
		return BookManifest{}, err
	}
	manifest.LastOpenedAt = m.nowRFC3339()
	if err := writeJSONPrivate(filepath.Join(dir, manifestFileName), manifest); err != nil {
		return BookManifest{}, apperr.Wrap(apperr.CodeInternal, "save book manifest", err)
	}
	return manifest, nil
}

// UpdateBookMeta 原地更新书籍元数据（书名、作者与题材分类）。
func (m *Manager) UpdateBookMeta(bookID string, patch storage.BookMetadataPatch) (BookManifest, error) {
	normalized := storage.NormalizeBookMetadata(patch)
	if normalized.Name == "" {
		return BookManifest{}, apperr.New(apperr.CodeInvalidConfig, "book title is required")
	}
	unlock, err := m.lockBook(bookID)
	if err != nil {
		return BookManifest{}, err
	}
	defer unlock()
	dir, err := m.bookDir(bookID)
	if err != nil {
		return BookManifest{}, err
	}
	manifest, err := m.loadManifestAt(dir)
	if err != nil {
		return BookManifest{}, err
	}
	if manifest.Name == normalized.Name && manifest.Author == normalized.Author && manifest.Genre == normalized.Genre {
		return manifest, nil
	}
	manifest.Name = normalized.Name
	manifest.Author = normalized.Author
	manifest.Genre = normalized.Genre
	manifest.Revision++
	manifest.UpdatedAt = m.nowRFC3339()
	if err := writeJSONPrivate(filepath.Join(dir, manifestFileName), manifest); err != nil {
		return BookManifest{}, apperr.Wrap(apperr.CodeInternal, "save book manifest", err)
	}
	return manifest, nil
}

// DeleteBook 永久删除书库中的指定受管书籍目录（不影响外部原始文件）。
func (m *Manager) DeleteBook(bookID string) error {
	id, err := validateID(bookID, "bookId")
	if err != nil {
		return err
	}
	unlock, err := m.lockBook(id)
	if err != nil {
		return err
	}
	defer unlock()
	dir := filepath.Join(m.booksDir, id)
	if err := storage.RecoverDirectoryReplacement(dir, m.journalsDir); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "recover book replacement before delete", err)
	}
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return apperr.New(apperr.CodeNotFound, "book not found").WithParam("bookId", bookID)
	}
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "stat book directory", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return apperr.New(apperr.CodeInvalidConfig, "book path is not a regular directory")
	}
	if err := storage.RemoveAllWithRetry(dir); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "delete book directory", err)
	}
	return nil
}

// LoadBookRecipe 读取书籍上次保存的配方；不存在或损坏时返回 false。
func (m *Manager) LoadBookRecipe(bookID string) (libricore.Recipe, bool, error) {
	unlock, err := m.rlockBook(bookID)
	if err != nil {
		return libricore.Recipe{}, false, err
	}
	defer unlock()
	dir, err := m.bookDir(bookID)
	if err != nil {
		return libricore.Recipe{}, false, err
	}
	raw, err := storage.ReadRegularFileBounded(filepath.Join(dir, recipeFileName), maxRecipeBytes)
	if errors.Is(err, os.ErrNotExist) {
		return libricore.Recipe{}, false, nil
	}
	if err != nil {
		return libricore.Recipe{}, false, nil
	}
	var recipe libricore.Recipe
	if err := json.Unmarshal(storage.StripUTF8BOM(raw), &recipe); err != nil {
		return libricore.Recipe{}, false, nil
	}
	if err := recipe.Validate(); err != nil {
		return libricore.Recipe{}, false, nil
	}
	return recipe, true, nil
}

// SaveBookRecipe 持久化书籍的处理与导出配方。
func (m *Manager) SaveBookRecipe(bookID string, recipe libricore.Recipe) error {
	if err := recipe.Validate(); err != nil {
		return err
	}
	unlock, err := m.lockBook(bookID)
	if err != nil {
		return err
	}
	defer unlock()
	dir, err := m.bookDir(bookID)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(filepath.Join(dir, manifestFileName)); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return apperr.New(apperr.CodeNotFound, "book not found").WithParam("bookId", bookID)
		}
		return apperr.Wrap(apperr.CodeInternal, "stat book manifest", err)
	}
	return writeJSONPrivate(filepath.Join(dir, recipeFileName), recipe)
}

func (m *Manager) acquireBookLock(bookID string) (string, *bookLockEntry, error) {
	id, err := validateID(bookID, "bookId")
	if err != nil {
		return "", nil, err
	}
	m.mu.Lock()
	entry := m.bookLocks[id]
	if entry == nil {
		entry = &bookLockEntry{}
		m.bookLocks[id] = entry
	}
	entry.refs++
	m.mu.Unlock()
	return id, entry, nil
}

func (m *Manager) releaseBookLock(id string, entry *bookLockEntry) {
	m.mu.Lock()
	entry.refs--
	if entry.refs == 0 && m.bookLocks[id] == entry {
		delete(m.bookLocks, id)
	}
	m.mu.Unlock()
}

func (m *Manager) lockBook(bookID string) (func(), error) {
	id, entry, err := m.acquireBookLock(bookID)
	if err != nil {
		return nil, err
	}
	entry.mu.Lock()
	return func() {
		entry.mu.Unlock()
		m.releaseBookLock(id, entry)
	}, nil
}

func (m *Manager) rlockBook(bookID string) (func(), error) {
	id, entry, err := m.acquireBookLock(bookID)
	if err != nil {
		return nil, err
	}
	entry.mu.RLock()
	return func() {
		entry.mu.RUnlock()
		m.releaseBookLock(id, entry)
	}, nil
}

func (m *Manager) bookDir(bookID string) (string, error) {
	id, err := validateID(bookID, "bookId")
	if err != nil {
		return "", err
	}
	return filepath.Join(m.booksDir, id), nil
}

func (m *Manager) loadManifest(bookID string) (BookManifest, error) {
	unlock, err := m.rlockBook(bookID)
	if err != nil {
		return BookManifest{}, err
	}
	defer unlock()
	dir, err := m.bookDir(bookID)
	if err != nil {
		return BookManifest{}, err
	}
	return m.loadManifestAt(dir)
}

func (m *Manager) loadStateLocked(bookID string) (BookState, error) {
	dir, err := m.bookDir(bookID)
	if err != nil {
		return BookState{}, err
	}
	manifest, err := m.loadManifestAt(dir)
	if err != nil {
		return BookState{}, err
	}
	outline, err := m.loadOutlineAt(dir)
	if err != nil {
		return BookState{}, err
	}
	return BookState{Book: manifest, Outline: outline}, nil
}

func (m *Manager) loadManifestAt(dir string) (BookManifest, error) {
	raw, err := storage.ReadRegularFileBounded(filepath.Join(dir, manifestFileName), maxManifestBytes)
	if errors.Is(err, os.ErrNotExist) {
		return BookManifest{}, apperr.New(apperr.CodeNotFound, "book not found")
	}
	if err != nil {
		return BookManifest{}, apperr.Wrap(apperr.CodeInternal, "read book manifest", err)
	}
	var manifest BookManifest
	if err := json.Unmarshal(storage.StripUTF8BOM(raw), &manifest); err != nil {
		return BookManifest{}, apperr.Wrap(apperr.CodeInternal, "parse book manifest", err)
	}
	if manifest.Diagnostics == nil {
		manifest.Diagnostics = []libricore.Diagnostic{}
	}
	return manifest, nil
}

func (m *Manager) loadOutlineAt(dir string) (BookOutline, error) {
	raw, err := storage.ReadRegularFileBounded(filepath.Join(dir, outlineFileName), maxManifestBytes)
	if errors.Is(err, os.ErrNotExist) {
		return BookOutline{}, apperr.New(apperr.CodeNotFound, "book outline not found")
	}
	if err != nil {
		return BookOutline{}, apperr.Wrap(apperr.CodeInternal, "read book outline", err)
	}
	var outline BookOutline
	if err := json.Unmarshal(storage.StripUTF8BOM(raw), &outline); err != nil {
		return BookOutline{}, apperr.Wrap(apperr.CodeInternal, "parse book outline", err)
	}
	if outline.Chapters == nil {
		outline.Chapters = []ChapterEntry{}
	}
	if outline.Trash == nil {
		outline.Trash = []TrashedChapter{}
	}
	return outline, nil
}

func (m *Manager) nowRFC3339() string {
	return m.nowFn().UTC().Format(time.RFC3339)
}

func validateID(raw, param string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, `/\`) || strings.Contains(trimmed, "..") {
		return "", apperr.New(apperr.CodeInvalidConfig, "invalid identifier").WithParam(param, raw)
	}
	if _, err := uuid.Parse(trimmed); err != nil {
		return "", apperr.New(apperr.CodeInvalidConfig, "identifier must be a valid UUID").WithParam(param, raw)
	}
	return trimmed, nil
}

func chapterFilePath(bookDir, chapterID string) (string, error) {
	id, err := validateID(chapterID, "chapterId")
	if err != nil {
		return "", err
	}
	return filepath.Join(bookDir, chaptersDirName, id+".txt"), nil
}

func trashFilePath(bookDir, chapterID string) (string, error) {
	id, err := validateID(chapterID, "chapterId")
	if err != nil {
		return "", err
	}
	return filepath.Join(bookDir, trashDirName, id+".txt"), nil
}

func baselineFilePath(bookDir, chapterID string) (string, error) {
	id, err := validateID(chapterID, "chapterId")
	if err != nil {
		return "", err
	}
	return filepath.Join(bookDir, baselinesDirName, id+".txt"), nil
}

func (m *Manager) ensureScratchDir() error {
	if err := storage.EnsurePrivateDir(m.scratchDir); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "prepare library scratch directory", err)
	}
	return nil
}

func ensureBookSubdirs(dir string) error {
	for _, sub := range []string{rawDirName, chaptersDirName} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
			return err
		}
	}
	return nil
}

func writeJSONPrivate(path string, value any) error {
	return storage.WritePrivateFileFrom(path, func(w io.Writer) error {
		if err := json.MarshalWrite(w, value); err != nil {
			return err
		}
		_, err := w.Write(stagedLF)
		return err
	})
}

func recomputeBookStats(outline BookOutline, cleanAppliedCount int, structureModified bool) BookStats {
	stats := BookStats{
		Chapters:          len(outline.Chapters),
		TrashedChapters:   len(outline.Trash),
		CleanAppliedCount: cleanAppliedCount,
		StructureModified: structureModified,
	}
	for _, ch := range outline.Chapters {
		stats.Runes += ch.Runes
		stats.Bytes += ch.Bytes
		if ch.Edited {
			stats.EditedChapters++
		}
	}
	return stats
}
