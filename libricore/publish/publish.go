// Package publish 负责在 os.Root 沙箱内通过临时目录写入、Sync 与原子改名发布输出文件，永不覆盖输入源文件。
package publish

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"uuid"

	"librikit/libricore"
)

const tempDirPrefix = ".librikit-tmp-"

// ArtifactSpec 描述单个待写入和发布的目标文件。
type ArtifactSpec struct {
	Subdir       string // 可选单层相对子目录名（如按卷分组目录，严禁含路径分隔符）
	FileName     string // 纯文件名（不含路径分隔符）
	SegmentIndex int    // 对应输出段序号（0 表示目录文件或独立前言等附属产物）
	Write        func(ctx context.Context, w io.Writer) error
	// WriteAfter 依赖前序文件的最终路径，在前序发布后暂存与提交。
	WriteAfter func(ctx context.Context, w io.Writer, published []PublishedFile) error
}

// Request 定义一次原子发布的全部参数。
type Request struct {
	OutputRoot   string
	Subdir       string // 可选单层子目录名（如书名），为空则直接发布到 OutputRoot
	InputPaths   []string
	Conflict     string // rename | overwrite
	Artifacts    []ArtifactSpec
	OnProgress   func(done, total int)
	BeforeCommit func() error // 普通文件暂存结束后再次校验输入
}

// PublishedFile 描述单个已成功原子发布到目标位置的产物。
type PublishedFile struct {
	Path         string `json:"path"`
	FileName     string `json:"fileName"`
	Size         int64  `json:"size"`
	SegmentIndex int    `json:"segmentIndex"`
}

// Result 汇总一次发布事务的结果。
type Result struct {
	OutputDir string          `json:"outputDir"`
	Files     []PublishedFile `json:"files"`
	TotalSize int64           `json:"totalSize"`
}

type faultHooks struct {
	afterWrite   func(index int, fileName string) error
	beforeRename func(index int, fileName string) error
	linkFile     func(root *os.Root, oldName, newName string) error
}

// Execute 在 os.Root 沙箱中执行两阶段原子发布：先暂存普通文件，再按冲突策略逐个提交。
func Execute(ctx context.Context, req Request) (Result, error) {
	return executeWithHooks(ctx, req, faultHooks{})
}

