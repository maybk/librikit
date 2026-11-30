package storage

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	outputDirsSchemaVersion = 1
	maxTrackedOutputDirs    = 20
	maxOutputDirsBytes      = 64 * 1024
)

type outputDirsState struct {
	Version    int      `json:"version"`
	OutputDirs []string `json:"outputDirs,omitempty"`
}

// OutputDirsStore 线程安全地记录近期导出根目录，供下次启动扫描清理崩溃残留临时目录。
type OutputDirsStore struct {
	mu      sync.Mutex
	rootDir string
}

// NewOutputDirsStore 创建导出目录追踪存储。
func NewOutputDirsStore(rootDir string) *OutputDirsStore {
	return &OutputDirsStore{rootDir: rootDir}
}

// List 返回近期记录的导出根目录副本。
func (s *OutputDirsStore) List() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.loadLocked().OutputDirs)
}

// Record 置顶记录一个导出根目录（去重并保留最近 20 个）。
func (s *OutputDirsStore) Record(dir string) error {
	cleaned := filepath.Clean(strings.TrimSpace(dir))
	if cleaned == "" || cleaned == "." {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	state := s.loadLocked()
	next := make([]string, 0, maxTrackedOutputDirs)
	next = append(next, cleaned)
	for _, existing := range state.OutputDirs {
		if existing == cleaned {
			continue
		}
		next = append(next, existing)
		if len(next) >= maxTrackedOutputDirs {
			break
		}
	}
	state.Version = outputDirsSchemaVersion
	state.OutputDirs = next
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return WritePrivateFile(OutputDirsPath(s.rootDir), append(raw, '\n'))
}

func (s *OutputDirsStore) loadLocked() outputDirsState {
	path := OutputDirsPath(s.rootDir)
	raw, err := ReadRegularFileBounded(path, maxOutputDirsBytes)
	if err != nil {
		return outputDirsState{}
	}
	var state outputDirsState
	if err := json.Unmarshal(StripUTF8BOM(raw), &state); err != nil {
		_ = backupCorruptFile(path)
		return outputDirsState{}
	}
	state.OutputDirs = slices.Clip(state.OutputDirs)
	return state
}

func backupCorruptFile(path string) error {
	backup := path + ".corrupt-" + time.Now().Format("20060102-150405")
	return os.Rename(path, backup)
}
