package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractArchiveAndAtomicReplaceHelpers(t *testing.T) {
	tmpDir := t.TempDir()

	// 1. 测试 ZIP 解压与缺失目标文件报错
	zipPath := filepath.Join(tmpDir, "pkg.zip")
	zipBuf := new(bytes.Buffer)
	zw := zip.NewWriter(zipBuf)
	for name, body := range map[string]string{
		"nested/librikit.exe": "new-gui-binary",
	} {
		fw, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zw.Create: %v", err)
		}
		_, _ = fw.Write([]byte(body))
	}
	_ = zw.Close()
	if err := os.WriteFile(zipPath, zipBuf.Bytes(), 0o600); err != nil {
		t.Fatalf("write zip: %v", err)
	}

	zipOutDir := filepath.Join(tmpDir, "zip-out")
	if err := os.MkdirAll(zipOutDir, 0o700); err != nil {
		t.Fatalf("mkdir zip-out: %v", err)
	}
	if err := ExtractZipTargets(zipPath, zipOutDir, map[string]os.FileMode{
		"librikit.exe": 0o755,
	}); err != nil {
		t.Fatalf("ExtractZipTargets failed: %v", err)
	}
	for _, name := range []string{"librikit.exe"} {
		if _, err := os.Stat(filepath.Join(zipOutDir, name)); err != nil {
			t.Fatalf("expected extracted %s: %v", name, err)
		}
	}
	if err := ExtractZipTargets(zipPath, zipOutDir, map[string]os.FileMode{
		"missing.exe": 0o755,
	}); err == nil {
		t.Fatal("expected error when required target is missing in zip")
	}

	// 2. 测试 TAR.GZ 解压与缺失目标文件报错
	tarGzPath := filepath.Join(tmpDir, "pkg.tar.gz")
	tarBuf := new(bytes.Buffer)
	gw := gzip.NewWriter(tarBuf)
	tw := tar.NewWriter(gw)
	for name, body := range map[string]string{
		"librikit": "linux-gui-binary",
	} {
		hdr := &tar.Header{
			Name: name,
			Mode: 0o755,
			Size: int64(len(body)),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("tw.WriteHeader: %v", err)
		}
		_, _ = tw.Write([]byte(body))
	}
	_ = tw.Close()
	_ = gw.Close()
	if err := os.WriteFile(tarGzPath, tarBuf.Bytes(), 0o600); err != nil {
		t.Fatalf("write tar.gz: %v", err)
	}

	tarOutDir := filepath.Join(tmpDir, "tar-out")
	if err := os.MkdirAll(tarOutDir, 0o700); err != nil {
		t.Fatalf("mkdir tar-out: %v", err)
	}
	if err := ExtractTarGzTargets(tarGzPath, tarOutDir, map[string]os.FileMode{
		"librikit": 0o755,
	}); err != nil {
		t.Fatalf("ExtractTarGzTargets failed: %v", err)
	}
	if err := ExtractTarGzTargets(tarGzPath, tarOutDir, map[string]os.FileMode{
		"missing-bin": 0o755,
	}); err == nil {
		t.Fatal("expected error when required target is missing in tar.gz")
	}

	// 3. 测试备份替换与回滚
	installDir := filepath.Join(tmpDir, "install")
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		t.Fatalf("mkdir installDir: %v", err)
	}
	dstGUI := filepath.Join(installDir, "librikit")
	if err := os.WriteFile(dstGUI, []byte("old-gui"), 0o755); err != nil {
		t.Fatalf("write old gui: %v", err)
	}

	if err := ReplaceFilesWithBackup(tarOutDir, installDir, []string{"librikit"}, 0o755, false); err != nil {
		t.Fatalf("ReplaceFilesWithBackup (keep backup) failed: %v", err)
	}
	gotGUI, err := os.ReadFile(dstGUI)
	if err != nil || string(gotGUI) != "linux-gui-binary" {
		t.Fatalf("unexpected dstGUI content: %q (err=%v)", gotGUI, err)
	}
	if _, err := os.Stat(dstGUI + ".old"); err != nil {
		t.Fatalf("expected backup file %s.old to exist: %v", dstGUI, err)
	}

	CleanDirectoryBackups(installDir)
	if _, err := os.Stat(dstGUI + ".old"); !os.IsNotExist(err) {
		t.Fatalf("expected CleanDirectoryBackups to remove .old file, err=%v", err)
	}

	if err := ReplaceFilesWithBackup(tarOutDir, installDir, []string{"librikit"}, 0o755, true); err != nil {
		t.Fatalf("ReplaceFilesWithBackup (remove backup) failed: %v", err)
	}

	// 测试当第二个源文件不存在时自动回滚第一个文件
	if err := os.WriteFile(dstGUI, []byte("rollback-baseline"), 0o755); err != nil {
		t.Fatalf("write baseline gui: %v", err)
	}
	if err := ReplaceFilesWithBackup(tarOutDir, installDir, []string{"librikit", "non-existent-file"}, 0o755, false); err == nil {
		t.Fatal("expected error when replacing non-existent file")
	}
	rolledBack, err := os.ReadFile(dstGUI)
	if err != nil || string(rolledBack) != "rollback-baseline" {
		t.Fatalf("expected dstGUI to rollback to 'rollback-baseline', got %q (err=%v)", rolledBack, err)
	}

	// 测试当目标文件缺失但 .old 备份存活时，CleanDirectoryBackups 与失败重试均不误删唯一备份
	if err := os.Rename(dstGUI, dstGUI+".old"); err != nil {
		t.Fatalf("rename dstGUI to .old: %v", err)
	}
	CleanDirectoryBackups(installDir)
	if _, err := os.Stat(dstGUI + ".old"); err != nil {
		t.Fatalf("CleanDirectoryBackups must keep surviving .old when target is missing: %v", err)
	}
	if err := ReplaceFilesWithBackup(tarOutDir, installDir, []string{"non-existent-first"}, 0o755, true); err == nil {
		t.Fatal("expected error for missing stage file")
	}
	if err := os.Remove(dstGUI); err != nil && !os.IsNotExist(err) {
		t.Fatalf("ensure dstGUI missing: %v", err)
	}
	if err := ReplaceFilesWithBackup(tarOutDir, installDir, []string{"librikit", "non-existent-second"}, 0o755, true); err == nil {
		t.Fatal("expected error when second file is missing")
	}
	recovered, err := os.ReadFile(dstGUI)
	if err != nil || string(recovered) != "rollback-baseline" {
		t.Fatalf("expected surviving .old backup to be restored to dstGUI, got %q (err=%v)", recovered, err)
	}

	// 4. 测试路径解析与清理辅助函数
	CleanupOldArtifacts()
	if exe, err := ResolveExecutablePath(); err != nil || exe == "" {
		t.Fatalf("ResolveExecutablePath failed: exe=%q err=%v", exe, err)
	}
	bundle, ok := ResolveMacAppBundlePath("/Applications/librikit.app/Contents/MacOS/librikit")
	if !ok || bundle != "/Applications/librikit.app" {
		t.Fatalf("unexpected bundle path: %q (ok=%v)", bundle, ok)
	}
	if backslashDir, ok := ResolveMacAppBundlePath(`/Users/alice/a\b/LibriKit.App/Contents/MacOS/librikit`); !ok || backslashDir != `/Users/alice/a\b/LibriKit.App` {
		t.Fatalf("expected literal backslash in POSIX directory to be preserved: %q (ok=%v)", backslashDir, ok)
	}
	for _, invalid := range []string{
		"/usr/local/bin/librikit",
		"/.app/Contents/MacOS/librikit",
		"/Applications/librikit.app/Contents/MacOS/librikit/",
		"LibriKit.app/Contents/MacOS/librikit",
		`\Applications\LibriKit.App\Contents\MacOS\librikit`,
	} {
		if _, ok := ResolveMacAppBundlePath(invalid); ok {
			t.Fatalf("expected ok=false for non-app-bundle path %q", invalid)
		}
	}

	if !CanInstallInPlace("darwin", "/Applications/librikit.app/Contents/MacOS/librikit", "") {
		t.Fatal("expected darwin .app bundle to support in-place self-update")
	}
	if CanInstallInPlace("darwin", "/usr/local/bin/librikit", "") {
		t.Fatal("expected bare darwin binary outside .app not to support in-place self-update")
	}
	if !CanInstallInPlace("windows", `C:\Program Files\LibriKit\librikit.exe`, "") {
		t.Fatal("expected windows exe to support in-place self-update")
	}
	if !CanInstallInPlace("linux", "/usr/local/bin/librikit", "") {
		t.Fatal("expected linux binary in /usr/local/bin to support in-place self-update")
	}
	for _, pkgManaged := range []string{"/usr/bin/librikit", "/snap/librikit/current/librikit", "/nix/store/hash-librikit/bin/librikit"} {
		if CanInstallInPlace("linux", pkgManaged, "") {
			t.Fatalf("expected package-managed linux path %q not to allow tar.gz in-place self-update", pkgManaged)
		}
	}
	if CanInstallInPlace("linux", "/tmp/.mount_librikit/usr/bin/librikit", "/home/user/LibriKit.AppImage") {
		t.Fatal("expected linux AppImage mount not to support tar.gz in-place self-update")
	}
	for _, blocked := range [][2]string{
		{"darwin", "/private/var/folders/xx/AppTranslocation/ABC/d/LibriKit.app/Contents/MacOS/librikit"},
		{"darwin", "/Volumes/LibriKit/LibriKit.app/Contents/MacOS/librikit"},
		{"linux", "/app/bin/librikit"},
		{"linux", "/home/linuxbrew/.linuxbrew/bin/librikit"},
	} {
		if CanInstallInPlace(blocked[0], blocked[1], "") {
			t.Fatalf("expected %s path %q not to allow in-place self-update", blocked[0], blocked[1])
		}
	}
}

func TestExtractZipTargetsRejectsSymlinkEntries(t *testing.T) {
	tmpDir := t.TempDir()
	zipPath := filepath.Join(tmpDir, "symlink.zip")
	buf := new(bytes.Buffer)
	zw := zip.NewWriter(buf)

	hdr := &zip.FileHeader{Name: "librikit.exe"}
	hdr.SetMode(os.ModeSymlink | 0o777)
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("/etc/passwd"))
	_ = zw.Close()

	if err := os.WriteFile(zipPath, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(tmpDir, "out")
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := ExtractZipTargets(zipPath, outDir, map[string]os.FileMode{"librikit.exe": 0o755}); err == nil {
		t.Fatal("expected ExtractZipTargets to reject symlink entry as missing regular file")
	}
	if _, err := os.Lstat(filepath.Join(outDir, "librikit.exe")); !os.IsNotExist(err) {
		t.Fatalf("symlink entry must not be extracted to output dir, err=%v", err)
	}
}
