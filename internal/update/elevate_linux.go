//go:build linux

package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

var (
	errElevationCancelled = errors.New("administrator authorization cancelled")
	errElevationRequired  = errors.New("administrator privileges required")
)

func resolveTrustedSystemBinary(candidates ...string) (string, bool) {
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

func runElevatedLinux(ctx context.Context, bin string, args ...string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if pkexec, ok := resolveTrustedSystemBinary("/usr/bin/pkexec", "/bin/pkexec"); ok {
		pkArgs := append([]string{bin}, args...)
		out, runErr := exec.CommandContext(ctx, pkexec, pkArgs...).CombinedOutput()
		if runErr == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		text := strings.TrimSpace(string(out))
		lower := strings.ToLower(text)
		exit, isExitErr := errors.AsType[*exec.ExitError](runErr)
		if (isExitErr && exit.ExitCode() == 126) ||
			strings.Contains(lower, "dismissed") ||
			strings.Contains(lower, "cancel") {
			return errElevationCancelled
		}
		noAgent := (isExitErr && exit.ExitCode() == 127) || strings.Contains(lower, "agent")
		if !noAgent {
			return fmt.Errorf("%w: %s (%w)", errElevationRequired, text, runErr)
		}
	}
	if sudo, ok := resolveTrustedSystemBinary("/usr/bin/sudo", "/bin/sudo"); ok {
		sudoArgs := append([]string{"-n", bin}, args...)
		out, runErr := exec.CommandContext(ctx, sudo, sudoArgs...).CombinedOutput()
		if runErr == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: %s (%w)", errElevationRequired, strings.TrimSpace(string(out)), runErr)
	}
	return fmt.Errorf("%w: Linux authorization requires pkexec (PolicyKit) or passwordless sudo", errElevationRequired)
}
