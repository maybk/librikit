package update

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestCheckerFallbackAndValidation(t *testing.T) {
	var proxyCalls, directCalls atomic.Int32

	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := proxyCalls.Add(1)
		if n == 1 {
			// 第一次模拟加速源返回恶意钓鱼跳转地址，应被拒绝并触发回退。
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"tag_name":"v0.2.0","html_url":"https://evil.example.com/maybk/librikit/releases/tag/v0.2.0"}`))
			return
		}
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer proxySrv.Close()

	directSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		directCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v0.1.1","html_url":"https://github.com/maybk/librikit/releases/tag/v0.1.1","body":"### 修复\n- 优化章节识别准确度"}`))
	}))
	defer directSrv.Close()

	checker := NewChecker(
		"0.1.0",
		WithHTTPClient(directSrv.Client()),
		WithReleaseURLs(proxySrv.URL, directSrv.URL),
	)

	got, err := checker.Check(context.Background())
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if !got.HasUpdate || got.CurrentVersion != "0.1.0" || got.LatestVersion != "0.1.1" {
		t.Fatalf("unexpected ReleaseInfo: %+v", got)
	}
	if got.ReleaseURL != "https://github.com/maybk/librikit/releases/tag/v0.1.1" {
		t.Fatalf("unexpected ReleaseURL: %q", got.ReleaseURL)
	}
	if proxyCalls.Load() != 1 || directCalls.Load() != 1 {
		t.Fatalf("expected proxy=1 and direct=1 calls, got proxy=%d direct=%d", proxyCalls.Load(), directCalls.Load())
	}

	// 当前版本已是最新时，HasUpdate 应为 false。
	checkerUpToDate := NewChecker(
		"0.1.1",
		WithHTTPClient(directSrv.Client()),
		WithReleaseURLs(directSrv.URL),
	)
	upToDate, err := checkerUpToDate.Check(context.Background())
	if err != nil {
		t.Fatalf("Check up-to-date failed: %v", err)
	}
	if upToDate.HasUpdate || upToDate.LatestVersion != "0.1.1" {
		t.Fatalf("expected HasUpdate=false, got %+v", upToDate)
	}
}

func TestVersionAndReleaseURLHelpers(t *testing.T) {
	if !IsNewerVersion("0.1.0", "0.1.1") {
		t.Fatal("expected 0.1.1 > 0.1.0")
	}
	if !IsNewerVersion("0.1.0-rc.1", "0.1.0") {
		t.Fatal("expected stable 0.1.0 > prerelease 0.1.0-rc.1")
	}
	if IsNewerVersion("0.1.0", "0.1.0-rc.1") {
		t.Fatal("expected prerelease 0.1.0-rc.1 not newer than stable 0.1.0")
	}
	if IsNewerVersion("0.2.0", "0.1.9") {
		t.Fatal("expected 0.1.9 not newer than 0.2.0")
	}

	if !IsValidReleaseURL("https://github.com/maybk/librikit/releases/tag/v0.1.1", "v0.1.1") {
		t.Fatal("expected valid release URL to pass")
	}
	invalidURLs := []string{
		"http://github.com/maybk/librikit/releases/tag/v0.1.1",
		"https://github.com/other/librikit/releases/tag/v0.1.1",
		"https://github.com/maybk/librikit/releases/tag/v0.1.2",
		"https://github.com/maybk/librikit/releases/tag/v0.1.1?redirect=1",
		"https://github.com/maybk/librikit/releases/tag/v0.1.1#frag",
	}
	for _, u := range invalidURLs {
		if IsValidReleaseURL(u, "v0.1.1") {
			t.Fatalf("expected invalid release URL %q to be rejected", u)
		}
	}

	validAssetURL := "https://github.com/maybk/librikit/releases/download/v0.2.1/librikit-0.2.1-macos-arm64.dmg"
	if !IsValidAssetDownloadURL(validAssetURL, "v0.2.1", "librikit-0.2.1-macos-arm64.dmg") {
		t.Fatal("expected valid asset download URL to pass")
	}
	invalidAssetURLs := []string{
		"http://github.com/maybk/librikit/releases/download/v0.2.1/librikit-0.2.1-macos-arm64.dmg",
		"https://evil.com/maybk/librikit/releases/download/v0.2.1/librikit-0.2.1-macos-arm64.dmg",
		"https://github.com/maybk/librikit/releases/download/v0.2.0/librikit-0.2.1-macos-arm64.dmg",
		"https://github.com/maybk/librikit/releases/download/v0.2.1/other.dmg",
		validAssetURL + "?token=1",
	}
	for _, u := range invalidAssetURLs {
		if IsValidAssetDownloadURL(u, "v0.2.1", "librikit-0.2.1-macos-arm64.dmg") {
			t.Fatalf("expected invalid asset download URL %q to be rejected", u)
		}
	}

	if got := ExpectedAssetNames("0.2.1", "darwin", "amd64"); len(got) != 2 || got[0] != "librikit-0.2.1-macos-amd64.dmg" {
		t.Fatalf("unexpected darwin amd64 asset names: %v", got)
	}
	if got := ExpectedAssetNames("0.2.1", "windows", "arm64"); len(got) != 1 || got[0] != "librikit-0.2.1-windows-arm64.zip" {
		t.Fatalf("unexpected windows arm64 asset names: %v", got)
	}
	if got := ExpectedAssetNames("0.2.1", "linux", "arm64"); len(got) != 1 || got[0] != "librikit-0.2.1-linux-arm64.tar.gz" {
		t.Fatalf("unexpected linux arm64 asset names: %v", got)
	}
	if got := ExpectedAssetNames("0.2.1", "freebsd", "amd64"); got != nil {
		t.Fatalf("expected nil for unsupported platform, got %v", got)
	}

	sum := strings.Repeat("d", 64)
	if got, ok := ParseSHA256Digest("SHA256:" + strings.ToUpper(sum)); !ok || got != sum {
		t.Fatalf("unexpected ParseSHA256Digest: %q (ok=%v)", got, ok)
	}
	if got, ok := ParseSHA256Digest("invalid"); ok || got != "" {
		t.Fatalf("expected empty digest for invalid input, got %q (ok=%v)", got, ok)
	}
	if got, ok := ParseSHA256Sums("# comment\n"+sum+" *pkg.zip\n", "pkg.zip"); !ok || got != sum {
		t.Fatalf("unexpected ParseSHA256Sums: %q (ok=%v)", got, ok)
	}
}

