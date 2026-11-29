//go:build linux

package platform

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const fileManagerDBusTimeout = 2 * time.Second

func openDirectory(dir string) error {
	return startXDGOpen(dir)
}

// revealPath 优先通过 Freedesktop FileManager1.ShowItems 在文件管理器中高亮选中目标；
// 当前桌面环境不支持或未运行会话总线时，优雅回退为 xdg-open 打开所在目录。
func revealPath(target string) error {
	if err := revealViaFileManager1(target); err == nil {
		return nil
	}
	info, err := os.Lstat(target)
	if err == nil && !info.IsDir() {
		return startXDGOpen(filepath.Dir(target))
	}
	return startXDGOpen(target)
}

func openPath(target string) error {
	return startXDGOpen(target)
}

func revealViaFileManager1(target string) error {
	uri := toFileURI(target)
	if gdbus, ok := resolveTrustedBinary("/usr/bin/gdbus", "/bin/gdbus"); ok {
		ctx, cancel := context.WithTimeout(context.Background(), fileManagerDBusTimeout)
		defer cancel()
		return exec.CommandContext(
			ctx,
			gdbus,
			"call",
			"--session",
			"--dest", "org.freedesktop.FileManager1",
			"--object-path", "/org/freedesktop/FileManager1",
			"--method", "org.freedesktop.FileManager1.ShowItems",
			"['"+uri+"']",
			"",
		).Run()
	}
	if dbusSend, ok := resolveTrustedBinary("/usr/bin/dbus-send", "/bin/dbus-send"); ok {
		ctx, cancel := context.WithTimeout(context.Background(), fileManagerDBusTimeout)
		defer cancel()
		return exec.CommandContext(
			ctx,
			dbusSend,
			"--session",
			"--dest=org.freedesktop.FileManager1",
			"--type=method_call",
			"--print-reply",
			"/org/freedesktop/FileManager1",
			"org.freedesktop.FileManager1.ShowItems",
			"array:string:"+uri,
			"string:",
		).Run()
	}
	return errors.New("no D-Bus CLI available for FileManager1.ShowItems")
}

func resolveTrustedBinary(candidates ...string) (string, bool) {
	for _, candidate := range candidates {
		cleaned := filepath.Clean(candidate)
		if !filepath.IsAbs(cleaned) {
			continue
		}
		info, err := os.Stat(cleaned)
		if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
			continue
		}
		return cleaned, true
	}
	return "", false
}

func startXDGOpen(target string) error {
	cmd := exec.Command("xdg-open", target)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
