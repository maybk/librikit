// Package storage 负责统一管理 LibriKit 本地数据目录布局、日志文件读取与原子文件写入。
package storage

import (
	"fmt"
	"os"
	"path/filepath"
)

const defaultDirName = ".librikit"

// DefaultRoot 返回默认的数据根目录（~/.librikit）。
func DefaultRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home directory: %w", err)
	}
	return filepath.Join(home, defaultDirName), nil
}

// SettingsPath 返回应用通用设置文件路径。
func SettingsPath(rootDir string) string {
	return filepath.Join(rootDir, "settings.json")
}

// BooksDir 返回受管书库根目录路径。
func BooksDir(rootDir string) string {
	return filepath.Join(rootDir, "books")
}

// StateDir 返回内部运行状态目录路径。
func StateDir(rootDir string) string {
	return filepath.Join(rootDir, "state")
}

// OutputDirsPath 返回近期导出根目录索引文件路径（供启动清理临时残留）。
func OutputDirsPath(rootDir string) string {
	return filepath.Join(StateDir(rootDir), "output-dirs.json")
}

// TasksPath 返回任务历史与排队状态文件路径。
func TasksPath(rootDir string) string {
	return filepath.Join(rootDir, "tasks.json")
}

// PresetsDir 返回用户预设存储根目录路径。
func PresetsDir(rootDir string) string {
	return filepath.Join(rootDir, "presets")
}

// CacheDir 返回临时转码与会话缓存目录路径。
func CacheDir(rootDir string) string {
	return filepath.Join(rootDir, "cache")
}

// LogsDir 返回运行日志目录路径。
func LogsDir(rootDir string) string {
	return filepath.Join(rootDir, "logs")
}

// LogPath 返回主运行日志文件路径。
func LogPath(rootDir string) string {
	return filepath.Join(LogsDir(rootDir), "librikit.log")
}
