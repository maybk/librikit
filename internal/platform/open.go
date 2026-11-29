// Package platform 封装跨平台系统交互能力（打开目录、在文件管理器中定位与使用默认程序打开）。
package platform

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ErrUnsafeOpenTarget 表示目标路径不是允许由默认程序直接打开的普通目录或文本文档（如符号链接、可执行文件或应用包）。
var ErrUnsafeOpenTarget = errors.New("target path is not an allowed document or regular directory")

var allowedOpenFileExts = map[string]struct{}{
	".txt":      {},
	".md":       {},
	".markdown": {},
	".text":     {},
	".log":      {},
	".json":     {},
	".csv":      {},
	".tsv":      {},
	".yaml":     {},
	".yml":      {},
	".xml":      {},
	".rst":      {},
}

var blockedBundleDirExts = map[string]struct{}{
	".app":      {},
	".action":   {},
	".workflow": {},
	".pkg":      {},
	".mpkg":     {},
	".prefpane": {},
	".bundle":   {},
	".xpc":      {},
	".kext":     {},
}

// OpenDirectory 使用系统文件管理器打开指定目录（要求绝对路径且非符号链接目录）。
func OpenDirectory(dir string) error {
	cleaned, err := validateAbsPath(dir)
	if err != nil {
		return err
	}
	info, err := os.Lstat(cleaned)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return errors.New("target path must be a regular directory")
	}
	return openDirectory(cleaned)
}

// RevealPath 在系统文件管理器中定位并高亮目标文件或目录。
func RevealPath(target string) error {
	cleaned, err := validateAbsPath(target)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(cleaned); err != nil {
		return err
	}
	return revealPath(cleaned)
}

// OpenPath 使用系统默认关联程序打开指定本地路径（仅允许常规目录与受允许的非可执行文本文档，拒绝符号链接）。
func OpenPath(target string) error {
	cleaned, err := validateAbsPath(target)
	if err != nil {
		return err
	}
	info, err := os.Lstat(cleaned)
	if err != nil {
		return err
	}
	if err := validateSafeOpenTarget(cleaned, info); err != nil {
		return err
	}
	return openPath(cleaned)
}

func validateSafeOpenTarget(cleaned string, info os.FileInfo) error {
	mode := info.Mode()
	if mode&os.ModeSymlink != 0 {
		return ErrUnsafeOpenTarget
	}
	ext := strings.ToLower(filepath.Ext(cleaned))
	if info.IsDir() {
		if _, blocked := blockedBundleDirExts[ext]; blocked {
			return ErrUnsafeOpenTarget
		}
		return nil
	}
	if !mode.IsRegular() {
		return ErrUnsafeOpenTarget
	}
	if runtime.GOOS != "windows" && mode&0o111 != 0 {
		return ErrUnsafeOpenTarget
	}
	if _, ok := allowedOpenFileExts[ext]; !ok {
		return ErrUnsafeOpenTarget
	}
	return nil
}

func validateAbsPath(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsRune(trimmed, '\x00') {
		return "", errors.New("path must not be empty")
	}
	cleaned := filepath.Clean(trimmed)
	if cleaned == "." || !filepath.IsAbs(cleaned) {
		return "", errors.New("path must be absolute")
	}
	return cleaned, nil
}
