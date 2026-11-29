//go:build darwin

package platform

import (
	"context"
	"os/exec"
	"time"
)

func openDirectory(dir string) error {
	return runOpen(dir)
}

func revealPath(target string) error {
	return runOpen("-R", target)
}

func openPath(target string) error {
	return runOpen(target)
}

func runOpen(args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "/usr/bin/open", args...).Run()
}
