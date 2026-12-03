package update

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

func TestResolvePOSIXInstallMode(t *testing.T) {
	cases := []struct {
		name        string
		goos        string
		exePath     string
		appImageEnv string
		flatpakEnv  string
		want        InstallMode
	}{
		{
			name:    "darwin_applications_bundle",
			goos:    "darwin",
			exePath: "/Applications/LibriKit.app/Contents/MacOS/librikit",
			want:    InstallModeInPlace,
		},
		{
			name:    "darwin_user_applications_bundle",
			goos:    "darwin",
			exePath: "/Users/alice/Applications/LibriKit.app/Contents/MacOS/librikit",
			want:    InstallModeInPlace,
		},
		{
			name:    "darwin_bare_binary",
			goos:    "darwin",
			exePath: "/usr/local/bin/librikit",
			want:    InstallModeUnsupported,
		},
		{
			name:    "darwin_dmg_volume",
			goos:    "darwin",
			exePath: "/Volumes/LibriKit/LibriKit.app/Contents/MacOS/librikit",
			want:    InstallModeUnsupported,
		},
		{
			name:    "darwin_app_translocation",
			goos:    "darwin",
			exePath: "/private/var/folders/xx/AppTranslocation/ABC/d/LibriKit.app/Contents/MacOS/librikit",
			want:    InstallModeUnsupported,
		},
		{
			name:    "linux_manual_usr_local",
			goos:    "linux",
			exePath: "/usr/local/bin/librikit",
			want:    InstallModeInPlace,
		},
		{
			name:    "linux_manual_opt",
			goos:    "linux",
			exePath: "/opt/librikit/librikit",
			want:    InstallModeInPlace,
		},
		{
			name:    "linux_deb_or_rpm",
			goos:    "linux",
			exePath: "/usr/bin/librikit",
			want:    InstallModeUnsupported,
		},
		{
			name:    "linux_snap",
			goos:    "linux",
			exePath: "/snap/librikit/current/librikit",
			want:    InstallModeUnsupported,
		},
		{
			name:    "linux_nix",
			goos:    "linux",
			exePath: "/nix/store/hash-librikit/bin/librikit",
			want:    InstallModeUnsupported,
		},
		{
			name:    "linux_flatpak_path",
			goos:    "linux",
			exePath: "/app/bin/librikit",
			want:    InstallModeUnsupported,
		},
		{
			name:       "linux_flatpak_env",
			goos:       "linux",
			exePath:    "/opt/librikit/librikit",
			flatpakEnv: "com.librikit.app",
			want:       InstallModeUnsupported,
		},
		{
			name:        "linux_appimage_env",
			goos:        "linux",
			exePath:     "/tmp/.mount_librikit/usr/local/bin/librikit",
			appImageEnv: "/home/alice/LibriKit.AppImage",
			want:        InstallModeUnsupported,
		},
		{
			name:    "linux_linuxbrew",
			goos:    "linux",
			exePath: "/home/linuxbrew/.linuxbrew/bin/librikit",
			want:    InstallModeUnsupported,
		},
		{
			name:    "windows_rejected_by_posix_resolver",
			goos:    "windows",
			exePath: `C:\Program Files\maybk\LibriKit\librikit.exe`,
			want:    InstallModeUnsupported,
		},
		{
			name:    "empty_path",
			goos:    "linux",
			exePath: "   ",
			want:    InstallModeUnsupported,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolvePOSIXInstallMode(tc.goos, tc.exePath, tc.appImageEnv, tc.flatpakEnv); got != tc.want {
				t.Fatalf("resolvePOSIXInstallMode(%q, %q) = %q, want %q", tc.goos, tc.exePath, got, tc.want)
			}
		})
	}
}

