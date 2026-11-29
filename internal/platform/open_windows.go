//go:build windows

package platform

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func openDirectory(dir string) error {
	return startCommand(explorerPath(), filepath.Clean(dir))
}

func revealPath(target string) error {
	return startCommand(explorerPath(), "/select,"+filepath.Clean(target))
}

func openPath(target string) error {
	return startCommand(explorerPath(), filepath.Clean(target))
}

func explorerPath() string {
	if root := strings.TrimSpace(os.Getenv("SystemRoot")); root != "" && filepath.IsAbs(root) {
		return filepath.Join(filepath.Clean(root), "explorer.exe")
	}
	return "explorer.exe"
}

func startCommand(bin string, args ...string) error {
	cmd := exec.Command(bin, args...) // #nosec G702 -- launches Windows Explorer for a validated local path.
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
