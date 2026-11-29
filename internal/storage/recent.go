package storage

import (
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// RecentSchemaVersion 标识 recent.json 的持久化结构版本。
	RecentSchemaVersion = 1
	maxRecentFiles      = 12
	maxRecentOutputDirs = 20
	maxRecentFileBytes  = 512 * 1024
)

// RecentSummary 保存最近一次识别完成后的轻量文档摘要；nil 表示尚未生成摘要。
type RecentSummary struct {
	Encoding         string `json:"encoding"`
	Chapters         int    `json:"chapters"`
	Runes            int    `json:"runes"`
	DiagnosticsCount int    `json:"diagnosticsCount"`
	HasErrors        bool   `json:"hasErrors,omitempty"`
}

// BookMetadataPatch 描述书籍基础元数据（书名、作者、题材分类）的更新载荷。
type BookMetadataPatch struct {
	Name   string `json:"name"`
	Author string `json:"author"`
	Genre  string `json:"genre"`
}

// RecentFile 记录最近打开的文件路径、书籍元数据、打开时间与可选结构摘要。
type RecentFile struct {
	Path     string         `json:"path"`
	Name     string         `json:"name"`
	Author   string         `json:"author,omitempty"`
	Genre    string         `json:"genre,omitempty"`
	Format   string         `json:"format,omitempty"`
	Size     int64          `json:"size,omitempty"`
	OpenedAt string         `json:"openedAt"`
	Summary  *RecentSummary `json:"summary,omitempty"`
}

// RecentState 保存版本化的最近打开文件列表与近期输出根目录（用于崩溃残留清理）。
type RecentState struct {
	Version    int          `json:"version"`
	Files      []RecentFile `json:"files,omitempty"`
	OutputDirs []string     `json:"outputDirs,omitempty"`
}

// RecentStore 线程安全地持久化 ~/.librikit/recent.json。
type RecentStore struct {
	mu      sync.Mutex
	rootDir string
}

// NewRecentStore 创建最近记录存储。
func NewRecentStore(rootDir string) *RecentStore {
	return &RecentStore{rootDir: rootDir}
}

// Load 读取最近打开文件与输出目录记录；损坏时备份并返回空状态。
func (s *RecentStore) Load() RecentState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}

// ListFiles 返回最近打开文件列表（保证非 nil 切片，便于前端绑定一致处理）。
func (s *RecentStore) ListFiles() []RecentFile {
	s.mu.Lock()
	defer s.mu.Unlock()
	return nonNilRecentFiles(s.loadLocked().Files)
}

// RecordFile 将打开的文件置顶写入最近记录列表（覆盖已有元数据，最多保留 12 条）。
func (s *RecentStore) RecordFile(item RecentFile) error {
	_, err := s.UpsertFile(item, true)
	return err
}

// UpsertFile 在单次持锁下原子置顶写入书籍记录并返回更新后的列表（最多保留 12 条）。
// 当 overwriteMeta 为 false 且同路径记录已存在时，保留用户已编辑的书名、作者与题材。
func (s *RecentStore) UpsertFile(item RecentFile, overwriteMeta bool) ([]RecentFile, error) {
	cleaned, ok := cleanRecentPath(item.Path)
	if !ok {
		return s.ListFiles(), nil
	}
	item.Path = cleaned
	item.Name = normalizeMetaText(item.Name, maxBookTitleRunes)
	item.Author = normalizeMetaText(item.Author, maxBookAuthorRunes)
	item.Genre = normalizeMetaText(item.Genre, maxBookGenreRunes)

	s.mu.Lock()
	defer s.mu.Unlock()

	state := s.loadLocked()
	if item.OpenedAt == "" {
		item.OpenedAt = time.Now().UTC().Format(time.RFC3339)
	}
	if !overwriteMeta {
		for _, existing := range state.Files {
			if sameRecentPath(existing.Path, item.Path) {
				if existingName := normalizeMetaText(existing.Name, maxBookTitleRunes); existingName != "" {
					item.Name = existingName
				}
				item.Author = normalizeMetaText(existing.Author, maxBookAuthorRunes)
				item.Genre = normalizeMetaText(existing.Genre, maxBookGenreRunes)
				break
			}
		}
	}
	if item.Name == "" {
		parsedTitle, parsedAuthor := ParseBookFilename(item.Path)
		item.Name = parsedTitle
		if item.Name == "" {
			item.Name = filepath.Base(item.Path)
		}
		if item.Author == "" {
			item.Author = parsedAuthor
		}
	}
	if item.Summary != nil {
		cp := *item.Summary
		item.Summary = &cp
	}
	filtered := make([]RecentFile, 0, maxRecentFiles)
	filtered = append(filtered, item)
	for _, existing := range state.Files {
		if sameRecentPath(existing.Path, item.Path) {
			continue
		}
		filtered = append(filtered, existing)
		if len(filtered) >= maxRecentFiles {
			break
		}
	}
	state.Files = filtered
	if err := s.saveLocked(state); err != nil {
		return nil, err
	}
	return nonNilRecentFiles(state.Files), nil
}