func TestResolveWindowsInstallMode(t *testing.T) {
	t.Run("scoop_path_short_circuits_all_probes", func(t *testing.T) {
		var markerCalls, uninstCalls, regCalls, writeCalls int
		got := resolveWindowsInstallMode(
			`C:\Users\alice\scoop\apps\librikit\current\librikit.exe`,
			windowsInstallProbe{
				hasScoopMarkerFiles:    func() bool { markerCalls++; return false },
				isUninstallExeRegular:  func() bool { uninstCalls++; return true },
				readUninstallLocations: func() []string { regCalls++; return []string{`C:\Users\alice\scoop\apps\librikit\current`} },
				isDirWritable:          func() bool { writeCalls++; return true },
			},
		)
		if got != InstallModeUnsupported {
			t.Fatalf("got %q, want %q", got, InstallModeUnsupported)
		}
		if markerCalls != 0 || uninstCalls != 0 || regCalls != 0 || writeCalls != 0 {
			t.Fatalf("expected Scoop path short-circuit, calls marker=%d uninst=%d reg=%d write=%d", markerCalls, uninstCalls, regCalls, writeCalls)
		}
	})

	t.Run("scoop_env_and_global_env_short_circuit", func(t *testing.T) {
		var writeCalls int
		got := resolveWindowsInstallMode(
			`D:\CustomTools\apps\librikit\0.1.2\librikit.exe`,
			windowsInstallProbe{
				scoopGlobalEnv: `D:\CustomTools\`,
				isDirWritable:  func() bool { writeCalls++; return true },
			},
		)
		if got != InstallModeUnsupported || writeCalls != 0 {
			t.Fatalf("got %q (writeCalls=%d), want unsupported with 0 write probes", got, writeCalls)
		}
	})

	t.Run("scoop_marker_files_short_circuit", func(t *testing.T) {
		var regCalls, writeCalls int
		got := resolveWindowsInstallMode(
			`D:\Portable\librikit\librikit.exe`,
			windowsInstallProbe{
				hasScoopMarkerFiles:    func() bool { return true },
				readUninstallLocations: func() []string { regCalls++; return nil },
				isDirWritable:          func() bool { writeCalls++; return true },
			},
		)
		if got != InstallModeUnsupported || regCalls != 0 || writeCalls != 0 {
			t.Fatalf("got %q (reg=%d write=%d), want unsupported with short-circuit", got, regCalls, writeCalls)
		}
	})

	t.Run("official_nsis_install_skips_write_probe", func(t *testing.T) {
		var uninstCalls, regCalls, writeCalls int
		got := resolveWindowsInstallMode(
			`\\?\C:\Program Files\maybk\LibriKit\librikit.exe`,
			windowsInstallProbe{
				hasScoopMarkerFiles:   func() bool { return false },
				isUninstallExeRegular: func() bool { uninstCalls++; return true },
				readUninstallLocations: func() []string {
					regCalls++
					return []string{`"C:\Program Files\maybk\LibriKit\"`}
				},
				isDirWritable: func() bool { writeCalls++; return false },
			},
		)
		if got != InstallModeWindowsInstaller {
			t.Fatalf("got %q, want %q", got, InstallModeWindowsInstaller)
		}
		if uninstCalls != 1 || regCalls != 1 || writeCalls != 0 {
			t.Fatalf("expected uninst=1 reg=1 write=0, got uninst=%d reg=%d write=%d", uninstCalls, regCalls, writeCalls)
		}
	})

	t.Run("copied_nsis_folder_falls_back_to_writable_portable", func(t *testing.T) {
		var writeCalls int
		got := resolveWindowsInstallMode(
			`E:\USB\LibriKit\librikit.exe`,
			windowsInstallProbe{
				hasScoopMarkerFiles:   func() bool { return false },
				isUninstallExeRegular: func() bool { return true },
				readUninstallLocations: func() []string {
					return []string{`C:\Program Files\maybk\LibriKit`}
				},
				isDirWritable: func() bool { writeCalls++; return true },
			},
		)
		if got != InstallModeInPlace || writeCalls != 1 {
			t.Fatalf("got %q (writeCalls=%d), want in_place with 1 write probe", got, writeCalls)
		}
	})

	t.Run("portable_without_uninstall_exe_skips_registry", func(t *testing.T) {
		var regCalls, writeCalls int
		got := resolveWindowsInstallMode(
			`D:\Tools\LibriKit\librikit.exe`,
			windowsInstallProbe{
				hasScoopMarkerFiles:    func() bool { return false },
				isUninstallExeRegular:  func() bool { return false },
				readUninstallLocations: func() []string { regCalls++; return nil },
				isDirWritable:          func() bool { writeCalls++; return true },
			},
		)
		if got != InstallModeInPlace || regCalls != 0 || writeCalls != 1 {
			t.Fatalf("got %q (reg=%d write=%d), want in_place with 0 reg calls and 1 write probe", got, regCalls, writeCalls)
		}
	})

	t.Run("readonly_portable_returns_unsupported", func(t *testing.T) {
		got := resolveWindowsInstallMode(
			`C:\Program Files\Custom\LibriKit\librikit.exe`,
			windowsInstallProbe{
				hasScoopMarkerFiles:   func() bool { return false },
				isUninstallExeRegular: func() bool { return false },
				isDirWritable:         func() bool { return false },
			},
		)
		if got != InstallModeUnsupported {
			t.Fatalf("got %q, want %q", got, InstallModeUnsupported)
		}
	})

	t.Run("empty_or_relative_exe_returns_unsupported", func(t *testing.T) {
		if got := resolveWindowsInstallMode("librikit.exe", windowsInstallProbe{}); got != InstallModeUnsupported {
			t.Fatalf("got %q, want unsupported", got)
		}
	})
}

