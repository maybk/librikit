package storage

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxQuarantineSuffixTries = 100

// HardenExistingLayout 在启动期对已存在的数据根目录及五域子目录幂等收紧私有权限，
// 并在 Windows 上标记根目录免内容索引；若 tmp/ 已存在则同步确保 CACHEDIR.TAG 有效。
// 对尚未创建的目录不做任何预建。
func HardenExistingLayout(rootDir string) error {
	cleanedRoot, err := cleanRequiredPath("open", rootDir)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(cleanedRoot); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	var errs []error
	if err := RestrictPrivateDir(cleanedRoot); err != nil {
		errs = append(errs, err)
	} else if err := MarkDataDirNoIndex(cleanedRoot); err != nil {
		errs = append(errs, err)
	}
	for _, dir := range []string{
		ConfigDir(cleanedRoot),
		BooksDir(cleanedRoot),
		StateDir(cleanedRoot),
		TmpDir(cleanedRoot),
		LogsDir(cleanedRoot),
	} {
		if err := ensureExistingPrivateDir(dir); err != nil {
			errs = append(errs, err)
		}
	}
	tmpDir := TmpDir(cleanedRoot)
	if exists, err := RegularDirExists(tmpDir); err == nil && exists {
		if err := EnsureCacheDirTag(tmpDir); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// EnsureManagedDir 在受管数据根目录下逐级创建并加固目录：
// 先确保根目录为受保护且免内容索引的私有常规目录，再逐级确保子目录非符号链接/重解析点且权限收紧，
// 消除 Windows 下先建子目录未继承 Protected DACL / 免索引属性及中间符号链接目录逃逸风险。
func EnsureManagedDir(rootDir, dir string) error {
	cleanedRoot, err := cleanRequiredPath("open", rootDir)
	if err != nil {
		return err
	}
	cleanedDir, err := cleanRequiredPath("open", dir)
	if err != nil {
		return err
	}
	rel, err := relativeSubpath(cleanedRoot, cleanedDir)
	if err != nil {
		return err
	}
	if err := ensurePrivateDir(cleanedRoot, true); err != nil {
		return err
	}
	if err := MarkDataDirNoIndex(cleanedRoot); err != nil {
		return err
	}
	if rel == "." {
		return nil
	}
	cur := cleanedRoot
	for seg := range strings.SplitSeq(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, seg)
		if err := ensurePrivateDir(cur, false); err != nil {
			return err
		}
	}
	return nil
}

// EnsureTmpDir 按需初始化 tmp/ 域或其子目录（如 run-<runId>/scratch、staging），
// 逐级加固受管目录并在 tmp/ 根幂等写入标准 CACHEDIR.TAG 标记。
func EnsureTmpDir(rootDir, dir string) error {
	cleanedRoot, err := cleanRequiredPath("open", rootDir)
	if err != nil {
		return err
	}
	targetDir, err := cleanRequiredPath("open", dir)
	if err != nil {
		return err
	}
	tmpDir := TmpDir(cleanedRoot)
	if _, err := relativeSubpath(tmpDir, targetDir); err != nil {
		return err
	}
	if err := EnsureManagedDir(cleanedRoot, targetDir); err != nil {
		return err
	}
	return EnsureCacheDirTag(tmpDir)
}

// WriteManagedPrivateFile 是向受管数据目录内写入私有文件的标准入口：
// 先逐级加固根目录与父目录，再以私有权限（Unix 0600 / Windows Protected DACL）原子落盘。
func WriteManagedPrivateFile(rootDir, path string, data []byte) error {
	cleanedPath, err := cleanRequiredPath("open", path)
	if err != nil {
		return err
	}
	if err := EnsureManagedDir(rootDir, filepath.Dir(cleanedPath)); err != nil {
		return err
	}
	return WritePrivateFile(cleanedPath, data)
}

// WriteManagedPrivateFileFrom 是向受管数据目录内流式原子写入私有文件的标准入口。
func WriteManagedPrivateFileFrom(rootDir, path string, write func(io.Writer) error) error {
	cleanedPath, err := cleanRequiredPath("open", path)
	if err != nil {
		return err
	}
	if err := EnsureManagedDir(rootDir, filepath.Dir(cleanedPath)); err != nil {
		return err
	}
	return WritePrivateFileFrom(cleanedPath, write)
}

// QuarantineFile 将已存在的损坏或超限常规文件原子重命名为 <path>.<label>-<UTC timestamp> 保留现场，
// 并刷新父目录元数据。若目标不存在返回空路径与 nil；若为符号链接或非常规文件则返回错误。
func QuarantineFile(path, label string, now time.Time) (string, error) {
	cleaned, err := cleanRequiredPath("rename", path)
	if err != nil {
		return "", err
	}
	tag := strings.TrimSpace(label)
	if tag == "" {
		tag = "corrupt"
	}
	if err := ValidateSafeID(tag); err != nil {
		return "", &os.PathError{Op: "rename", Path: path, Err: os.ErrInvalid}
	}

	f, _, err := OpenRegularFileNoFollow(cleaned)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	_ = f.Close()

	if now.IsZero() {
		now = time.Now()
	}
	baseCandidate := fmt.Sprintf("%s.%s-%s", cleaned, tag, now.UTC().Format("20060102T150405Z"))
	backupPath := ""
	for attempt := range maxQuarantineSuffixTries {
		candidate := baseCandidate
		if attempt > 0 {
			candidate = fmt.Sprintf("%s-%d", baseCandidate, attempt)
		}
		if _, statErr := os.Lstat(candidate); errors.Is(statErr, fs.ErrNotExist) {
			backupPath = candidate
			break
		} else if statErr != nil {
			return "", statErr
		}
	}
	if backupPath == "" {
		return "", fmt.Errorf("allocate quarantine backup slot for %s", filepath.Base(cleaned))
	}
	if err := RenameWithRetry(cleaned, backupPath); err != nil {
		return "", err
	}
	if err := SyncDir(filepath.Dir(cleaned)); err != nil {
		return backupPath, err
	}
	return backupPath, nil
}

func ensurePrivateDir(dir string, createParents bool) error {
	if info, err := os.Lstat(dir); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return &os.PathError{Op: "mkdir", Path: dir, Err: os.ErrInvalid}
		}
		return RestrictPrivateDir(dir)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if createParents {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		return RestrictPrivateDir(dir)
	}
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return &os.PathError{Op: "mkdir", Path: dir, Err: os.ErrInvalid}
	}
	return RestrictPrivateDir(dir)
}

func ensureExistingPrivateDir(dir string) error {
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return RestrictPrivateDir(dir)
}

func relativeSubpath(baseDir, targetDir string) (string, error) {
	rel, err := filepath.Rel(baseDir, targetDir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", &os.PathError{Op: "mkdir", Path: targetDir, Err: os.ErrInvalid}
	}
	return rel, nil
}

func cleanRequiredPath(op, path string) (string, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" || strings.ContainsRune(trimmed, 0) {
		return "", &os.PathError{Op: op, Path: path, Err: os.ErrInvalid}
	}
	cleaned := filepath.Clean(trimmed)
	if cleaned == "" || cleaned == "." {
		return "", &os.PathError{Op: op, Path: path, Err: os.ErrInvalid}
	}
	return cleaned, nil
}
