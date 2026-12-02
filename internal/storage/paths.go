// Package storage 负责统一管理 LibriKit 本地数据目录布局、日志文件读取与原子文件写入。
package storage

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	defaultDirName = ".librikit"
	maxSafeIDLen   = 128
)

// DefaultRoot 返回默认的数据根目录（~/.librikit）。
func DefaultRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home directory: %w", err)
	}
	return filepath.Join(home, defaultDirName), nil
}

// ValidateSafeID 校验受管路径段标识符（如 runId、taskId），仅允许非空 [A-Za-z0-9_-] 字符，
// 从根源阻止路径穿越、绝对路径注入与隐藏点文件伪造。
func ValidateSafeID(id string) error {
	if id == "" || len(id) > maxSafeIDLen {
		return fmt.Errorf("%w: invalid storage identifier length", os.ErrInvalid)
	}
	for i := range len(id) {
		c := id[i]
		isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		if !isLetter && !isDigit && c != '-' && c != '_' {
			return fmt.Errorf("%w: invalid character in storage identifier", os.ErrInvalid)
		}
	}
	return nil
}

// ConfigDir 返回用户配置域目录路径（~/.librikit/config）。
func ConfigDir(rootDir string) string {
	return filepath.Join(rootDir, "config")
}

// SettingsPath 返回应用通用设置文件路径（~/.librikit/config/settings.json）。
func SettingsPath(rootDir string) string {
	return filepath.Join(ConfigDir(rootDir), "settings.json")
}

// PresetsDir 返回用户预设存储根目录路径（~/.librikit/config/presets）。
func PresetsDir(rootDir string) string {
	return filepath.Join(ConfigDir(rootDir), "presets")
}

// BooksDir 返回受管书库根目录路径（~/.librikit/books）。
func BooksDir(rootDir string) string {
	return filepath.Join(rootDir, "books")
}

// StateDir 返回内部运行状态目录路径（~/.librikit/state）。
func StateDir(rootDir string) string {
	return filepath.Join(rootDir, "state")
}

// TasksDir 返回任务状态根目录路径（~/.librikit/state/tasks）。
func TasksDir(rootDir string) string {
	return filepath.Join(StateDir(rootDir), "tasks")
}

// TasksIndexPath 返回轻量任务目录索引文件路径（~/.librikit/state/tasks/index.json）。
func TasksIndexPath(rootDir string) string {
	return filepath.Join(TasksDir(rootDir), "index.json")
}

// TaskItemsDir 返回单任务详情目录路径（~/.librikit/state/tasks/items）。
func TaskItemsDir(rootDir string) string {
	return filepath.Join(TasksDir(rootDir), "items")
}

// TaskItemPath 校验 taskID 并返回单任务详情文件路径（~/.librikit/state/tasks/items/<taskId>.json）。
func TaskItemPath(rootDir, taskID string) (string, error) {
	if err := ValidateSafeID(taskID); err != nil {
		return "", err
	}
	return filepath.Join(TaskItemsDir(rootDir), taskID+".json"), nil
}

// SnapshotsDir 返回活跃导出任务冻结快照根目录路径（~/.librikit/state/snapshots）。
func SnapshotsDir(rootDir string) string {
	return filepath.Join(StateDir(rootDir), "snapshots")
}

// JournalsDir 返回书库原子替换 WAL 与临界区旧书备份目录路径（~/.librikit/state/journals）。
func JournalsDir(rootDir string) string {
	return filepath.Join(StateDir(rootDir), "journals")
}

// OutputDirsPath 返回近期导出根目录索引文件路径（~/.librikit/state/output-dirs.json）。
func OutputDirsPath(rootDir string) string {
	return filepath.Join(StateDir(rootDir), "output-dirs.json")
}

// TmpDir 返回进程级临时工作区根目录路径（~/.librikit/tmp）。
func TmpDir(rootDir string) string {
	return filepath.Join(rootDir, "tmp")
}

// RunTmpDirName 返回单次进程生命周期沙箱目录名（run-<runId>）。
func RunTmpDirName(runID string) string {
	return "run-" + runID
}

// RunTmpDir 返回单次进程生命周期沙箱根目录路径（~/.librikit/tmp/run-<runId>）。
func RunTmpDir(rootDir, runID string) string {
	return filepath.Join(TmpDir(rootDir), RunTmpDirName(runID))
}

// RunScratchDir 返回当前进程的内核瞬态文件目录路径（~/.librikit/tmp/run-<runId>/scratch）。
func RunScratchDir(rootDir, runID string) string {
	return filepath.Join(RunTmpDir(rootDir, runID), "scratch")
}

// RunStagingDir 返回当前进程的书库构造暂存目录路径（~/.librikit/tmp/run-<runId>/staging）。
func RunStagingDir(rootDir, runID string) string {
	return filepath.Join(RunTmpDir(rootDir, runID), "staging")
}

// LogsDir 返回运行日志目录路径（~/.librikit/logs）。
func LogsDir(rootDir string) string {
	return filepath.Join(rootDir, "logs")
}

// LogPath 返回主运行日志文件路径（~/.librikit/logs/librikit.log）。
func LogPath(rootDir string) string {
	return filepath.Join(LogsDir(rootDir), "librikit.log")
}