func TestNormalizeWindowsPathAndInstallerArgs(t *testing.T) {
	normCases := [][2]string{
		{`"C:\Program Files\maybk\LibriKit\"`, "c:/program files/maybk/librikit"},
		{`\\?\C:\Program Files\maybk\LibriKit`, "c:/program files/maybk/librikit"},
		{`\\?\UNC\fileserver\share\LibriKit\`, "//fileserver/share/librikit"},
		{`C:\`, "c:/"},
		{`C:`, "c:/"},
		{`   `, ""},
	}
	for _, tc := range normCases {
		if got := normalizeWindowsPath(tc[0]); got != tc[1] {
			t.Fatalf("normalizeWindowsPath(%q) = %q, want %q", tc[0], got, tc[1])
		}
	}

	gotArgs, err := buildWindowsInstallerArgs(4321, `\\?\C:\Program Files\maybk\LibriKit\`)
	if err != nil {
		t.Fatalf("buildWindowsInstallerArgs: %v", err)
	}
	wantArgs := `/UPDATE /P /WAITPID=4321 /D=C:\Program Files\maybk\LibriKit`
	if gotArgs != wantArgs {
		t.Fatalf("got %q, want %q", gotArgs, wantArgs)
	}

	gotUNC, err := buildWindowsInstallerArgs(99, `\\?\UNC\server\share\LibriKit\`)
	if err != nil {
		t.Fatalf("buildWindowsInstallerArgs UNC: %v", err)
	}
	if gotUNC != `/UPDATE /P /WAITPID=99 /D=\\server\share\LibriKit` {
		t.Fatalf("got UNC args %q", gotUNC)
	}

	for _, bad := range []struct {
		pid int
		dir string
	}{
		{0, `C:\LibriKit`},
		{-1, `C:\LibriKit`},
		{100, ""},
		{100, `relative\LibriKit`},
		{100, `C:\Program Files\"LibriKit"`},
		{100, "C:\\LibriKit\n/S"},
		{100, "C:\\LibriKit\x00"},
	} {
		if _, err := buildWindowsInstallerArgs(bad.pid, bad.dir); err == nil {
			t.Fatalf("expected buildWindowsInstallerArgs(%d, %q) to fail", bad.pid, bad.dir)
		}
	}
}

func TestCleanStaleInstallerDirsAndMacStageSymlinkGuard(t *testing.T) {
	tempDir := t.TempDir()
	staleDir := filepath.Join(tempDir, installerTempDirPrefix+"abc123")
	if err := os.MkdirAll(staleDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staleDir, "librikit-0.2.0-windows-amd64-setup.exe"), []byte("exe"), 0o600); err != nil {
		t.Fatal(err)
	}
	unrelatedDir := filepath.Join(tempDir, "other-temp-dir")
	if err := os.MkdirAll(unrelatedDir, 0o700); err != nil {
		t.Fatal(err)
	}
	staleFile := filepath.Join(tempDir, installerTempDirPrefix+"plain-file")
	if err := os.WriteFile(staleFile, []byte("not-a-dir"), 0o600); err != nil {
		t.Fatal(err)
	}

	outsideVictim := t.TempDir()
	victimSentinel := filepath.Join(outsideVictim, "keep.txt")
	if err := os.WriteFile(victimSentinel, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	symlinkEntry := filepath.Join(tempDir, installerTempDirPrefix+"symlink-trap")
	symlinkCreated := false
	if runtime.GOOS != "windows" {
		if err := os.Symlink(outsideVictim, symlinkEntry); err == nil {
			symlinkCreated = true
		}
	}

	cleanStaleInstallerDirs(tempDir)

	if _, err := os.Stat(staleDir); !os.IsNotExist(err) {
		t.Fatalf("expected stale installer dir to be removed, err=%v", err)
	}
	if _, err := os.Stat(unrelatedDir); err != nil {
		t.Fatalf("unrelated dir must be preserved: %v", err)
	}
	if _, err := os.Stat(staleFile); err != nil {
		t.Fatalf("plain file with prefix must not be deleted: %v", err)
	}
	if symlinkCreated {
		if _, err := os.Lstat(symlinkEntry); err != nil {
			t.Fatalf("symlink entry must not be removed or traversed: %v", err)
		}
		if _, err := os.Stat(victimSentinel); err != nil {
			t.Fatalf("symlink target contents must remain untouched: %v", err)
		}
	}

	if runtime.GOOS != "windows" {
		appsDir := t.TempDir()
		bundlePath := filepath.Join(appsDir, "LibriKit.app")
		if err := os.MkdirAll(bundlePath, 0o755); err != nil {
			t.Fatal(err)
		}
		realStage := filepath.Join(appsDir, ".LibriKit.app.stage-real")
		if err := os.MkdirAll(realStage, 0o755); err != nil {
			t.Fatal(err)
		}
		linkStage := filepath.Join(appsDir, ".LibriKit.app.stage-link")
		if err := os.Symlink(outsideVictim, linkStage); err != nil {
			t.Fatal(err)
		}

		CleanMacBundleArtifacts(bundlePath)
		if _, err := os.Stat(realStage); !os.IsNotExist(err) {
			t.Fatalf("expected real stage dir to be removed, err=%v", err)
		}
		if _, err := os.Lstat(linkStage); err != nil {
			t.Fatalf("expected symlink stage entry to be skipped, err=%v", err)
		}
		if _, err := os.Stat(victimSentinel); err != nil {
			t.Fatalf("expected symlink target to remain intact: %v", err)
		}
	}
}

func TestCheckerInstallModeAssetSelectionAndUnsupportedSkipsChecksums(t *testing.T) {
	setupSum := strings.Repeat("1", 64)
	zipSum := strings.Repeat("2", 64)
	var sumsCalls atomic.Int32

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/latest":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{
				"tag_name": "v0.3.0",
				"html_url": "https://github.com/maybk/librikit/releases/tag/v0.3.0",
				"assets": [
					{
						"name": "librikit-0.3.0-windows-amd64-setup.exe",
						"browser_download_url": "https://github.com/maybk/librikit/releases/download/v0.3.0/librikit-0.3.0-windows-amd64-setup.exe",
						"size": 9000000
					},
					{
						"name": "librikit-0.3.0-windows-amd64.zip",
						"browser_download_url": "https://github.com/maybk/librikit/releases/download/v0.3.0/librikit-0.3.0-windows-amd64.zip",
						"size": 8000000
					},
					{
						"name": "SHA256SUMS.txt",
						"browser_download_url": "%s/maybk/librikit/releases/download/v0.3.0/SHA256SUMS.txt",
						"size": 256
					}
				]
			}`, srv.URL)
		case "/api/rate-limited":
			w.WriteHeader(http.StatusForbidden)
		case "/maybk/librikit/releases/latest":
			http.Redirect(w, r, srv.URL+"/maybk/librikit/releases/tag/v0.3.0", http.StatusFound)
		case "/maybk/librikit/releases/download/v0.3.0/SHA256SUMS.txt":
			sumsCalls.Add(1)
			_, _ = fmt.Fprintf(w, "%s  librikit-0.3.0-windows-amd64-setup.exe\n%s  librikit-0.3.0-windows-amd64.zip\n", setupSum, zipSum)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	allowAssets := WithAssetURLValidator(func(rawURL, _, _ string) bool {
		return strings.HasPrefix(rawURL, "https://github.com/maybk/librikit/releases/download/") ||
			strings.HasPrefix(rawURL, srv.URL+"/")
	})

	// 1. InstallModeUnsupported 必须跳过 SHA256SUMS.txt 请求并禁用自更新。
	unsupported := NewChecker(
		"0.2.0",
		WithHTTPClient(srv.Client()),
		WithReleaseURLs(srv.URL+"/api/latest"),
		WithPlatform("windows", "amd64"),
		WithInstallMode(InstallModeUnsupported),
		allowAssets,
	)
	infoUnsupported, err := unsupported.Check(context.Background())
	if err != nil {
		t.Fatalf("unsupported Check: %v", err)
	}
	if !infoUnsupported.HasUpdate || infoUnsupported.CanSelfUpdate || infoUnsupported.AssetName != "" || sumsCalls.Load() != 0 {
		t.Fatalf("unexpected unsupported info=%+v sumsCalls=%d", infoUnsupported, sumsCalls.Load())
	}

	// 2. InstallModeWindowsInstaller 必须选择 setup.exe（API 路径）。
	installerChecker := NewChecker(
		"0.2.0",
		WithHTTPClient(srv.Client()),
		WithReleaseURLs(srv.URL+"/api/latest"),
		WithPlatform("windows", "amd64"),
		WithInstallMode(InstallModeWindowsInstaller),
		allowAssets,
	)
	infoInstaller, err := installerChecker.Check(context.Background())
	if err != nil {
		t.Fatalf("installer Check: %v", err)
	}
	if !infoInstaller.CanSelfUpdate || infoInstaller.AssetName != "librikit-0.3.0-windows-amd64-setup.exe" || infoInstaller.AssetSHA256 != setupSum {
		t.Fatalf("unexpected installer info: %+v", infoInstaller)
	}

	// 3. InstallModeWindowsInstaller 走 302 降级同样选择 setup.exe。
	redirectInstaller := NewChecker(
		"0.2.0",
		WithHTTPClient(srv.Client()),
		WithReleaseURLs(srv.URL+"/api/rate-limited"),
		WithReleaseLatestURL(srv.URL+"/maybk/librikit/releases/latest", srv.URL+"/maybk/librikit/releases/download"),
		WithReleaseURLValidator(func(rawURL, tag string) bool {
			return rawURL == srv.URL+"/maybk/librikit/releases/tag/"+tag
		}),
		WithAssetURLValidator(func(rawURL, tag, name string) bool {
			return rawURL == srv.URL+"/maybk/librikit/releases/download/"+tag+"/"+name
		}),
		WithPlatform("windows", "amd64"),
		WithInstallMode(InstallModeWindowsInstaller),
	)
	infoRedirect, err := redirectInstaller.Check(context.Background())
	if err != nil {
		t.Fatalf("redirect installer Check: %v", err)
	}
	if !infoRedirect.CanSelfUpdate || infoRedirect.AssetName != "librikit-0.3.0-windows-amd64-setup.exe" || infoRedirect.AssetSHA256 != setupSum {
		t.Fatalf("unexpected redirect installer info: %+v", infoRedirect)
	}
}
