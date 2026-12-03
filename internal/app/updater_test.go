package app

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"

	"librikit/internal/service"
	"librikit/internal/settings"
	"librikit/internal/update"
)

func TestUpdaterWiresProgressAndApplyFlow(t *testing.T) {
	root := t.TempDir()
	svc := service.New(root, "0.1.0", settings.NewStore(root))

	payload := []byte("synthetic librikit archive")
	sum := sha256.Sum256(payload)
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".zip") {
			_, _ = w.Write(payload)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"tag_name":"v0.2.0","html_url":"https://github.com/maybk/librikit/releases/tag/v0.2.0","assets":[{"name":"librikit-0.2.0-windows-amd64.zip","browser_download_url":"%s/librikit-0.2.0-windows-amd64.zip","size":%d,"digest":"sha256:%x"}]}`, server.URL, len(payload), sum)
	}))
	defer server.Close()

	restartingCalled := false
	checker := newUpdater("0.1.0", svc, func() *application.App { return nil }, func() {
		restartingCalled = true
	})
	installed := false
	for _, option := range []update.Option{
		update.WithInstallMode(update.InstallModeInPlace),
		update.WithHTTPClient(server.Client()),
		update.WithReleaseURLs(server.URL),
		update.WithProxyPrefix(""),
		update.WithPlatform("windows", "amd64"),
		update.WithAssetURLValidator(func(rawURL, _, _ string) bool { return strings.HasPrefix(rawURL, server.URL+"/") }),
		update.WithApplier(func(context.Context, string, update.ProgressFunc) (func() error, error) {
			installed = true
			return func() error { return nil }, nil
		}),
	} {
		option(checker)
	}
	if err := checker.ApplyAndRestart(context.Background()); err != nil {
		t.Fatalf("checker.ApplyAndRestart: %v", err)
	}
	if !installed || !restartingCalled {
		t.Fatalf("expected applier and onRestarting to be invoked: installed=%v restarting=%v", installed, restartingCalled)
	}
}
