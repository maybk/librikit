package service

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"librikit/internal/storage"
	"librikit/libricore/pipeline"
)

const legacyNoIndexMarkerName = ".metadata_never_index"

// Bootstrap 按安全顺序初始化五域目录、清理旧标记、恢复未决书库替换事务、立即清扫孤儿快照与历史临时沙箱，并启动任务调度循环。
func (s *Service) Bootstrap(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return
	}
	for _, dir := range []string{
		s.rootDir,
		storage.ConfigDir(s.rootDir),
		storage.PresetsDir(s.rootDir),
		storage.BooksDir(s.rootDir),
		storage.StateDir(s.rootDir),
		storage.TasksDir(s.rootDir),
		storage.TaskItemsDir(s.rootDir),
		storage.SnapshotsDir(s.rootDir),
		storage.JournalsDir(s.rootDir),
		storage.TmpDir(s.rootDir),
		s.runTmpDir,
		storage.RunScratchDir(s.rootDir, s.runID),
		storage.RunStagingDir(s.rootDir, s.runID),
		storage.LogsDir(s.rootDir),
	} {
		if ctx.Err() != nil {
			return
		}
		if strings.TrimSpace(dir) == "" {
			continue
		}
		if err := storage.EnsurePrivateDir(dir); err != nil {
			s.logger.Warn("prepare data directory failed", "component", "service", "error", err)
		}
		if err := storage.MarkDataDirNoIndex(dir); err != nil {
			s.logger.Warn("mark data directory no-index failed", "component", "service", "error", err)
		}
	}
	if strings.TrimSpace(s.rootDir) != "" {
		if err := storage.EnsureCacheDirTag(storage.TmpDir(s.rootDir)); err != nil {
			s.logger.Warn("ensure tmp CACHEDIR.TAG failed", "component", "service", "error", err)
		}
	}
	s.cleanupLegacyNoIndexMarkers(ctx)
	if err := s.libraryMgr.BootstrapRecover(ctx); err != nil {
		s.logger.Warn("recover managed library failed", "component", "service", "error", err)
	}
	s.cleanupOrphanSnapshots(ctx)
	s.cleanupStaleRunDirs(ctx)
	s.cleanupStaleOutputTemps(ctx)
	if ctx.Err() != nil {
		return
	}
	s.taskMgr.Start()
}

// Shutdown 关闭全部计算缓存并有序停止后台任务 worker；仅在所有 worker 确认安全退出后清理当前进程临时沙箱。
func (s *Service) Shutdown(ctx context.Context) error {
	s.sessionMgr.CloseAll()
	if err := s.taskMgr.Shutdown(ctx); err != nil {
		return err
	}
	if strings.TrimSpace(s.runTmpDir) != "" {
		_ = storage.RemoveAllWithRetry(s.runTmpDir)
	}
	return nil
}

func (s *Service) trackInFlightSnapshot(snapshotDir string) func() {
	cleaned := filepath.Clean(strings.TrimSpace(snapshotDir))
	if cleaned == "" || cleaned == "." {
		return func() {}
	}
	s.inFlightMu.Lock()
	s.inFlightSnapshots[cleaned]++
	s.inFlightMu.Unlock()

	return sync.OnceFunc(func() {
		s.inFlightMu.Lock()
		if n := s.inFlightSnapshots[cleaned]; n <= 1 {
			delete(s.inFlightSnapshots, cleaned)
		} else {
			s.inFlightSnapshots[cleaned] = n - 1
		}
		s.inFlightMu.Unlock()
	})
}

func (s *Service) inFlightSnapshotSet() map[string]struct{} {
	s.inFlightMu.Lock()
	defer s.inFlightMu.Unlock()
	if len(s.inFlightSnapshots) == 0 {
		return nil
	}
	out := make(map[string]struct{}, len(s.inFlightSnapshots))
	for dir := range s.inFlightSnapshots {
		out[dir] = struct{}{}
	}
	return out
}

func (s *Service) cleanupLegacyNoIndexMarkers(ctx context.Context) {
	for _, dir := range []string{
		s.rootDir,
		storage.BooksDir(s.rootDir),
		storage.StateDir(s.rootDir),
		storage.LogsDir(s.rootDir),
	} {
		if ctx.Err() != nil {
			return
		}
		if strings.TrimSpace(dir) == "" {
			continue
		}
		marker := filepath.Join(dir, legacyNoIndexMarkerName)
		info, err := os.Lstat(marker)
		if err != nil {
			continue
		}
		if info.Mode()&os.ModeSymlink == 0 && info.Mode().IsRegular() {
			_ = os.Remove(marker)
		}
	}
}

func (s *Service) cleanupOrphanSnapshots(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	if s.taskMgr.LoadError() != nil || s.taskMgr.CorruptBackupPath() != "" {
		return
	}
	snapshotsDir := storage.SnapshotsDir(s.rootDir)
	if ok, err := storage.RegularDirExists(snapshotsDir); err != nil || !ok {
		return
	}
	entries, err := os.ReadDir(snapshotsDir)
	if err != nil {
		return
	}
	active := s.taskMgr.ActiveBookSnapshotDirs()
	inFlight := s.inFlightSnapshotSet()
	for _, entry := range entries {
		if ctx.Err() != nil {
			return
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		target := filepath.Clean(filepath.Join(snapshotsDir, name))
		if _, inUse := active[target]; inUse {
			continue
		}
		if _, creating := inFlight[target]; creating {
			continue
		}
		_ = storage.RemoveAllWithRetry(target)
	}
}

func (s *Service) cleanupStaleRunDirs(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	tmpDir := storage.TmpDir(s.rootDir)
	if ok, err := storage.RegularDirExists(tmpDir); err != nil || !ok {
		return
	}
	entries, err := os.ReadDir(tmpDir)
	if err != nil {
		return
	}
	currentRunName := storage.RunTmpDirName(s.runID)
	for _, entry := range entries {
		if ctx.Err() != nil {
			return
		}
		name := entry.Name()
		if name == currentRunName || name == storage.CacheDirTagFileName {
			continue
		}
		_ = storage.RemoveAllWithRetry(filepath.Join(tmpDir, name))
	}
}

func (s *Service) cleanupStaleOutputTemps(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	for _, dir := range s.outputDirs.List() {
		if ctx.Err() != nil {
			return
		}
		if removed := pipeline.CleanupStaleOutputs(dir); removed > 0 {
			s.logger.Info("cleaned stale publish temp directories", "component", "service", "count", removed)
		}
	}
}
