package libricore

import (
	"errors"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestKernelErrorSemantics(t *testing.T) {
	cause := errors.New("boom")
	err := WrapError(CodeTextIODecodeFailed, "decode failed", cause, "charset", "GB18030")

	if !errors.Is(err, &Error{Code: CodeTextIODecodeFailed}) {
		t.Fatalf("expected errors.Is match for %s", CodeTextIODecodeFailed)
	}
	if !errors.Is(err, cause) {
		t.Fatalf("expected wrapped cause to match")
	}
	typed, ok := errors.AsType[*Error](err)
	if !ok || typed.Params["charset"] != "GB18030" {
		t.Fatalf("expected params to preserve charset, got %#v", typed)
	}
	cloned := typed.Clone()
	cloned.Params["charset"] = "UTF-8"
	if typed.Params["charset"] != "GB18030" {
		t.Fatalf("expected Clone to deep-copy Params")
	}
}

func TestDefaultRecipeAndOutlineValidation(t *testing.T) {
	if err := DefaultRecipe().Validate(); err != nil {
		t.Fatalf("DefaultRecipe().Validate() failed: %v", err)
	}

	validOutline := Outline{
		Content: Range{StartLine: 0, EndLine: 5, Start: 0, End: 100},
		Style:   StyleFlat,
		Nodes: []Node{
			{
				ID:          "n0001",
				Kind:        NodeFrontMatter,
				Range:       Range{StartLine: 0, EndLine: 1, Start: 0, End: 20},
				Disposition: DispositionAttachNext,
			},
			{
				ID:          "n0002",
				Kind:        NodeHeading,
				Level:       LevelChapter,
				Range:       Range{StartLine: 2, EndLine: 5, Start: 20, End: 100},
				Disposition: DispositionInclude,
			},
		},
	}
	if err := validOutline.Validate(); err != nil {
		t.Fatalf("validOutline.Validate() failed: %v", err)
	}

	gapped := validOutline
	gapped.Nodes = []Node{validOutline.Nodes[0], validOutline.Nodes[1]}
	gapped.Nodes[1].Range.Start = 21
	if err := gapped.Validate(); err == nil {
		t.Fatal("expected non-contiguous outline to fail Validate")
	}
}

func TestLibricoreDependencyDAGAndIsolation(t *testing.T) {
	// 子包允许引用的 libricore/* 前缀白名单（仅测试外生产源码受控，pipeline 与 libritest 可编排全部子包）。
	allowedCoreImports := map[string]map[string]bool{
		"":                    {},
		"internal/regexguard": {"librikit/libricore": true},
		"textio":              {"librikit/libricore": true},
		"clean":               {"librikit/libricore": true, "librikit/libricore/textio": true, "librikit/libricore/internal/regexguard": true},
		"outline":             {"librikit/libricore": true, "librikit/libricore/textio": true, "librikit/libricore/internal/regexguard": true, "librikit/libricore/outline/builtin": true},
		"outline/builtin":     {"librikit/libricore": true},
		"diagnose":            {"librikit/libricore": true, "librikit/libricore/textio": true, "librikit/libricore/outline": true},
		"filter":              {"librikit/libricore": true, "librikit/libricore/textio": true, "librikit/libricore/internal/regexguard": true},
		"split":               {"librikit/libricore": true, "librikit/libricore/textio": true},
		"merge":               {"librikit/libricore": true, "librikit/libricore/textio": true},
		"codec":               {"librikit/libricore": true, "librikit/libricore/textio": true},
		"codec/txt":           {"librikit/libricore": true, "librikit/libricore/textio": true, "librikit/libricore/codec": true},
		"codec/md":            {"librikit/libricore": true, "librikit/libricore/textio": true, "librikit/libricore/codec": true},
		"naming":              {"librikit/libricore": true},
		"publish":             {"librikit/libricore": true},
		"diff":                {},
	}

	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		relSlash := filepath.ToSlash(path)
		pkgDir := filepath.ToSlash(filepath.Dir(path))
		if pkgDir == "." {
			pkgDir = ""
		}
		isTest := strings.HasSuffix(d.Name(), "_test.go")

		fset := token.NewFileSet()
		file, parseErr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if parseErr != nil {
			t.Fatalf("parse %s: %v", relSlash, parseErr)
		}
		for _, imp := range file.Imports {
			pkg, unquoteErr := strconv.Unquote(imp.Path.Value)
			if unquoteErr != nil {
				t.Fatalf("unquote %s in %s: %v", imp.Path.Value, relSlash, unquoteErr)
			}
			if strings.HasPrefix(pkg, "librikit/internal") || strings.Contains(pkg, "wailsapp/wails") {
				t.Errorf("libricore/%s imports forbidden package %q", relSlash, pkg)
				continue
			}
			if isTest || pkgDir == "pipeline" || pkgDir == "libritest" {
				continue
			}
			if pkgDir == "" && !isStdlib(pkg) {
				t.Errorf("libricore/%s (root contract package) must only import stdlib, got %q", relSlash, pkg)
				continue
			}
			if strings.HasPrefix(pkg, "librikit/libricore") {
				allowed, hasPolicy := allowedCoreImports[pkgDir]
				if !hasPolicy {
					t.Errorf("libricore/%s belongs to unregistered subpackage %q; add DAG policy to arch_test.go", relSlash, pkgDir)
				} else if !allowed[pkg] {
					t.Errorf("libricore/%s imports disallowed kernel package %q", relSlash, pkg)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk libricore: %v", err)
	}
}

func isStdlib(imp string) bool {
	if strings.HasPrefix(imp, "librikit/") {
		return false
	}
	first, _, _ := strings.Cut(imp, "/")
	return !strings.Contains(first, ".")
}
