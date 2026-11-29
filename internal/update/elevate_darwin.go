//go:build darwin

package update

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

var (
	errElevationCancelled = errors.New("administrator authorization cancelled")
	errElevationRequired  = errors.New("administrator privileges required")
)

func runElevatedDarwinShell(ctx context.Context, shellCmd string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	script := "do shell script " + appleScriptString(shellCmd) + " with administrator privileges"
	out, err := exec.CommandContext(ctx, "/usr/bin/osascript", "-e", script).CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		text := strings.TrimSpace(string(out))
		lower := strings.ToLower(text)
		if strings.Contains(lower, "(-128)") ||
			strings.Contains(lower, "canceled") ||
			strings.Contains(lower, "cancelled") ||
			strings.Contains(text, "用户已取消") ||
			strings.Contains(text, "取消") {
			return errElevationCancelled
		}
		return fmt.Errorf("%w: %s (%w)", errElevationRequired, text, err)
	}
	return nil
}

func appleScriptString(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	return "\"" + strings.ReplaceAll(value, "\"", "\\\"") + "\""
}
