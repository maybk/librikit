package storage

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestWriteFileAtomicAndPaths(t *testing.T) {
	defaultRoot, err := DefaultRoot()
	if err != nil {
		t.Fatalf("DefaultRoot: %v", err)
	}
	if filepath.Base(defaultRoot) != ".librikit" {
		t.Fatalf("expected DefaultRoot base .librikit, got %q", defaultRoot)
	}

	root := t.TempDir()
	settingsPath := SettingsPath(root)
	if err := WriteFileAtomic(settingsPath, []byte(`{"ok":true}`), 0o600); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(data) != `{"ok":true}` {
		t.Fatalf("unexpected content: %q", string(data))
	}

	if got := RecentPath(root); filepath.Base(got) != "recent.json" {
		t.Fatalf("unexpected RecentPath: %q", got)
	}
	if got := TasksPath(root); filepath.Base(got) != "tasks.json" {
		t.Fatalf("unexpected TasksPath: %q", got)
	}
	if got := PresetsDir(root); filepath.Base(got) != "presets" {
		t.Fatalf("unexpected PresetsDir: %q", got)
	}
	if got := CacheDir(root); filepath.Base(got) != "cache" {
		t.Fatalf("unexpected CacheDir: %q", got)
	}

	// 验证 WriteFileAtomicWithHook 在重命名前对临时文件执行钩子，钩子失败时清理临时文件且保留原文件不变。
	hookErr := errors.New("injected before-rename error")
	var seenTmp string
	err = WriteFileAtomicWithHook(settingsPath, []byte(`{"updated":true}`), 0o600, func(tmpPath string) error {
		seenTmp = tmpPath
		if tmpPath == settingsPath {
			t.Fatal("beforeRename hook must run on temp file before rename")
		}
		return hookErr
	})
	if !errors.Is(err, hookErr) {
		t.Fatalf("WriteFileAtomicWithHook error = %v, want %v", err, hookErr)
	}
	if _, statErr := os.Stat(seenTmp); !os.IsNotExist(statErr) {
		t.Fatalf("expected temp file %q cleaned up after hook failure, stat err=%v", seenTmp, statErr)
	}
	afterFail, err := os.ReadFile(settingsPath)
	if err != nil || string(afterFail) != `{"ok":true}` {
		t.Fatalf("original file changed after hook failure: (%q, %v)", string(afterFail), err)
	}

	hookRan := false
	if err := WriteFileAtomicWithHook(settingsPath, []byte(`{"updated":true}`), 0o600, func(tmpPath string) error {
		hookRan = true
		_, statErr := os.Stat(tmpPath)
		return statErr
	}); err != nil || !hookRan {
		t.Fatalf("WriteFileAtomicWithHook success path failed: err=%v hookRan=%v", err, hookRan)
	}
	dataWithInfo, info, err := ReadRegularFileBoundedWithInfo(settingsPath, 1024)
	if err != nil || string(dataWithInfo) != `{"updated":true}` || info == nil || info.Size() != int64(len(dataWithInfo)) {
		t.Fatalf("ReadRegularFileBoundedWithInfo = (%q, %v, %v)", string(dataWithInfo), info, err)
	}

	bomPayload := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"bom":true}`)...)
	if got := string(StripUTF8BOM(bomPayload)); got != `{"bom":true}` {
		t.Fatalf("StripUTF8BOM = %q, want %q", got, `{"bom":true}`)
	}
	if got := string(StripUTF8BOM([]byte(`{"plain":true}`))); got != `{"plain":true}` {
		t.Fatalf("StripUTF8BOM(plain) = %q", got)
	}
}

func TestLogFileRedactAndReadRecentLines(t *testing.T) {
	root := t.TempDir()
	logPath := LogPath(root)
	if err := os.MkdirAll(filepath.Dir(logPath), 0o700); err != nil {
		t.Fatal(err)
	}
	rawContent := strings.Join([]string{
		"2026-01-01 INFO connect socks5://user:superSecret123@127.0.0.1:7890 token=myToken999",
		"password = rawPasswordValue",
	}, "\n") + "\n"
	if err := os.WriteFile(logPath, []byte(rawContent), 0o600); err != nil {
		t.Fatalf("write log: %v", err)
	}

	lines, err := ReadRecentLinesMerged(logPath, 10, 0)
	if err != nil {
		t.Fatalf("ReadRecentLinesMerged: %v", err)
	}
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	joined := strings.Join(lines, "\n")
	for _, secret := range []string{"superSecret123", "myToken999", "rawPasswordValue"} {
		if strings.Contains(joined, secret) {
			t.Fatalf("log output leaked secret %q: %s", secret, joined)
		}
	}

	// 验证跨 .1 轮转备份合并读取并保留省略标记
	if err := os.WriteFile(logPath+".1", []byte("older-1\nolder-2\nolder-3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	merged, err := ReadRecentLinesMerged(logPath, 4, 64*1024)
	if err != nil {
		t.Fatalf("ReadRecentLinesMerged: %v", err)
	}
	if len(merged) != 5 || merged[0] != omittedMarker || merged[1] != "older-2" || merged[2] != "older-3" {
		t.Fatalf("unexpected merged lines: %#v", merged)
	}

	// 验证超长单行截断时不会将丢失键名前缀的凭据尾部残片原样返回
	hugePath := filepath.Join(root, "huge.log")
	if err := os.WriteFile(hugePath, []byte("password="+strings.Repeat("S", 512)), 0o600); err != nil {
		t.Fatal(err)
	}
	tail, _, _, err := tailFileInternal(hugePath, 128)
	if err != nil {
		t.Fatalf("tailFileInternal huge: %v", err)
	}
	if strings.Contains(tail.Content, "SSSS") {
		t.Fatalf("truncated headerless line leaked secret tail: %q", tail.Content)
	}

	// 验证目录与符号链接日志路径均被拒绝并返回 os.ErrInvalid。
	if _, err := ReadRecentLinesMerged(root, 10, 128); !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("ReadRecentLinesMerged(dir) err = %v, want os.ErrInvalid", err)
	}
	linkLog := filepath.Join(root, "link.log")
	if err := os.Symlink(logPath, linkLog); err != nil {
		if runtime.GOOS != "windows" {
			t.Fatal(err)
		}
	} else if _, err := ReadRecentLinesMerged(linkLog, 10, 128); !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("ReadRecentLinesMerged(symlink) err = %v, want os.ErrInvalid", err)
	}
}

func TestReadRecentLinesMergedMarksOlderBackupAndRedactsUserPaths(t *testing.T) {
	root := t.TempDir()
	logPath := filepath.Join(root, "librikit.log")
	if err := os.WriteFile(logPath+".2", []byte("oldest-line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath+".1", []byte("prev-line /Users/alice/.librikit\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, []byte("curr-line C:\\Users\\bob\\app.exe\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	lines, err := ReadRecentLinesMerged(logPath, 50, 4096)
	if err != nil {
		t.Fatalf("ReadRecentLinesMerged: %v", err)
	}
	if len(lines) != 3 || lines[0] != omittedMarker {
		t.Fatalf("expected omitted marker + 2 lines when .2 exists, got %#v", lines)
	}
	joined := strings.Join(lines, "\n")
	if strings.Contains(joined, "alice") || strings.Contains(joined, "bob") {
		t.Fatalf("ReadRecentLinesMerged leaked user paths: %s", joined)
	}
}

func TestReadRegularFileBoundedConcurrentAtomicReplace(t *testing.T) {
	const (
		readerWorkers = 4
		iterations    = 60
		maxReadBytes  = 4096
		payloadA      = "{\"version\":1,\"state\":\"alpha\"}\n"
		payloadB      = "{\"version\":1,\"state\":\"bravo-longer\"}\n"
	)

	dir := t.TempDir()
	target := filepath.Join(dir, "profiles.json")
	if err := WritePrivateFile(target, []byte(payloadA)); err != nil {
		t.Fatalf("initial WritePrivateFile: %v", err)
	}

	// 验证边界上限、空文件、目录、符号链接、悬空符号链接与不存在路径的确定性错误语义。
	if _, _, err := ReadRegularFileBoundedWithInfo(target, -1); !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("negative bound err = %v, want os.ErrInvalid", err)
	}
	if _, _, err := ReadRegularFileBoundedWithInfo(target, 0); !errors.Is(err, ErrFileTooLarge) || !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("zero bound on non-empty file err = %v, want ErrFileTooLarge + os.ErrInvalid", err)
	}
	if _, _, err := ReadRegularFileBoundedWithInfo(target, int64(len(payloadA)-1)); !errors.Is(err, ErrFileTooLarge) || !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("oversized file err = %v, want ErrFileTooLarge + os.ErrInvalid", err)
	}
	emptyPath := filepath.Join(dir, "empty.json")
	if err := WritePrivateFile(emptyPath, nil); err != nil {
		t.Fatalf("WritePrivateFile empty: %v", err)
	}
	if gotEmpty, emptyInfo, err := ReadRegularFileBoundedWithInfo(emptyPath, 0); err != nil || len(gotEmpty) != 0 || emptyInfo == nil || !emptyInfo.Mode().IsRegular() {
		t.Fatalf("ReadRegularFileBoundedWithInfo(empty, 0) = (%q, %v, %v)", gotEmpty, emptyInfo, err)
	}

	assertOpenRegularErr(t, filepath.Join(dir, "missing.json"), fs.ErrNotExist)
	assertOpenRegularErr(t, dir, os.ErrInvalid)
	linkPath := filepath.Join(dir, "link.json")
	if err := os.Symlink(target, linkPath); err == nil {
		assertOpenRegularErr(t, linkPath, os.ErrInvalid)
		danglingPath := filepath.Join(dir, "dangling.json")
		if err := os.Symlink(filepath.Join(dir, "absent.json"), danglingPath); err != nil {
			t.Fatalf("dangling Symlink: %v", err)
		}
		assertOpenRegularErr(t, danglingPath, os.ErrInvalid)
	} else if runtime.GOOS != "windows" {
		t.Fatalf("Symlink: %v", err)
	}

	// 验证高频原子替换与并发读取之间不存在 Lstat/open TOCTOU 导致的 os.ErrInvalid 误报。
	var (
		done   atomic.Bool
		reads  atomic.Int64
		writes atomic.Int64
		wg     sync.WaitGroup
	)
	errCh := make(chan error, readerWorkers)
	reportErr := func(err error) {
		select {
		case errCh <- err:
		default:
		}
	}
	stopReaders := sync.OnceFunc(func() {
		done.Store(true)
		wg.Wait()
	})
	defer stopReaders()

	for range readerWorkers {
		wg.Go(func() {
			for !done.Load() {
				raw, info, err := ReadRegularFileBoundedWithInfo(target, maxReadBytes)
				if err != nil {
					if !isTransientWindowsContention(err) {
						reportErr(err)
						return
					}
					yieldWindowsContention()
					continue
				}
				if info == nil || (string(raw) != payloadA && string(raw) != payloadB) {
					reportErr(errors.New("unexpected partial or mismatched payload during concurrent replace"))
					return
				}
				reads.Add(1)
				yieldWindowsContention()
			}
		})
	}

	lastWritten := payloadA
	for i := range iterations {
		body := payloadA
		if i%2 == 1 {
			body = payloadB
		}
		if err := WritePrivateFile(target, []byte(body)); err != nil {
			if isTransientWindowsRenameContention(err) {
				continue
			}
			t.Fatalf("WritePrivateFile iteration %d: %v", i, err)
		}
		lastWritten = body
		writes.Add(1)
	}
	stopReaders()

	select {
	case err := <-errCh:
		t.Fatalf("concurrent ReadRegularFileBoundedWithInfo failed: %v", err)
	default:
	}
	if reads.Load() == 0 || writes.Load() == 0 {
		t.Fatalf("expected concurrent reads and writes to execute, got reads=%d writes=%d", reads.Load(), writes.Load())
	}

	finalRaw, _, err := ReadRegularFileBoundedWithInfo(target, maxReadBytes)
	if err != nil || string(finalRaw) != lastWritten {
		t.Fatalf("final ReadRegularFileBoundedWithInfo = (%q, %v), want %q", string(finalRaw), err, lastWritten)
	}
}

func assertOpenRegularErr(t *testing.T, path string, want error) {
	t.Helper()
	f, _, err := OpenRegularFileNoFollow(path)
	if f != nil {
		_ = f.Close()
	}
	if !errors.Is(err, want) {
		t.Fatalf("OpenRegularFileNoFollow(%q) err = %v, want %v", path, err, want)
	}
}

// isTransientWindowsContention 仅识别 Windows 并发句柄竞争导致的瞬态共享/拒绝访问错误，
// 避免掩盖 os.ErrInvalid、fs.ErrNotExist 或其他真实回归。
func isTransientWindowsContention(err error) bool {
	if runtime.GOOS != "windows" {
		return false
	}
	if errors.Is(err, fs.ErrPermission) {
		return true
	}
	const (
		winErrSharingViolation syscall.Errno = 32 // ERROR_SHARING_VIOLATION
		winErrLockViolation    syscall.Errno = 33 // ERROR_LOCK_VIOLATION
	)
	return errors.Is(err, winErrSharingViolation) || errors.Is(err, winErrLockViolation)
}

// isTransientWindowsRenameContention 仅放行 Windows 上由 os.Rename（MoveFileExW）触发的句柄占用错误，
// 绝不掩盖临时文件创建或 ACL 收紧（chmod）等真实失败。
func isTransientWindowsRenameContention(err error) bool {
	if !isTransientWindowsContention(err) {
		return false
	}
	linkErr, ok := errors.AsType[*os.LinkError](err)
	return ok && linkErr.Op == "rename"
}

// yieldWindowsContention 在 Windows 上短暂让步，避免高频读循环持续占用目标句柄导致 MoveFileExW 饥饿。
func yieldWindowsContention() {
	if runtime.GOOS == "windows" {
		time.Sleep(2 * time.Millisecond)
	}
}

func TestRecentStoreRecordRemoveAndClearPreserveOutputDirs(t *testing.T) {
	root := t.TempDir()
	store := NewRecentStore(root)

	outDir := filepath.Join(root, "exports")
	if err := store.RecordOutputDir(outDir); err != nil {
		t.Fatalf("RecordOutputDir: %v", err)
	}
	if initial := store.ListFiles(); initial == nil || len(initial) != 0 {
		t.Fatalf("expected non-nil empty ListFiles(), got %#v", initial)
	}
	p1 := filepath.Join(root, "book-a.txt")
	p2 := filepath.Join(root, "book-b.md")
	if err := store.RecordFile(RecentFile{Path: p1, Name: "Book A", Format: "txt", Size: 1024}); err != nil {
		t.Fatalf("RecordFile p1: %v", err)
	}
	// 冗余路径段经 Clean 后应合并去重，不产生重复记录。
	if err := store.RecordFile(RecentFile{Path: filepath.Join(root, ".", "book-a.txt"), Name: "Book A", Format: "txt", Size: 1024}); err != nil {
		t.Fatalf("RecordFile p1 normalized: %v", err)
	}
	if err := store.RecordFile(RecentFile{Path: p2, Name: "Book B", Format: "md", Size: 2048}); err != nil {
		t.Fatalf("RecordFile p2: %v", err)
	}
	if listed := store.ListFiles(); len(listed) != 2 || listed[0].Path != p2 || listed[1].Path != p1 {
		t.Fatalf("ListFiles after normalized dedup = %+v", listed)
	}

	// 单条删除：保留其余记录与 OutputDirs；删除不存在的路径幂等。
	afterMissing, err := store.RemoveFile(filepath.Join(root, "absent.txt"))
	if err != nil || len(afterMissing) != 2 {
		t.Fatalf("RemoveFile(absent) = (%+v, %v), want 2 items", afterMissing, err)
	}
	afterOne, err := store.RemoveFile(p2)
	if err != nil || len(afterOne) != 1 || afterOne[0].Path != p1 {
		t.Fatalf("RemoveFile(p2) = (%+v, %v), want only p1", afterOne, err)
	}
	if state := store.Load(); len(state.OutputDirs) != 1 || state.OutputDirs[0] != outDir {
		t.Fatalf("RemoveFile unexpectedly mutated OutputDirs: %+v", state.OutputDirs)
	}

	// 清空最近文件列表：Files 清空，OutputDirs 仍完整保留。
	if err := store.ClearFiles(); err != nil {
		t.Fatalf("ClearFiles: %v", err)
	}
	finalState := store.Load()
	if len(finalState.Files) != 0 {
		t.Fatalf("expected 0 recent files after ClearFiles, got %+v", finalState.Files)
	}
	if len(finalState.OutputDirs) != 1 || finalState.OutputDirs[0] != outDir {
		t.Fatalf("ClearFiles unexpectedly cleared OutputDirs: %+v", finalState.OutputDirs)
	}
}

func TestRecentStoreVersionedSummaryUpdateAndTwelveCap(t *testing.T) {
	root := t.TempDir()
	store := NewRecentStore(root)

	// 写入超过 12 条带嵌套摘要的记录，应自动裁剪为 12 条并落盘 schema version。
	for i := range 14 {
		p := filepath.Join(root, "book-"+string(rune('a'+i))+".txt")
		if err := store.RecordFile(RecentFile{
			Path:     p,
			Name:     "Book " + string(rune('A'+i)),
			Format:   "txt",
			Size:     int64(1024 * (i + 1)),
			OpenedAt: time.Date(2026, 11, 1, 0, i, 0, 0, time.UTC).Format(time.RFC3339),
			Summary: &RecentSummary{
				Encoding:         "UTF-8",
				Chapters:         i + 1,
				Runes:            (i + 1) * 1000,
				DiagnosticsCount: i % 3,
				HasErrors:        i%2 == 0,
			},
		}); err != nil {
			t.Fatalf("RecordFile %d: %v", i, err)
		}
	}

	state := store.Load()
	if state.Version != RecentSchemaVersion {
		t.Fatalf("state.Version = %d, want %d", state.Version, RecentSchemaVersion)
	}
	if len(state.Files) != maxRecentFiles {
		t.Fatalf("expected %d capped recent files, got %d", maxRecentFiles, len(state.Files))
	}
	latest := state.Files[0]
	if latest.Summary == nil || latest.Summary.Encoding != "UTF-8" || latest.Summary.Chapters != 14 || latest.Summary.Runes != 14000 {
		t.Fatalf("unexpected latest summary: %+v", latest)
	}

	// UpdateSummary 仅原地刷新摘要，不篡改 OpenedAt 也不打乱排序位置。
	second := state.Files[1]
	if err := store.UpdateSummary(second.Path, RecentSummary{
		Encoding:         "GB18030",
		Chapters:         99,
		Runes:            88000,
		DiagnosticsCount: 0,
		HasErrors:        false,
	}); err != nil {
		t.Fatalf("UpdateSummary: %v", err)
	}
	after := store.ListFiles()
	if after[0].Path != latest.Path || after[1].Path != second.Path || after[1].OpenedAt != second.OpenedAt {
		t.Fatalf("UpdateSummary mutated order or OpenedAt: before=%+v after=%+v", second, after[1])
	}
	if after[1].Summary == nil || after[1].Summary.Encoding != "GB18030" || after[1].Summary.Chapters != 99 {
		t.Fatalf("UpdateSummary did not persist new summary: %+v", after[1].Summary)
	}

	// UpdateMetadata 仅原地更新书名、作者与题材分类，不篡改 OpenedAt、Summary 与排序位置。
	updatedList, found, err := store.UpdateMetadata(second.Path, BookMetadataPatch{
		Name:   "精校书名",
		Author: "观海客",
		Genre:  "xuanhuan",
	})
	if err != nil || !found {
		t.Fatalf("UpdateMetadata = (%v, %v), want found=true", found, err)
	}
	if updatedList[1].Path != second.Path || updatedList[1].OpenedAt != second.OpenedAt {
		t.Fatalf("UpdateMetadata mutated order or OpenedAt: %+v", updatedList[1])
	}
	if updatedList[1].Name != "精校书名" || updatedList[1].Author != "观海客" || updatedList[1].Genre != "xuanhuan" {
		t.Fatalf("UpdateMetadata did not persist metadata: %+v", updatedList[1])
	}
	if updatedList[1].Summary == nil || updatedList[1].Summary.Chapters != 99 {
		t.Fatalf("UpdateMetadata unexpectedly cleared Summary: %+v", updatedList[1].Summary)
	}
}

func TestParseBookFilename(t *testing.T) {
	cases := []struct {
		input      string
		wantTitle  string
		wantAuthor string
	}{
		{"星港图书管理员 作者：林晚舟.txt", "星港图书管理员", "林晚舟"},
		{"/Users/demo/Books/《山海长歌》作者：观海客（精校版全本）.txt", "山海长歌", "观海客"},
		{"【完结】西游记（吴承恩）.txt", "西游记", "吴承恩"},
		{"雾都夜行录-青川_精校版.txt", "雾都夜行录", "青川"},
		{"长夜星图#沈墨.md", "长夜星图", "沈墨"},
		{"Pride and Prejudice by Jane Austen.txt", "Pride and Prejudice", "Jane Austen"},
		{"《北境风雪录》陆行舟 著（无删减）.txt", "北境风雪录", "陆行舟"},
		{"水浒传_作者_施耐庵.txt", "水浒传", "施耐庵"},
		{`C:\Users\demo\Books\红楼梦-曹雪芹.txt`, "红楼梦", "曹雪芹"},
		{"  书名\x00\n副题  作者：测试\t者.txt", "书名 副题", "测试 者"},
		{"2024-05-01-notes.md", "2024-05-01-notes", ""},
		{"精校版.txt", "精校版", ""},
	}
	for _, tc := range cases {
		gotTitle, gotAuthor := ParseBookFilename(tc.input)
		if gotTitle != tc.wantTitle || gotAuthor != tc.wantAuthor {
			t.Errorf("ParseBookFilename(%q) = (%q, %q), want (%q, %q)", tc.input, gotTitle, gotAuthor, tc.wantTitle, tc.wantAuthor)
		}
	}
}
