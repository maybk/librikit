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

	if got := ConfigDir(root); got != filepath.Join(root, "config") {
		t.Fatalf("unexpected ConfigDir: %q", got)
	}
	if got := SettingsPath(root); got != filepath.Join(root, "config", "settings.json") {
		t.Fatalf("unexpected SettingsPath: %q", got)
	}
	if got := PresetsDir(root); got != filepath.Join(root, "config", "presets") {
		t.Fatalf("unexpected PresetsDir: %q", got)
	}
	if got := BooksDir(root); got != filepath.Join(root, "books") {
		t.Fatalf("unexpected BooksDir: %q", got)
	}
	if got := StateDir(root); got != filepath.Join(root, "state") {
		t.Fatalf("unexpected StateDir: %q", got)
	}
	if got := TasksDir(root); got != filepath.Join(root, "state", "tasks") {
		t.Fatalf("unexpected TasksDir: %q", got)
	}
	if got := TasksIndexPath(root); got != filepath.Join(root, "state", "tasks", "index.json") {
		t.Fatalf("unexpected TasksIndexPath: %q", got)
	}
	if got := TaskItemsDir(root); got != filepath.Join(root, "state", "tasks", "items") {
		t.Fatalf("unexpected TaskItemsDir: %q", got)
	}
	if got, err := TaskItemPath(root, "task_01-abc"); err != nil || got != filepath.Join(root, "state", "tasks", "items", "task_01-abc.json") {
		t.Fatalf("unexpected TaskItemPath: (%q, %v)", got, err)
	}
	for _, badID := range []string{"", " ", " task-1 ", ".", "..", "../escape", "a/b", `a\b`, ".hidden", "has space"} {
		if _, err := TaskItemPath(root, badID); !errors.Is(err, os.ErrInvalid) {
			t.Fatalf("TaskItemPath(%q) err = %v, want os.ErrInvalid", badID, err)
		}
	}
	if got := SnapshotsDir(root); got != filepath.Join(root, "state", "snapshots") {
		t.Fatalf("unexpected SnapshotsDir: %q", got)
	}
	if got := JournalsDir(root); got != filepath.Join(root, "state", "journals") {
		t.Fatalf("unexpected JournalsDir: %q", got)
	}
	if got := OutputDirsPath(root); got != filepath.Join(root, "state", "output-dirs.json") {
		t.Fatalf("unexpected OutputDirsPath: %q", got)
	}
	if got := TmpDir(root); got != filepath.Join(root, "tmp") {
		t.Fatalf("unexpected TmpDir: %q", got)
	}
	if got := RunTmpDir(root, "r1"); got != filepath.Join(root, "tmp", "run-r1") {
		t.Fatalf("unexpected RunTmpDir: %q", got)
	}
	if got := RunScratchDir(root, "r1"); got != filepath.Join(root, "tmp", "run-r1", "scratch") {
		t.Fatalf("unexpected RunScratchDir: %q", got)
	}
	if got := RunStagingDir(root, "r1"); got != filepath.Join(root, "tmp", "run-r1", "staging") {
		t.Fatalf("unexpected RunStagingDir: %q", got)
	}
	if got := LogsDir(root); got != filepath.Join(root, "logs") {
		t.Fatalf("unexpected LogsDir: %q", got)
	}
	if got := LogPath(root); got != filepath.Join(root, "logs", "librikit.log") {
		t.Fatalf("unexpected LogPath: %q", got)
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

func TestOutputDirsStoreRecordAndDedup(t *testing.T) {
	root := t.TempDir()
	store := NewOutputDirsStore(root)

	if dirs := store.List(); len(dirs) != 0 {
		t.Fatalf("expected empty output dirs initially, got %+v", dirs)
	}
	dirA := filepath.Join(root, "exports-a")
	dirB := filepath.Join(root, "exports-b")
	if err := store.Record(dirA); err != nil {
		t.Fatalf("Record dirA: %v", err)
	}
	if err := store.Record(filepath.Join(root, ".", "exports-a")); err != nil {
		t.Fatalf("Record normalized dirA: %v", err)
	}
	if err := store.Record(dirB); err != nil {
		t.Fatalf("Record dirB: %v", err)
	}
	dirs := store.List()
	if len(dirs) != 2 || dirs[0] != dirB || dirs[1] != dirA {
		t.Fatalf("unexpected output dirs order/dedup: %+v", dirs)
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

func TestEnsureCacheDirTagIdempotentAndRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	if err := EnsureCacheDirTag(dir); err != nil {
		t.Fatalf("EnsureCacheDirTag first call: %v", err)
	}
	tagPath := filepath.Join(dir, CacheDirTagFileName)
	raw, err := os.ReadFile(tagPath)
	if err != nil {
		t.Fatalf("read CACHEDIR.TAG: %v", err)
	}
	const wantSig = "Signature: 8a477f597d28d172789f06886806bc55"
	if len(raw) < len(wantSig) || string(raw[:len(wantSig)]) != wantSig {
		t.Fatalf("invalid CACHEDIR.TAG header: %q", string(raw))
	}

	// 二次调用遇到合法签名时必须幂等跳过写盘（保留原有自定义注释内容）。
	custom := wantSig + "\n# custom comment\n"
	if err := os.WriteFile(tagPath, []byte(custom), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := EnsureCacheDirTag(dir); err != nil {
		t.Fatalf("EnsureCacheDirTag idempotent call: %v", err)
	}
	after, err := os.ReadFile(tagPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != custom {
		t.Fatalf("expected valid CACHEDIR.TAG untouched, got %q", string(after))
	}

	// 签名损坏的常规 CACHEDIR.TAG 应自动修复为合法标记。
	if err := os.WriteFile(tagPath, []byte("Signature: corrupted\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := EnsureCacheDirTag(dir); err != nil {
		t.Fatalf("EnsureCacheDirTag repair call: %v", err)
	}
	repaired, err := os.ReadFile(tagPath)
	if err != nil || len(repaired) < len(wantSig) || string(repaired[:len(wantSig)]) != wantSig {
		t.Fatalf("expected corrupted CACHEDIR.TAG repaired, got (%q, %v)", string(repaired), err)
	}

	// 若目标被篡改为目录或符号链接，必须拒绝操作。
	badDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(badDir, CacheDirTagFileName), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := EnsureCacheDirTag(badDir); !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("expected os.ErrInvalid when CACHEDIR.TAG is dir, got %v", err)
	}

	if runtime.GOOS != "windows" {
		symDir := t.TempDir()
		outside := filepath.Join(t.TempDir(), "outside.txt")
		if err := os.WriteFile(outside, []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(symDir, CacheDirTagFileName)); err != nil {
			t.Fatal(err)
		}
		if err := EnsureCacheDirTag(symDir); !errors.Is(err, os.ErrInvalid) {
			t.Fatalf("expected os.ErrInvalid when CACHEDIR.TAG is symlink, got %v", err)
		}
		kept, _ := os.ReadFile(outside)
		if string(kept) != "keep" {
			t.Fatalf("symlink target was modified: %q", string(kept))
		}
	}
}
