package storage

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"uuid"
)

const (
	replacementJournalVersion = 1
	maxReplacementJournalSize = 64 * 1024
)

type replacementJournal struct {
	Version int    `json:"version"`
	Stage   string `json:"stage"`
	Target  string `json:"target"`
	Staged  string `json:"staged"`
	Backup  string `json:"backup"`
}

// DirectoryReplacement 在同一文件系统父目录内用 staging 目录原子替换目标目录。
// journal 记录 prepared -> backed_up -> published 三阶段状态，确保崩溃重启后可按磁盘路径事实恢复。
type DirectoryReplacement struct {
	journal replacementJournal
	path    string
}

// NewDirectoryReplacement 校验 staging 与目标目录约束并准备可恢复替换事务。
func NewDirectoryReplacement(staged, target string) (*DirectoryReplacement, error) {
	staged, err := filepath.Abs(filepath.Clean(staged))
	if err != nil {
		return nil, err
	}
	target, err = filepath.Abs(filepath.Clean(target))
	if err != nil {
		return nil, err
	}
	if staged == target || filepath.Dir(staged) != filepath.Dir(target) {
		return nil, errors.New("staging and target must be distinct siblings in the same directory")
	}
	if !strings.HasPrefix(filepath.Base(staged), stagedPrefix(target)) {
		return nil, errors.New("staging directory does not belong to target")
	}
	if exists, err := regularDirExists(staged); err != nil || !exists {
		if err != nil {
			return nil, fmt.Errorf("staging directory invalid: %w", err)
		}
		return nil, errors.New("staging directory does not exist")
	}
	if exists, err := regularDirExists(target); err != nil || !exists {
		if err != nil {
			return nil, fmt.Errorf("target directory invalid: %w", err)
		}
		return nil, errors.New("target directory does not exist")
	}
	journalPath := replacementJournalPath(target)
	if _, statErr := os.Lstat(journalPath); statErr == nil {
		return nil, fmt.Errorf("target has an unrecovered replacement journal: %s", filepath.Base(journalPath))
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return nil, statErr
	}
	return &DirectoryReplacement{
		path: journalPath,
		journal: replacementJournal{
			Version: replacementJournalVersion,
			Stage:   "prepared",
			Target:  target,
			Staged:  staged,
			Backup:  target + ".backup-" + uuid.NewV7().String(),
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
		return err
	}
	t.journal.Stage = "backed_up"
	if err := t.writeJournal(); err != nil {
		return errors.Join(err, RecoverDirectoryReplacement(t.journal.Target))
	}
	if err := RenameWithRetry(t.journal.Staged, t.journal.Target); err != nil {
		return errors.Join(err, RecoverDirectoryReplacement(t.journal.Target))
	}
	_ = SyncDir(filepath.Dir(t.journal.Target))

	// 从此节点开始新目录已经发布，清理失败保留 journal 供下次启动收尾，不再回滚已发布事实。
	t.journal.Stage = "published"
	if err := t.writeJournal(); err != nil {
		return nil
	}
	if err := RemoveAllWithRetry(t.journal.Backup); err != nil {
		return nil
	}
	_ = os.Remove(t.path)
	return nil
}

// RecoverDirectoryReplacement 根据 target / staged / backup 的磁盘实态自动收尾或回滚目录替换事务。
func RecoverDirectoryReplacement(target string) error {
	target, err := filepath.Abs(filepath.Clean(target))
	if err != nil {
		return err
	}
	journalPath := replacementJournalPath(target)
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
	if err := validateReplacementJournal(journal, target); err != nil {
		return err
	}
	targetExists, err := regularDirExists(journal.Target)
	if err != nil {
		return err
	}
	stagedExists, err := regularDirExists(journal.Staged)
	if err != nil {
		return err
	}
	backupExists, err := regularDirExists(journal.Backup)
	if err != nil {
		return err
	}

	switch {
	case targetExists && backupExists && !stagedExists:
		if err := RemoveAllWithRetry(journal.Backup); err != nil {
			return err
		}
	case !targetExists && backupExists:
		if stagedExists {
			if err := RemoveAllWithRetry(journal.Staged); err != nil {
				return err
			}
		}
		if err := RenameWithRetry(journal.Backup, journal.Target); err != nil {
			return err
		}
		_ = SyncDir(filepath.Dir(journal.Target))
	case targetExists && !backupExists:
		if stagedExists {
			if err := RemoveAllWithRetry(journal.Staged); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("unrecoverable replacement state: target=%t staged=%t backup=%t", targetExists, stagedExists, backupExists)
	}
	if err := os.Remove(journalPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// RecoverAllDirectoryReplacements 扫描父目录中的所有替换 journal 并尝试恢复。
func RecoverAllDirectoryReplacements(parentDir string) error {
	entries, err := os.ReadDir(parentDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var errs error
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".replace-journal.json") {
			continue
		}
		base := strings.TrimSuffix(strings.TrimPrefix(name, "."), ".replace-journal.json")
		if base == "" || strings.ContainsAny(base, `/\`) {
			continue
		}
		if err := RecoverDirectoryReplacement(filepath.Join(parentDir, base)); err != nil {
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

func replacementJournalPath(target string) string {
	return filepath.Join(filepath.Dir(target), "."+filepath.Base(target)+".replace-journal.json")
}

func stagedPrefix(target string) string {
	return "." + filepath.Base(target) + ".staged-"
}

func validateReplacementJournal(journal replacementJournal, target string) error {
	if journal.Version != replacementJournalVersion || journal.Target != target || !validReplacementStage(journal.Stage) {
		return errors.New("replacement journal version or target mismatch")
	}
	parent := filepath.Dir(target)
	if !isCanonicalAbsPath(journal.Target) ||
		!isCanonicalAbsPath(journal.Staged) ||
		!isCanonicalAbsPath(journal.Backup) ||
		filepath.Dir(journal.Staged) != parent ||
		filepath.Dir(journal.Backup) != parent ||
		!strings.HasPrefix(filepath.Base(journal.Staged), stagedPrefix(target)) ||
		!validBackupPath(journal.Backup, target) {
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

func regularDirExists(path string) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return false, fmt.Errorf("%w: %s is not a regular directory", os.ErrInvalid, filepath.Base(path))
	}
	return true, nil
}
