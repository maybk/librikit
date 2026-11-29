package settings

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"librikit/internal/apperr"
	"librikit/internal/storage"
)

const maxSettingsFileBytes = 1 << 20 // 1 MiB

// Store 提供并发安全的设置读写与原子落盘能力。
type Store struct {
	mu            sync.RWMutex
	rootDir       string
	cached        Settings
	revision      uint64
	loaded        bool
	corruptBackup string
}

// NewStore 创建绑定至 rootDir（~/.librikit）的设置存储。
func NewStore(rootDir string) *Store {
	return &Store{
		rootDir: rootDir,
		cached:  Default(),
	}
}

// RootDir 返回数据根目录路径。
func (s *Store) RootDir() string {
	return s.rootDir
}

// Get 加载并返回当前设置；首次读取时若文件损坏则备份后回退默认值并返回告警错误。
func (s *Store) Get() (Settings, error) {
	s.mu.RLock()
	if s.loaded {
		cur := s.cached
		cur.Revision = s.revision
		s.mu.RUnlock()
		return cur, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.loaded {
		cur := s.cached
		cur.Revision = s.revision
		return cur, nil
	}

	cur, backupPath, err := s.loadLocked()
	cur.Revision = 0
	s.cached = cur
	s.loaded = true
	s.corruptBackup = backupPath
	cur.Revision = s.revision
	return cur, err
}

// CorruptBackupPath 返回启动时若检测到 settings.json 损坏而生成的备份路径（无损坏时为空）。
func (s *Store) CorruptBackupPath() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.corruptBackup
}

// Language 返回当前生效的用户语言偏好。
func (s *Store) Language() string {
	cur, _ := s.Get()
	if cur.Language == "" {
		return LanguageSystem
	}
	return cur.Language
}

// Update 合并并校验局部设置补丁，原子持久化后更新内存缓存。
func (s *Store) Update(patch Patch) (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.loaded {
		cur, backupPath, _ := s.loadLocked()
		s.cached = cur
		s.loaded = true
		s.corruptBackup = backupPath
	}

	next, err := s.cached.ApplyPatch(patch)
	if err != nil {
		return Settings{}, err
	}
	next.Revision = 0
	if err := s.persistLocked(next); err != nil {
		return Settings{}, err
	}
	s.revision++
	s.cached = next
	out := next
	out.Revision = s.revision
	return out, nil
}

func (s *Store) loadLocked() (Settings, string, error) {
	path := storage.SettingsPath(s.rootDir)
	raw, err := storage.ReadRegularFileBounded(path, maxSettingsFileBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Default(), "", nil
		}
		return Default(), "", apperr.Wrap(apperr.CodeInternal, "read settings file", err)
	}
	cleaned := storage.StripUTF8BOM(raw)
	if len(cleaned) == 0 {
		return Default(), "", nil
	}

	loaded := Default()
	if err := json.Unmarshal(cleaned, &loaded); err != nil {
		backup := backupCorruptFile(path)
		return Default(), backup, apperr.Wrap(apperr.CodeInvalidConfig, "parse settings file; backed up corrupt file", err)
	}
	loaded = loaded.Normalize()
	if err := loaded.Validate(); err != nil {
		backup := backupCorruptFile(path)
		return Default(), backup, err
	}
	return loaded, "", nil
}

func (s *Store) persistLocked(next Settings) error {
	raw, err := json.Marshal(next, jsontext.WithIndent("  "))
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "marshal settings", err)
	}
	raw = append(raw, '\n')
	if err := storage.WritePrivateFile(storage.SettingsPath(s.rootDir), raw); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "write settings file", err)
	}
	return nil
}

func backupCorruptFile(path string) string {
	stamp := time.Now().Format("20060102-150405")
	backup := fmt.Sprintf("%s.corrupt-%s", path, stamp)
	if err := os.Rename(path, backup); err != nil {
		return ""
	}
	return backup
}
