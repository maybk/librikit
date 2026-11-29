package service

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"librikit/internal/settings"
	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/merge"
)

func TestServiceBootstrapAndSettingsSync(t *testing.T) {
	root := t.TempDir()
	cacheDir := storage.CacheDir(root)
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		t.Fatal(err)
	}
	staleFile := filepath.Join(cacheDir, "stale.txt")
	freshFile := filepath.Join(cacheDir, "fresh.txt")
	if err := os.WriteFile(staleFile, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(freshFile, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(staleFile, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	level := &slog.LevelVar{}
	svc := New(root, "0.1.0", settings.NewStore(root))
	svc.SetLogger(slog.Default(), level)
	svc.Bootstrap(context.Background())

	if _, err := os.Stat(staleFile); !os.IsNotExist(err) {
		t.Fatalf("expected stale cache file removed, err=%v", err)
	}
	if _, err := os.Stat(freshFile); err != nil {
		t.Fatalf("expected fresh cache file preserved, err=%v", err)
	}

	debug := true
	updated, err := svc.UpdateSettings(settings.Patch{DebugLogging: &debug})
	if err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	if !updated.DebugLogging || level.Level() != slog.LevelDebug {
		t.Fatalf("expected debug log level enabled, got %v", level.Level())
	}

	var openedDir string
	svc.openDirFn = func(dir string) error {
		openedDir = dir
		return nil
	}
	if err := svc.OpenLogsDir(); err != nil {
		t.Fatalf("OpenLogsDir: %v", err)
	}
	if openedDir != storage.LogsDir(root) {
		t.Fatalf("opened %q, want %q", openedDir, storage.LogsDir(root))
	}
}

func TestServiceBootstrapRespectsCanceledContext(t *testing.T) {
	root := t.TempDir()
	cacheDir := storage.CacheDir(root)
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		t.Fatal(err)
	}
	staleFile := filepath.Join(cacheDir, "stale.txt")
	if err := os.WriteFile(staleFile, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(staleFile, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	svc := New(root, "0.1.0", settings.NewStore(root))
	svc.Bootstrap(ctx)

	if _, err := os.Stat(staleFile); err != nil {
		t.Fatalf("canceled Bootstrap should not clean files, stat err=%v", err)
	}
}

func TestWorkbenchRecentSummaryRefreshAndMergeExclusion(t *testing.T) {
	root := t.TempDir()
	svc := New(root, "0.1.0", settings.NewStore(root))
	svc.Bootstrap(context.Background())
	defer svc.Shutdown(context.Background())

	bookPath := filepath.Join(root, "demo.txt")
	content := "第一章 开始\n这是第一段内容。\n\n第二章 继续\n这是第二段内容。\n"
	if err := os.WriteFile(bookPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	snap, err := svc.OpenWorkbenchFile(context.Background(), bookPath, "")
	if err != nil {
		t.Fatalf("OpenWorkbenchFile: %v", err)
	}
	recent := svc.ListRecentFiles()
	if len(recent) != 1 {
		t.Fatalf("expected 1 recent file, got %d", len(recent))
	}
	if recent[0].Summary == nil || recent[0].Summary.Encoding == "" || recent[0].Summary.Chapters != snap.Stats.Chapters || recent[0].Summary.Runes != snap.Stats.Runes {
		t.Fatalf("recent summary mismatch after open: got %+v, snap stats=%+v", recent[0], snap.Stats)
	}
	origOpenedAt := recent[0].OpenedAt

	// 手动切换编码后应原地刷新最近记录摘要，不篡改 OpenedAt。
	if _, err := svc.SetSessionEncoding(context.Background(), snap.ID, "UTF-8", libricore.DefaultRecipe().Recognition); err != nil {
		t.Fatalf("SetSessionEncoding: %v", err)
	}
	if refreshed := svc.ListRecentFiles(); len(refreshed) != 1 || refreshed[0].Summary == nil || refreshed[0].Summary.Encoding != "UTF-8" || refreshed[0].OpenedAt != origOpenedAt {
		t.Fatalf("expected encoding refreshed in place to UTF-8, got %+v", refreshed)
	}

	// 合并虚拟会话不应写入单文件最近打开列表。
	if _, err := svc.OpenMergeSession(context.Background(), MergeOpenRequest{
		Name:    "Merged Book",
		Files:   []merge.InputFile{{Path: bookPath}},
		Options: merge.Options{},
	}); err != nil {
		t.Fatalf("OpenMergeSession: %v", err)
	}
	if afterMerge := svc.ListRecentFiles(); len(afterMerge) != 1 || afterMerge[0].Path != bookPath {
		t.Fatalf("merge session unexpectedly polluted recent files: %+v", afterMerge)
	}
}

func TestWorkbenchBookMetadataAutoParsePreserveAndEdit(t *testing.T) {
	root := t.TempDir()
	svc := New(root, "0.1.0", settings.NewStore(root))
	svc.Bootstrap(context.Background())
	defer svc.Shutdown(context.Background())

	bookPath := filepath.Join(root, "星港图书管理员 作者：林晚舟（精校版）.txt")
	content := "第一章 开始\n这是第一段内容。\n\n第二章 继续\n这是第二段内容。\n"
	if err := os.WriteFile(bookPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	// 首次直接打开：自动清洗书名并提取作者。
	if _, err := svc.OpenWorkbenchFile(context.Background(), bookPath, ""); err != nil {
		t.Fatalf("OpenWorkbenchFile: %v", err)
	}
	list := svc.ListRecentFiles()
	if len(list) != 1 || list[0].Name != "星港图书管理员" || list[0].Author != "林晚舟" {
		t.Fatalf("expected auto-cleaned title & author, got %+v", list)
	}

	// 手动编辑书名、作者与题材。
	updated, err := svc.UpdateRecentMetadata(bookPath, storage.BookMetadataPatch{
		Name:   "星港夜行笔记",
		Author: "晚舟",
		Genre:  "qingxiaoshuo",
	})
	if err != nil {
		t.Fatalf("UpdateRecentMetadata: %v", err)
	}
	if len(updated) != 1 || updated[0].Name != "星港夜行笔记" || updated[0].Author != "晚舟" || updated[0].Genre != "qingxiaoshuo" {
		t.Fatalf("unexpected metadata after update: %+v", updated)
	}

	// 再次直接打开同一路径时，保留用户已编辑的元数据不被原始文件名覆盖。
	if _, err := svc.OpenWorkbenchFile(context.Background(), bookPath, ""); err != nil {
		t.Fatalf("re-open OpenWorkbenchFile: %v", err)
	}
	preserved := svc.ListRecentFiles()
	if len(preserved) != 1 || preserved[0].Name != "星港夜行笔记" || preserved[0].Author != "晚舟" || preserved[0].Genre != "qingxiaoshuo" {
		t.Fatalf("re-open overwrote user metadata: %+v", preserved)
	}

	// 通过添加弹窗 AddRecentBook 扫描入架：原子写入显式元数据与结构摘要，不强制打开会话。
	added, err := svc.AddRecentBook(context.Background(), bookPath, storage.BookMetadataPatch{
		Name:   "星港番外合集",
		Author: "林晚舟",
		Genre:  "dushi",
	})
	if err != nil {
		t.Fatalf("AddRecentBook: %v", err)
	}
	if len(added) != 1 || added[0].Name != "星港番外合集" || added[0].Author != "林晚舟" || added[0].Genre != "dushi" || added[0].Summary == nil || added[0].Summary.Chapters != 2 {
		t.Fatalf("AddRecentBook did not persist explicit meta & summary: %+v", added)
	}

	// 空书名应返回结构化校验错误。
	if _, err := svc.UpdateRecentMetadata(bookPath, storage.BookMetadataPatch{Name: "   "}); err == nil {
		t.Fatal("expected error for blank book title")
	}
}