func TestCheckerResolvesPlatformAssetsAndSHA256SumsFallback(t *testing.T) {
	dmgSum := strings.Repeat("a", 64)
	winSum := strings.Repeat("b", 64)
	linuxSum := strings.Repeat("c", 64)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/maybk/librikit/releases/download/v0.2.1/SHA256SUMS.txt" {
			_, _ = fmt.Fprintf(w, "%s  librikit-0.2.1-linux-amd64.tar.gz\n", linuxSum)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{
			"tag_name": "v0.2.1",
			"html_url": "https://github.com/maybk/librikit/releases/tag/v0.2.1",
			"assets": [
				{
					"name": "librikit-0.2.1-macos-arm64.dmg",
					"browser_download_url": "https://github.com/maybk/librikit/releases/download/v0.2.1/librikit-0.2.1-macos-arm64.dmg",
					"size": 9175575,
					"digest": "sha256:%s"
				},
				{
					"name": "librikit-0.2.1-windows-amd64.zip",
					"browser_download_url": "https://github.com/maybk/librikit/releases/download/v0.2.1/librikit-0.2.1-windows-amd64.zip",
					"size": 7824646,
					"digest": "sha256:%s"
				},
				{
					"name": "librikit-0.2.1-linux-amd64.tar.gz",
					"browser_download_url": "https://github.com/maybk/librikit/releases/download/v0.2.1/librikit-0.2.1-linux-amd64.tar.gz",
					"size": 7683232,
					"digest": ""
				},
				{
					"name": "SHA256SUMS.txt",
					"browser_download_url": "%s/maybk/librikit/releases/download/v0.2.1/SHA256SUMS.txt",
					"size": 128
				}
			]
		}`, dmgSum, winSum, srv.URL)
	}))
	defer srv.Close()

	allowTestAssets := WithAssetURLValidator(func(rawURL, _, _ string) bool {
		return strings.HasPrefix(rawURL, "https://github.com/maybk/librikit/releases/download/") ||
			strings.HasPrefix(rawURL, srv.URL+"/")
	})

	macChecker := NewChecker(
		"0.2.0",
		WithHTTPClient(srv.Client()),
		WithReleaseURLs(srv.URL),
		WithPlatform("darwin", "arm64"),
		allowTestAssets,
	)
	macInfo, err := macChecker.Check(context.Background())
	if err != nil {
		t.Fatalf("mac Check failed: %v", err)
	}
	if !macInfo.CanSelfUpdate || macInfo.AssetName != "librikit-0.2.1-macos-arm64.dmg" || macInfo.AssetSHA256 != dmgSum {
		t.Fatalf("unexpected macInfo: %+v", macInfo)
	}

	winChecker := NewChecker(
		"0.2.0",
		WithHTTPClient(srv.Client()),
		WithReleaseURLs(srv.URL),
		WithPlatform("windows", "amd64"),
		allowTestAssets,
	)
	winInfo, err := winChecker.Check(context.Background())
	if err != nil {
		t.Fatalf("win Check failed: %v", err)
	}
	if !winInfo.CanSelfUpdate || winInfo.AssetName != "librikit-0.2.1-windows-amd64.zip" || winInfo.AssetSHA256 != winSum {
		t.Fatalf("unexpected winInfo: %+v", winInfo)
	}

	linuxChecker := NewChecker(
		"0.2.0",
		WithHTTPClient(srv.Client()),
		WithReleaseURLs(srv.URL),
		WithPlatform("linux", "amd64"),
		allowTestAssets,
	)
	linuxInfo, err := linuxChecker.Check(context.Background())
	if err != nil {
		t.Fatalf("linux Check failed: %v", err)
	}
	if !linuxInfo.CanSelfUpdate || linuxInfo.AssetName != "librikit-0.2.1-linux-amd64.tar.gz" || linuxInfo.AssetSHA256 != linuxSum {
		t.Fatalf("unexpected linuxInfo (SHA256SUMS fallback): %+v", linuxInfo)
	}
}

func TestCheckerUsesOfficialMetadata(t *testing.T) {
	checker := NewChecker("0.1.0")
	urls := checker.effectiveReleaseURLs()
	if len(urls) != 1 || urls[0] != defaultReleaseDirectAPIURL {
		t.Fatalf("expected only official release metadata, got %v", urls)
	}
}

func TestCheckerChecksumDoesNotUseDownloadMirror(t *testing.T) {
	var mirrorCalls atomic.Int32
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mirrorCalls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer mirror.Close()
	sum := strings.Repeat("e", 64)
	official := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, "%s  package.zip\n", sum)
	}))
	defer official.Close()
	checker := NewChecker("0.1.0", WithHTTPClient(official.Client()), WithProxyPrefix(mirror.URL+"/"))
	got, ok := checker.fetchChecksumFromSumsAsset(context.Background(), official.URL, "package.zip")
	if !ok || got != sum || mirrorCalls.Load() != 0 {
		t.Fatalf("checksum=%q ok=%v mirror requests=%d", got, ok, mirrorCalls.Load())
	}
	// 官方摘要不可用时禁止回退到镜像提供的摘要。
	official.Close()
	if _, ok := checker.fetchChecksumFromSumsAsset(context.Background(), official.URL, "package.zip"); ok || mirrorCalls.Load() != 0 {
		t.Fatal("unavailable official checksum fell back to mirror")
	}
}

func TestCheckerReturnsStructuredNoPublishedReleaseOn404(t *testing.T) {
	notFoundSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer notFoundSrv.Close()

	checker := NewChecker(
		"0.1.0",
		WithHTTPClient(notFoundSrv.Client()),
		WithReleaseURLs(notFoundSrv.URL),
	)
	info, err := checker.Check(context.Background())
	if err != nil {
		t.Fatalf("404 no published release must not return error, got %v", err)
	}
	if info.HasUpdate || !info.NoPublishedRelease || info.CurrentVersion != "0.1.0" {
		t.Fatalf("unexpected ReleaseInfo on 404: %+v", info)
	}

	// 若主源 404 而备用源返回有效发布，仍应正常回退命中发布。
	validSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v0.2.0","html_url":"https://github.com/maybk/librikit/releases/tag/v0.2.0"}`))
	}))
	defer validSrv.Close()
	fallbackChecker := NewChecker(
		"0.1.0",
		WithHTTPClient(validSrv.Client()),
		WithReleaseURLs(notFoundSrv.URL, validSrv.URL),
	)
	got, err := fallbackChecker.Check(context.Background())
	if err != nil || !got.HasUpdate || got.NoPublishedRelease || got.LatestVersion != "0.2.0" {
		t.Fatalf("fallback Check = (%+v, %v), want HasUpdate=true v0.2.0", got, err)
	}
}

func TestCheckerFallsBackAfterSourceDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/slow":
				<-r.Context().Done()
			case "/fallback":
				_, _ = io.WriteString(w, `{"tag_name":"v0.2.0","html_url":"https://github.com/maybk/librikit/releases/tag/v0.2.0"}`)
			default:
				http.NotFound(w, r)
			}
		}))
		checker := NewChecker("0.1.0",
			WithHTTPClient(server.Client()),
			WithReleaseURLs(server.URL+"/slow", server.URL+"/fallback"),
		)

		start := time.Now()
		info, err := checker.Check(t.Context())
		if err != nil || !info.HasUpdate || info.LatestVersion != "0.2.0" {
			t.Fatalf("Check after source timeout = %+v, %v", info, err)
		}
		if elapsed := time.Since(start); elapsed != perSourceCheckTimeout {
			t.Fatalf("fallback after %v, want %v", elapsed, perSourceCheckTimeout)
		}
	})
}