func executeWithHooks(ctx context.Context, req Request, hooks faultHooks) (Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(req.OutputRoot) == "" {
		return Result{}, libricore.NewError(libricore.CodeOutputUnsafeName, "output root directory is empty")
	}
	if len(req.Artifacts) == 0 {
		return Result{}, libricore.NewError(libricore.CodePlanNoChapters, "no artifacts to publish")
	}
	conflict := req.Conflict
	if conflict == "" {
		conflict = libricore.ConflictRename
	}
	if conflict != libricore.ConflictRename && conflict != libricore.ConflictOverwrite {
		return Result{}, libricore.NewError(libricore.CodeRecipeInvalid, "invalid conflict policy", "conflict", conflict)
	}

	if req.Subdir != "" {
		if err := validateSingleSegmentName(req.Subdir); err != nil {
			return Result{}, err
		}
	}
	for _, a := range req.Artifacts {
		if a.Subdir != "" {
			if err := validateSingleSegmentName(a.Subdir); err != nil {
				return Result{}, err
			}
		}
		if err := validateSingleSegmentName(a.FileName); err != nil {
			return Result{}, err
		}
		if (a.Write == nil) == (a.WriteAfter == nil) {
			return Result{}, libricore.NewError(libricore.CodeOutputUnsafeName, "artifact must have one writer", "name", a.FileName)
		}
	}

	if err := os.MkdirAll(req.OutputRoot, 0o755); err != nil {
		return Result{}, classifyWriteError("create output root failed", err)
	}
	root, err := os.OpenRoot(req.OutputRoot)
	if err != nil {
		return Result{}, classifyWriteError("open output root sandbox failed", err)
	}
	defer func() { _ = root.Close() }()

	targetRoot := root
	finalDir := filepath.Clean(req.OutputRoot)
	if req.Subdir != "" {
		if err := root.MkdirAll(req.Subdir, 0o755); err != nil {
			return Result{}, classifyWriteError("create output subdir failed", err)
		}
		subRoot, err := root.OpenRoot(req.Subdir)
		if err != nil {
			return Result{}, classifyWriteError("open output subdir sandbox failed", err)
		}
		defer func() { _ = subRoot.Close() }()
		targetRoot = subRoot
		finalDir = filepath.Join(finalDir, req.Subdir)
	}

	inputSet := collectInputFiles(req.InputPaths)
	// 先做一次静态同源检查，尽早拦截显而易见的覆盖源文件请求。
	if conflict == libricore.ConflictOverwrite {
		for _, a := range req.Artifacts {
			targetPath := filepath.Join(finalDir, a.Subdir, a.FileName)
			if matchesAnyInputPath(targetPath, inputSet) {
				return Result{}, libricore.NewError(libricore.CodeOutputSameAsInput, "output path matches input file", "path", joinDisplayRelPath(a.Subdir, a.FileName))
			}
		}
	}

	// 第 1–3 步：在目标沙箱目录内创建临时目录并逐个写入 + Sync。
	tmpDirName := tempDirPrefix + uuid.NewV7().String()
	if err := targetRoot.Mkdir(tmpDirName, 0o700); err != nil {
		return Result{}, classifyWriteError("create staging temp dir failed", err)
	}
	cleanupTmp := func() {
		_ = targetRoot.RemoveAll(tmpDirName)
	}
	defer cleanupTmp()

	syncPerFile := len(req.Artifacts) <= maxPerFileSyncArtifacts
	staged := make([]stagedFile, len(req.Artifacts))
	totalSteps := len(req.Artifacts) * 2
	for i, art := range req.Artifacts {
		staged[i].path = filepath.Join(tmpDirName, fmt.Sprintf("%06d", i))
		if art.WriteAfter != nil {
			continue
		}
		size, err := stageArtifact(ctx, targetRoot, staged[i].path, syncPerFile, art.Write)
		if err != nil {
			return Result{}, err
		}
		if hooks.afterWrite != nil {
			if err := hooks.afterWrite(i, joinDisplayRelPath(art.Subdir, art.FileName)); err != nil {
				return Result{}, err
			}
		}
		staged[i].size = size
		if req.OnProgress != nil {
			req.OnProgress(i+1, totalSteps)
		}
	}
	if req.BeforeCommit != nil {
		if err := req.BeforeCommit(); err != nil {
			return Result{}, err
		}
	}

	result := Result{OutputDir: finalDir, Files: make([]PublishedFile, 0, len(staged))}
	createdSubdirs := make(map[string]struct{})
	for i, art := range req.Artifacts {
		if err := ctx.Err(); err != nil {
			return result, libricore.WrapError(libricore.CodeCanceled, "publish canceled during commit", err)
		}
		if art.Subdir != "" {
			if _, ok := createdSubdirs[art.Subdir]; !ok {
				if err := targetRoot.MkdirAll(art.Subdir, 0o755); err != nil {
					return result, classifyWriteError("create artifact subdir failed", err)
				}
				createdSubdirs[art.Subdir] = struct{}{}
			}
		}
		sf := staged[i]
		if art.WriteAfter != nil {
			size, err := stageArtifact(ctx, targetRoot, sf.path, syncPerFile, func(ctx context.Context, w io.Writer) error {
				return art.WriteAfter(ctx, w, slices.Clone(result.Files))
			})
			if err != nil {
				return result, err
			}
			sf.size = size
		}
		beforeCommit := func(name string) error {
			if hooks.beforeRename == nil {
				return nil
			}
			return hooks.beforeRename(i, filepath.ToSlash(name))
		}
		finalRel, err := commitArtifact(ctx, targetRoot, finalDir, art, sf.path, conflict, inputSet, beforeCommit, hooks.linkFile)
		if err != nil {
			return result, err
		}
		result.Files = append(result.Files, PublishedFile{
			Path:         filepath.Join(finalDir, finalRel),
			FileName:     filepath.ToSlash(finalRel),
			Size:         sf.size,
			SegmentIndex: art.SegmentIndex,
		})
		result.TotalSize += sf.size
		if req.OnProgress != nil {
			req.OnProgress(len(staged)+i+1, totalSteps)
		}
	}
	return result, nil
}

