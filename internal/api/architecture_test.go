package api

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestBackendArchitectureBoundaries(t *testing.T) {
	repoRoot := filepath.Clean(filepath.Join("..", ".."))

	t.Run("libricore stays decoupled from internal packages and Wails", func(t *testing.T) {
		coreDir := filepath.Join(repoRoot, "libricore")
		err := filepath.WalkDir(coreDir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") {
				return nil
			}
			for _, imp := range parseFileImports(t, path) {
				if strings.HasPrefix(imp, "librikit/internal") || strings.Contains(imp, "wailsapp/wails") {
					rel, _ := filepath.Rel(repoRoot, path)
					t.Errorf("%s imports forbidden package %q", rel, imp)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk libricore: %v", err)
		}
	})

	t.Run("only internal/api and internal/app may import Wails", func(t *testing.T) {
		internalDir := filepath.Join(repoRoot, "internal")
		err := filepath.WalkDir(internalDir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") {
				return nil
			}
			rel, _ := filepath.Rel(internalDir, path)
			topPkg, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
			if topPkg == "api" || topPkg == "app" {
				return nil
			}
			for _, imp := range parseFileImports(t, path) {
				if strings.Contains(imp, "wailsapp/wails") {
					t.Errorf("internal/%s imports forbidden Wails package %q", filepath.ToSlash(rel), imp)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk internal: %v", err)
		}
	})

	t.Run("internal/api remains a thin adapter restricted to allowed orchestration imports", func(t *testing.T) {
		entries, err := filepath.Glob("*.go")
		if err != nil {
			t.Fatalf("glob internal/api: %v", err)
		}
		allowed := map[string]bool{
			"context":                    true,
			"librikit/libricore":         true,
			"librikit/libricore/clean":   true,
			"librikit/libricore/merge":   true,
			"librikit/internal/apperr":   true,
			"librikit/internal/i18n":     true,
			"librikit/internal/library":  true,
			"librikit/internal/preset":   true,
			"librikit/internal/service":  true,
			"librikit/internal/session":  true,
			"librikit/internal/settings": true,
			"librikit/internal/storage":  true,
			"librikit/internal/task":     true,
			"librikit/internal/update":   true,
		}
		for _, file := range entries {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			for _, imp := range parseFileImports(t, file) {
				if !allowed[imp] {
					t.Errorf("internal/api/%s imports disallowed package %q (keep internal/api as a thin parameter-forwarding adapter)", file, imp)
				}
			}
		}
	})

	t.Run("lower-level infrastructure and domain packages never import internal/i18n", func(t *testing.T) {
		infraPackages := []string{"logging", "storage", "redact", "platform", "settings", "update", "apperr", "library", "preset", "session", "task"}
		for _, subDir := range infraPackages {
			dir := filepath.Join(repoRoot, "internal", subDir)
			err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
					return nil
				}
				for _, imp := range parseFileImports(t, path) {
					if imp == "librikit/internal/i18n" || strings.HasPrefix(imp, "librikit/internal/i18n/") {
						rel, _ := filepath.Rel(repoRoot, path)
						t.Errorf("%s imports forbidden outbound i18n package %q", rel, imp)
					}
				}
				return nil
			})
			if err != nil {
				t.Fatalf("walk internal/%s: %v", subDir, err)
			}
		}
	})

	t.Run("internal/redact stays zero-dependency from librikit and Wails", func(t *testing.T) {
		redactDir := filepath.Join(repoRoot, "internal", "redact")
		err := filepath.WalkDir(redactDir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") {
				return nil
			}
			for _, imp := range parseFileImports(t, path) {
				if strings.HasPrefix(imp, "librikit/") || strings.Contains(imp, "wailsapp/wails") {
					rel, _ := filepath.Rel(repoRoot, path)
					t.Errorf("%s imports forbidden package %q", rel, imp)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk internal/redact: %v", err)
		}
	})

	t.Run("internal/storage only depends on stdlib, golang.org/x/sys, and internal/redact", func(t *testing.T) {
		storageDir := filepath.Join(repoRoot, "internal", "storage")
		err := filepath.WalkDir(storageDir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") {
				return nil
			}
			for _, imp := range parseFileImports(t, path) {
				if isStdlibImport(imp) ||
					imp == "librikit/internal/redact" ||
					imp == "golang.org/x/sys" ||
					strings.HasPrefix(imp, "golang.org/x/sys/") {
					continue
				}
				rel, _ := filepath.Rel(repoRoot, path)
				t.Errorf("%s imports forbidden package %q", rel, imp)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk internal/storage: %v", err)
		}
	})

	t.Run("internal/logging only depends on stdlib and internal/redact", func(t *testing.T) {
		loggingDir := filepath.Join(repoRoot, "internal", "logging")
		err := filepath.WalkDir(loggingDir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") {
				return nil
			}
			for _, imp := range parseFileImports(t, path) {
				if strings.Contains(imp, "wailsapp/wails") ||
					(strings.HasPrefix(imp, "librikit/") && imp != "librikit/internal/redact") {
					rel, _ := filepath.Rel(repoRoot, path)
					t.Errorf("%s imports forbidden package %q", rel, imp)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk internal/logging: %v", err)
		}
	})

	t.Run("internal/settings only depends on stdlib, internal/storage, and internal/apperr", func(t *testing.T) {
		settingsDir := filepath.Join(repoRoot, "internal", "settings")
		err := filepath.WalkDir(settingsDir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") {
				return nil
			}
			for _, imp := range parseFileImports(t, path) {
				if isStdlibImport(imp) ||
					imp == "librikit/internal/storage" ||
					imp == "librikit/internal/apperr" {
					continue
				}
				rel, _ := filepath.Rel(repoRoot, path)
				t.Errorf("%s imports forbidden package %q", rel, imp)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk internal/settings: %v", err)
		}
	})

	t.Run("internal/platform only depends on stdlib and golang.org/x/sys", func(t *testing.T) {
		platformDir := filepath.Join(repoRoot, "internal", "platform")
		err := filepath.WalkDir(platformDir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") {
				return nil
			}
			for _, imp := range parseFileImports(t, path) {
				if isStdlibImport(imp) ||
					imp == "golang.org/x/sys" ||
					strings.HasPrefix(imp, "golang.org/x/sys/") {
					continue
				}
				rel, _ := filepath.Rel(repoRoot, path)
				t.Errorf("%s imports forbidden package %q", rel, imp)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk internal/platform: %v", err)
		}
	})

	t.Run("internal/update stays decoupled from service, api, libricore, and Wails", func(t *testing.T) {
		updateDir := filepath.Join(repoRoot, "internal", "update")
		err := filepath.WalkDir(updateDir, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || !strings.HasSuffix(d.Name(), ".go") || strings.HasSuffix(d.Name(), "_test.go") {
				return nil
			}
			for _, imp := range parseFileImports(t, path) {
				if strings.Contains(imp, "wailsapp/wails") ||
					strings.HasPrefix(imp, "librikit/libricore") ||
					(strings.HasPrefix(imp, "librikit/internal/") &&
						imp != "librikit/internal/apperr" &&
						imp != "librikit/internal/update") {
					rel, _ := filepath.Rel(repoRoot, path)
					t.Errorf("%s imports forbidden package %q", rel, imp)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk internal/update: %v", err)
		}
	})
}

func isStdlibImport(imp string) bool {
	if strings.HasPrefix(imp, "librikit/") {
		return false
	}
	first, _, _ := strings.Cut(imp, "/")
	return !strings.Contains(first, ".")
}

func parseFileImports(t *testing.T, path string) []string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
	if err != nil {
		t.Fatalf("parse imports of %s: %v", path, err)
	}
	out := make([]string, 0, len(f.Imports))
	for _, spec := range f.Imports {
		val, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatalf("unquote import in %s: %v", path, err)
		}
		out = append(out, val)
	}
	return out
}
