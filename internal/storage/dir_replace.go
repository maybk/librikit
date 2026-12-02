package storage

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"uuid"
)

const (
	replacementJournalVersion = 1
	replacementJournalSuffix  = ".replace.json"
	maxReplacementJournalSize = 64 * 1024
)

type replacementJournal struct {
	Version int    `json:"version"`
	Stage   string `json:"stage"`
	Target  string `json:"target"`
	Staged  string `json:"staged"`
	Backup  string `json:"backup"`
}

// DirectoryReplacement 通过独立 journalsDir 中的 WAL 与临界区备份，将受管 staging 目录同卷原子替换至目标目录。
// journal 记录 prepared -> backed_up -> published 三阶段状态，确保崩溃重启后按磁盘事实自愈。
type DirectoryReplacement struct {
	journal     replacementJournal
	journalsDir string
	path        string
}

// NewDirectoryReplacement 校验 staging、target 与 journalsDir 约束并准备可恢复替换事务。
func NewDirectoryReplacement(staged, target, journalsDir string) (*DirectoryReplacement, error) {
	staged, err := filepath.Abs(filepath.Clean(staged))
	if err != nil {
		return nil, err
	}
	target, err = filepath.Abs(filepath.Clean(target))
	if err != nil {
		return nil, err
	}
	journalsDir, err = filepath.Abs(filepath.Clean(journalsDir))
	if err != nil {
		return nil, err
	}

	targetBase := filepath.Base(target)
	if targetBase == "" || targetBase == "." || targetBase == ".." || strings.ContainsAny(targetBase, `/\`) {
		return nil, errors.New("target directory name is invalid")
	}
	if pathsOverlap(staged, target) || pathsOverlap(staged, journalsDir) || pathsOverlap(target, journalsDir) {
		return nil, errors.New("staging, target and journals directory must be disjoint")
	}
	if !strings.HasPrefix(filepath.Base(staged), stagedPrefix(target)) {
		return nil, errors.New("staging directory does not belong to target")
	}
	if exists, err := RegularDirExists(staged); err != nil || !exists {
		if err != nil {
			return nil, fmt.Errorf("staging directory invalid: %w", err)
		}
		return nil, errors.New("staging directory does not exist")
	}
	if exists, err := RegularDirExists(target); err != nil || !exists {
		if err != nil {
			return nil, fmt.Errorf("target directory invalid: %w", err)
		}
		return nil, errors.New("target directory does not exist")
	}
	if err := EnsurePrivateDir(journalsDir); err != nil {
		return nil, fmt.Errorf("prepare journals directory: %w", err)
	}
	if exists, err := RegularDirExists(journalsDir); err != nil || !exists {
		if err != nil {
			return nil, fmt.Errorf("journals directory invalid: %w", err)
		}
		return nil, errors.New("journals directory does not exist")
	}

	journalPath := replacementJournalPath(target, journalsDir)
	if _, statErr := os.Lstat(journalPath); statErr == nil {
		return nil, fmt.Errorf("target has an unrecovered replacement journal: %s", filepath.Base(journalPath))
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return nil, statErr
	}

	return &DirectoryReplacement{
		journalsDir: journalsDir,
		path:        journalPath,
		journal: replacementJournal{
			Version: replacementJournalVersion,
			Stage:   "prepared",
			Target:  target,
			Staged:  staged,
			Backup:  filepath.Join(journalsDir, targetBase+".backup-"+uuid.NewV7().String()),
		},
	}, nil
}

// Commit 执行目录原子替换；切换前失败会尝试回滚，新目录发布后仅尽力清理旧备份与 journal。
func (t *DirectoryReplacement) Commit() error {
	if t == nil {
		return errors.New("nil directory replacement transaction")
	}
	if err := t.writeJournal(); err != nil {
		return err
	}
	if err := RenameWithRetry(t.journal.Target, t.journal.Backup); err != nil {
		_ = os.Remove(t.path)
		_ = SyncDir(t.journalsDir)
		return err
	}
	_ = SyncDir(filepath.Dir(t.journal.Target))
	_ = SyncDir(t.journalsDir)

	t.journal.Stage = "backed_up"
	if err := t.writeJournal(); err != nil {
		return errors.Join(err, RecoverDirectoryReplacement(t.journal.Target, t.journalsDir))
	}
	if err := RenameWithRetry(t.journal.Staged, t.journal.Target); err != nil {
		return errors.Join(err, RecoverDirectoryReplacement(t.journal.Target, t.journalsDir))
	}
	_ = SyncDir(filepath.Dir(t.journal.Target))
	_ = SyncDir(filepath.Dir(t.journal.Staged))

	// 从此节点开始新目录已经发布，清理失败保留 journal 供下次启动收尾，不再回滚已发布事实。
	t.journal.Stage = "published"
	if err := t.writeJournal(); err != nil {
		return nil
	}
	if err := RemoveAllWithRetry(t.journal.Backup); err != nil {
		return nil
	}
	_ = os.Remove(t.path)
	_ = SyncDir(t.journalsDir)
	return nil
}

// RecoverDirectoryReplacement 根据 target / staged / backup 的磁盘实态自动收尾或回滚目录替换事务。
// 恢复阶段仅操作受校验的 target 与 journalsDir 下的 backup/journal，绝不删除 journal.Staged，
// 避免被篡改的 journal 触发越界目录删除（staging 目录由调用方 cleanup 与启动清理 tmp/run-* 负责）。
func RecoverDirectoryReplacement(target, journalsDir string) error {
	target, err := filepath.Abs(filepath.Clean(target))
	if err != nil {
		return err
	}
	journalsDir, err = filepath.Abs(filepath.Clean(journalsDir))
	if err != nil {
		return err
	}
	if exists, err := RegularDirExists(journalsDir); err != nil {
		return err
	} else if !exists {
		return nil
	}

	journalPath := replacementJournalPath(target, journalsDir)
	raw, err := ReadRegularFileBounded(journalPath, maxReplacementJournalSize)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var journal replacementJournal
	if err := json.Unmarshal(StripUTF8BOM(raw), &journal); err != nil {
		return fmt.Errorf("corrupt replacement journal: %w", err)
	}
	if err := validateReplacementJournal(journal, target, journalsDir); err != nil {
		return err
	}
	targetExists, err := RegularDirExists(journal.Target)
	if err != nil {
		return err
	}
	stagedExists, err := RegularDirExists(journal.Staged)
	if err != nil {
		return err
	}
	backupExists, err := RegularDirExists(journal.Backup)
	if err != nil {
		return err
	}

	switch {
	case targetExists && backupExists && !stagedExists:
		if err := RemoveAllWithRetry(journal.Backup); err != nil {
			return err
		}
	case !targetExists && backupExists:
		if err := RenameWithRetry(journal.Backup, journal.Target); err != nil {
			return err
		}
		_ = SyncDir(filepath.Dir(journal.Target))
		_ = SyncDir(journalsDir)
	case targetExists && !backupExists:
		// 停在 prepared 或旧备份已清理完成仅剩 journal，无需修改 target。
	default:
		return fmt.Errorf("unrecoverable replacement state: target=%t staged=%t backup=%t", targetExists, stagedExists, backupExists)
	}
	if err := os.Remove(journalPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	_ = SyncDir(journalsDir)
	return nil
}

// PendingReplacementTargets 列出 journalsDir 中所有待恢复替换事务的目标目录名。
func PendingReplacementTargets(journalsDir string) ([]string, error) {
	journalsDir, err := filepath.Abs(filepath.Clean(journalsDir))
	if err != nil {
		return nil, err
	}
	if exists, err := RegularDirExists(journalsDir); err != nil {
		return nil, err
	} else if !exists {
		return nil, nil
	}
	entries, err := os.ReadDir(journalsDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	targets := make([]string, 0)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, replacementJournalSuffix) || strings.HasPrefix(name, ".") {
			continue
		}
		base := strings.TrimSuffix(name, replacementJournalSuffix)
		if base == "" || base == "." || base == ".." || strings.ContainsAny(base, `/\`) {
			continue
		}
		targets = append(targets, base)
	}
	return targets, nil
}

// RecoverAllDirectoryReplacements 扫描 journalsDir 中的全部替换 journal 并按 expectedTargetParent 校验后恢复。
func RecoverAllDirectoryReplacements(journalsDir, expectedTargetParent string) error {
	expectedTargetParent, err := filepath.Abs(filepath.Clean(expectedTargetParent))
	if err != nil {
		return err
	}
	targets, err := PendingReplacementTargets(journalsDir)
	if err != nil {
		return err
	}
	var errs error
	for _, base := range targets {
		if err := RecoverDirectoryReplacement(filepath.Join(expectedTargetParent, base), journalsDir); err != nil {
			errs = errors.Join(errs, err)
		}
	}
	return errs
}

func (t *DirectoryReplacement) writeJournal() error {
	raw, err := json.Marshal(t.journal)
	if err != nil {
		return err
	}
	return WritePrivateFile(t.path, append(raw, '\n'))
}

func replacementJournalPath(target, journalsDir string) string {
	return filepath.Join(journalsDir, filepath.Base(target)+replacementJournalSuffix)
}

func stagedPrefix(target string) string {
	return "." + filepath.Base(target) + ".staged-"
}

func validateReplacementJournal(journal replacementJournal, target, journalsDir string) error {
	if journal.Version != replacementJournalVersion || journal.Target != target || !validReplacementStage(journal.Stage) {
		return errors.New("replacement journal version or target mismatch")
	}
	if !isCanonicalAbsPath(journal.Target) ||
		!isCanonicalAbsPath(journal.Staged) ||
		!isCanonicalAbsPath(journal.Backup) ||
		filepath.Dir(journal.Backup) != journalsDir ||
		!strings.HasPrefix(filepath.Base(journal.Staged), stagedPrefix(target)) ||
		!validBackupPath(journal.Backup, target) ||
		pathsOverlap(journal.Staged, journal.Target) ||
		pathsOverlap(journal.Target, journalsDir) ||
		pathsOverlap(journal.Staged, journalsDir) {
		return errors.New("replacement journal contains out-of-bounds path")
	}
	return nil
}

func validBackupPath(backup, target string) bool {
	prefix := filepath.Base(target) + ".backup-"
	name := filepath.Base(backup)
	if !strings.HasPrefix(name, prefix) {
		return false
	}
	_, err := uuid.Parse(strings.TrimPrefix(name, prefix))
	return err == nil
}

func validReplacementStage(stage string) bool {
	return stage == "prepared" || stage == "backed_up" || stage == "published"
}

func isCanonicalAbsPath(p string) bool {
	return filepath.IsAbs(p) && filepath.Clean(p) == p
}

func pathsOverlap(a, b string) bool {
	return isSameOrWithinPath(a, b) || isSameOrWithinPath(b, a)
}

func isSameOrWithinPath(child, parent string) bool {
	a := filepath.Clean(child)
	b := filepath.Clean(parent)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		a = strings.ToLower(a)
		b = strings.ToLower(b)
	}
	rel, err := filepath.Rel(b, a)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel))
}