// CheckSameAsInput 供预览阶段提前校验输出路径（支持相对子目录路径）是否与任何输入源文件重合。
func CheckSameAsInput(outputDir string, fileNames []string, inputPaths []string, conflict string) error {
	if conflict != libricore.ConflictOverwrite {
		return nil
	}
	inputSet := collectInputFiles(inputPaths)
	for _, name := range fileNames {
		if matchesAnyInputPath(filepath.Join(outputDir, filepath.FromSlash(name)), inputSet) {
			return libricore.NewError(libricore.CodeOutputSameAsInput, "output path matches input file", "path", name)
		}
	}
	return nil
}

// CleanStaleTempDirs 扫描输出根目录及其直接子目录中的 .librikit-tmp-* 残留并安全清理。
func CleanStaleTempDirs(rootDir string) int {
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return 0
	}
	defer func() { _ = root.Close() }()

	removed := cleanTempInDir(rootDir, root)
	entries, err := os.ReadDir(rootDir)
	if err != nil {
		return removed
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		sub, subErr := root.OpenRoot(entry.Name())
		if subErr != nil {
			continue
		}
		removed += cleanTempInDir(filepath.Join(rootDir, entry.Name()), sub)
		_ = sub.Close()
	}
	return removed
}

func cleanTempInDir(diskDir string, root *os.Root) int {
	entries, err := os.ReadDir(diskDir)
	if err != nil {
		return 0
	}
	removed := 0
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), tempDirPrefix) {
			if err := root.RemoveAll(e.Name()); err == nil {
				removed++
			}
		}
	}
	return removed
}

func joinDisplayRelPath(subdir, fileName string) string {
	if subdir == "" {
		return fileName
	}
	return subdir + "/" + fileName
}

// maxPerFileSyncArtifacts 控制逐文件 fsync 的产物数量阈值：
// 小批量导出严格逐文件 Sync 保障落盘持久性；大批量分章导出（如数千章）跳过逐文件 FlushFileBuffers，
// 避免在 Windows NTFS 上触发数千次同步刷盘屏障导致系统卡顿。
const maxPerFileSyncArtifacts = 16

type stagedFile struct {
	path string
	size int64
}

func stageArtifact(ctx context.Context, root *os.Root, path string, syncFile bool, write func(context.Context, io.Writer) error) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, libricore.WrapError(libricore.CodeCanceled, "publish canceled before staging", err)
	}
	f, err := root.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, classifyWriteError("open staged file failed", err)
	}
	defer f.Close()
	if err := write(ctx, f); err != nil {
		return 0, err
	}
	if syncFile {
		if err := f.Sync(); err != nil {
			return 0, classifyWriteError("sync staged file failed", err)
		}
	}
	info, err := f.Stat()
	if err != nil {
		return 0, classifyWriteError("stat staged file failed", err)
	}
	if err := f.Close(); err != nil {
		return 0, classifyWriteError("close staged file failed", err)
	}
	return info.Size(), nil
}