// UpdateMetadata 原地更新指定路径书籍的书名、作者与题材分类，不改变打开时间与排序。
func (s *RecentStore) UpdateMetadata(path string, patch BookMetadataPatch) ([]RecentFile, bool, error) {
	cleaned, ok := cleanRecentPath(path)
	if !ok {
		return s.ListFiles(), false, nil
	}
	name := normalizeMetaText(patch.Name, maxBookTitleRunes)
	author := normalizeMetaText(patch.Author, maxBookAuthorRunes)
	genre := normalizeMetaText(patch.Genre, maxBookGenreRunes)

	s.mu.Lock()
	defer s.mu.Unlock()

	state := s.loadLocked()
	updated := false
	for i := range state.Files {
		if sameRecentPath(state.Files[i].Path, cleaned) {
			if name != "" {
				state.Files[i].Name = name
			}
			state.Files[i].Author = author
			state.Files[i].Genre = genre
			updated = true
			break
		}
	}
	if !updated {
		return nonNilRecentFiles(state.Files), false, nil
	}
	if err := s.saveLocked(state); err != nil {
		return nil, false, err
	}
	return nonNilRecentFiles(state.Files), true, nil
}

// UpdateSummary 原地刷新指定路径的轻量文档摘要，不改变其打开时间与排序位置。
func (s *RecentStore) UpdateSummary(path string, summary RecentSummary) error {
	cleaned, ok := cleanRecentPath(path)
	if !ok {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	state := s.loadLocked()
	updated := false
	for i := range state.Files {
		if sameRecentPath(state.Files[i].Path, cleaned) {
			cp := summary
			state.Files[i].Summary = &cp
			updated = true
			break
		}
	}
	if !updated {
		return nil
	}
	return s.saveLocked(state)
}

// RemoveFile 从最近打开列表中移除指定路径（保留 OutputDirs 不变），返回更新后的列表。
func (s *RecentStore) RemoveFile(path string) ([]RecentFile, error) {
	target, ok := cleanRecentPath(path)
	s.mu.Lock()
	defer s.mu.Unlock()

	state := s.loadLocked()
	if !ok || len(state.Files) == 0 {
		return nonNilRecentFiles(state.Files), nil
	}
	next := make([]RecentFile, 0, len(state.Files))
	removed := false
	for _, existing := range state.Files {
		if sameRecentPath(existing.Path, target) {
			removed = true
			continue
		}
		next = append(next, existing)
	}
	if !removed {
		return nonNilRecentFiles(state.Files), nil
	}
	state.Files = next
	if err := s.saveLocked(state); err != nil {
		return nil, err
	}
	return nonNilRecentFiles(state.Files), nil
}

// ClearFiles 清空最近打开文件列表，同时保留 OutputDirs 供启动清理使用。
func (s *RecentStore) ClearFiles() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	state := s.loadLocked()
	if len(state.Files) == 0 {
		return nil
	}
	state.Files = nil
	return s.saveLocked(state)
}

func cleanRecentPath(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	cleaned := filepath.Clean(trimmed)
	if cleaned == "" || cleaned == "." {
		return "", false
	}
	return cleaned, true
}

func sameRecentPath(a, b string) bool {
	ca := filepath.Clean(strings.TrimSpace(a))
	cb := filepath.Clean(strings.TrimSpace(b))
	if ca == cb {
		return true
	}
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.EqualFold(ca, cb)
	}
	return false
}

func nonNilRecentFiles(items []RecentFile) []RecentFile {
	if len(items) == 0 {
		return []RecentFile{}
	}
	cloned := slices.Clone(items)
	for i := range cloned {
		if cloned[i].Summary != nil {
			cp := *cloned[i].Summary
			cloned[i].Summary = &cp
		}
	}
	return cloned
}

// RecordOutputDir 登记最近使用过的输出根目录，供下次启动扫描清理 .librikit-tmp-* 残留。
func (s *RecentStore) RecordOutputDir(dir string) error {
	cleaned, ok := cleanRecentPath(dir)
	if !ok {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	state := s.loadLocked()
	next := make([]string, 0, maxRecentOutputDirs)
	next = append(next, cleaned)
	for _, existing := range state.OutputDirs {
		if existing == cleaned {
			continue
		}
		next = append(next, existing)
		if len(next) >= maxRecentOutputDirs {
			break
		}
	}
	state.OutputDirs = next
	return s.saveLocked(state)
}

func (s *RecentStore) loadLocked() RecentState {
	path := RecentPath(s.rootDir)
	raw, err := ReadRegularFileBounded(path, maxRecentFileBytes)
	if err != nil {
		return RecentState{}
	}
	var state RecentState
	if err := json.Unmarshal(StripUTF8BOM(raw), &state); err != nil {
		_ = backupCorruptFile(path)
		return RecentState{}
	}
	state.Files = slices.Clip(state.Files)
	state.OutputDirs = slices.Clip(state.OutputDirs)
	return state
}

func (s *RecentStore) saveLocked(state RecentState) error {
	state.Version = RecentSchemaVersion
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return WritePrivateFile(RecentPath(s.rootDir), raw)
}

func backupCorruptFile(path string) error {
	corrupt := path + ".corrupt-" + time.Now().Format("20060102-150405")
	if err := os.Rename(path, corrupt); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