func commitArtifact(ctx context.Context, root *os.Root, finalDir string, art ArtifactSpec, staged, conflict string, inputSet inputFiles, beforeCommit func(string) error, linkFn func(*os.Root, string, string) error) (string, error) {
	desired := filepath.Join(art.Subdir, art.FileName)
	if conflict == libricore.ConflictOverwrite {
		if err := beforeCommit(desired); err != nil {
			return "", err
		}
		if matchesAnyInputPath(filepath.Join(finalDir, desired), inputSet) {
			return "", libricore.NewError(libricore.CodeOutputSameAsInput, "refusing to overwrite input file", "path", filepath.ToSlash(desired))
		}
		if err := root.Rename(staged, desired); err != nil {
			return "", classifyWriteError("replace output failed", err)
		}
		return desired, nil
	}

	ext := filepath.Ext(art.FileName)
	stem := strings.TrimSuffix(art.FileName, ext)
	for seq := 1; seq <= 10000; seq++ {
		if err := ctx.Err(); err != nil {
			return "", libricore.WrapError(libricore.CodeCanceled, "publish canceled choosing a file name", err)
		}
		name := desired
		if seq > 1 {
			name = filepath.Join(art.Subdir, fmt.Sprintf("%s (%d)%s", stem, seq, ext))
		}
		if matchesAnyInputPath(filepath.Join(finalDir, name), inputSet) {
			continue
		}
		if err := beforeCommit(name); err != nil {
			return "", err
		}
		if err := commitWithoutReplace(root, finalDir, staged, name, linkFn); err != nil {
			if errors.Is(err, os.ErrExist) {
				continue
			}
			// Windows 等系统对部分已存在的目录返回访问错误。
			if _, statErr := root.Lstat(name); statErr == nil {
				continue
			}
			return "", classifyWriteError("publish without replacing output failed", err)
		}
		return name, nil
	}
	return "", libricore.NewError(libricore.CodeOutputConflict, "too many conflicting output files", "name", filepath.ToSlash(desired))
}

func validateSingleSegmentName(name string) error {
	if name == "" || name == "." || name == ".." {
		return libricore.NewError(libricore.CodeOutputUnsafeName, "unsafe empty or relative output name", "name", name)
	}
	if !filepath.IsLocal(name) || strings.ContainsAny(name, `/\:`) || strings.ContainsRune(name, 0) {
		return libricore.NewError(libricore.CodeOutputUnsafeName, "output name must be a valid single file name", "name", name)
	}
	return nil
}

type inputFiles struct {
	paths map[string]struct{}
	files []os.FileInfo
}

func collectInputFiles(paths []string) inputFiles {
	set := inputFiles{paths: make(map[string]struct{}, len(paths)*2)}
	for _, p := range paths {
		if p == "" {
			continue
		}
		addCanonicalPath(set.paths, p)
		if info, err := os.Stat(p); err == nil {
			set.files = append(set.files, info)
		}
	}
	return set
}

func addCanonicalPath(set map[string]struct{}, p string) {
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = filepath.Clean(p)
	}
	set[normalizePathKey(abs)] = struct{}{}
	if realPath, err := filepath.EvalSymlinks(abs); err == nil {
		set[normalizePathKey(realPath)] = struct{}{}
	}
}

func matchesAnyInputPath(candidate string, inputSet inputFiles) bool {
	if len(inputSet.paths) == 0 {
		return false
	}
	abs, err := filepath.Abs(candidate)
	if err != nil {
		abs = filepath.Clean(candidate)
	}
	if _, ok := inputSet.paths[normalizePathKey(abs)]; ok {
		return true
	}
	if realPath, err := filepath.EvalSymlinks(abs); err == nil {
		if _, ok := inputSet.paths[normalizePathKey(realPath)]; ok {
			return true
		}
	}
	// 比较文件身份也涵盖大小写不敏感卷中的名称别名。
	if info, err := os.Stat(abs); err == nil {
		for _, input := range inputSet.files {
			if os.SameFile(input, info) {
				return true
			}
		}
	}
	// 即使目标尚不存在，解析其父目录符号链接后再拼接文件名比对。
	dir := filepath.Dir(abs)
	if realDir, err := filepath.EvalSymlinks(dir); err == nil {
		joined := filepath.Join(realDir, filepath.Base(abs))
		if _, ok := inputSet.paths[normalizePathKey(joined)]; ok {
			return true
		}
	}
	return false
}

func normalizePathKey(p string) string {
	clean := filepath.Clean(p)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.ToLower(clean)
	}
	return clean
}

func classifyWriteError(detail string, err error) error {
	if err == nil {
		return nil
	}
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "no space left") || strings.Contains(lower, "disk full") {
		return libricore.WrapError(libricore.CodeOutputDiskFull, detail, err)
	}
	return libricore.WrapError(libricore.CodeOutputConflict, detail, err)
}
