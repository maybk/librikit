package update

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCheckerStateMachineSingleFlightAndNoReleasePrecedence(t *testing.T) {
	var hits atomic.Int32
	gate := make(chan struct{})
	mode := atomic.Int32{} // 0: available, 1: 404 noRelease, 2: 500 failed, 3: upToDate

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch mode.Load() {
		case 0:
			<-gate
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"tag_name":"v0.2.0","html_url":"https://github.com/maybk/librikit/releases/tag/v0.2.0","assets":[]}`)
		case 1:
			w.WriteHeader(http.StatusNotFound)
		case 2:
			w.WriteHeader(http.StatusInternalServerError)
		case 3:
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"tag_name":"v0.1.0","html_url":"https://github.com/maybk/librikit/releases/tag/v0.1.0","assets":[]}`)
		}
	}))
	defer srv.Close()

	var (
		mu       sync.Mutex
		observed []State
	)
	checker := NewChecker(
		"0.1.0",
		WithHTTPClient(srv.Client()),
		WithReleaseURLs(srv.URL),
		WithStateListener(func(st State) {
			mu.Lock()
			observed = append(observed, st)
			mu.Unlock()
		}),
	)

	if init := checker.State(); init.Phase != PhaseIdle || init.Revision != 0 {
		t.Fatalf("initial state = %+v, want idle rev 0", init)
	}

	// 并发 Check 合并为单飞请求
	var wg sync.WaitGroup
	errs := make([]error, 2)
	infos := make([]ReleaseInfo, 2)
	for i := range 2 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			infos[idx], errs[idx] = checker.Check(context.Background())
		}(i)
	}
	deadline := time.Now().Add(2 * time.Second)
	for checker.State().Phase != PhaseChecking && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if checker.State().Phase != PhaseChecking {
		t.Fatalf("expected checking phase while request in flight, got %+v", checker.State())
	}
	close(gate)
	wg.Wait()

	if hits.Load() != 1 {
		t.Fatalf("single-flight hits = %d, want 1", hits.Load())
	}
	for i := range 2 {
		if errs[i] != nil || !infos[i].HasUpdate || infos[i].LatestVersion != "0.2.0" {
			t.Fatalf("caller %d got info=%+v err=%v", i, infos[i], errs[i])
		}
	}
	if st := checker.State(); st.Phase != PhaseAvailable || st.Info == nil || st.Info.LatestVersion != "0.2.0" {
		t.Fatalf("after available check = %+v", st)
	}

	// 新建检查器验证 404 noRelease -> 500 failed（优先级高于旧 noRelease）-> 200 upToDate
	checker2 := NewChecker("0.1.0", WithHTTPClient(srv.Client()), WithReleaseURLs(srv.URL))
	mode.Store(1)
	noRel, err := checker2.Check(context.Background())
	if err != nil || !noRel.NoPublishedRelease || noRel.HasUpdate || noRel.LatestVersion != "" {
		t.Fatalf("noRelease check got info=%+v err=%v", noRel, err)
	}
	if st := checker2.State(); st.Phase != PhaseNoRelease {
		t.Fatalf("expected PhaseNoRelease, got %+v", st)
	}

	mode.Store(2)
	if _, err := checker2.Check(context.Background()); err == nil {
		t.Fatal("expected failed check error")
	}
	if st := checker2.State(); st.Phase != PhaseFailed || st.Error == "" {
		t.Fatalf("expected PhaseFailed after network error, got %+v", st)
	}

	mode.Store(3)
	upToDate, err := checker2.Check(context.Background())
	if err != nil || upToDate.HasUpdate || upToDate.NoPublishedRelease {
		t.Fatalf("upToDate check got info=%+v err=%v", upToDate, err)
	}
	if st := checker2.State(); st.Phase != PhaseUpToDate {
		t.Fatalf("expected PhaseUpToDate, got %+v", st)
	}

	// 校验单调递增 Revision
	mu.Lock()
	defer mu.Unlock()
	if len(observed) < 2 {
		t.Fatalf("expected at least 2 state transitions, got %d", len(observed))
	}
	for i := 1; i < len(observed); i++ {
		if observed[i].Revision <= observed[i-1].Revision {
			t.Fatalf("non-monotonic revision: %+v -> %+v", observed[i-1], observed[i])
		}
	}
}

func TestPrepareQuitCancelsDownloadBlocksNewWorkAndResumes(t *testing.T) {
	payload := []byte("chunked-update-payload")
	sum := sha256.Sum256(payload)
	downloadStarted := make(chan struct{})
	downloadReleased := make(chan struct{})

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".zip") {
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(payload[:4])
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
			select {
			case <-downloadStarted:
			default:
				close(downloadStarted)
			}
			select {
			case <-r.Context().Done():
			case <-downloadReleased:
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"tag_name":"v0.2.0","html_url":"https://github.com/maybk/librikit/releases/tag/v0.2.0","assets":[{"name":"librikit-0.2.0-windows-amd64.zip","browser_download_url":"%s/librikit-0.2.0-windows-amd64.zip","size":%d,"digest":"sha256:%x"}]}`, srv.URL, len(payload), sum)
	}))
	defer func() {
		close(downloadReleased)
		srv.Close()
	}()

	checker := NewChecker(
		"0.1.0",
		WithHTTPClient(srv.Client()),
		WithReleaseURLs(srv.URL),
		WithProxyPrefix(""),
		WithPlatform("windows", "amd64"),
		WithSelfUpdateCapable(true),
		WithAssetURLValidator(func(rawURL, _, _ string) bool {
			return strings.HasPrefix(rawURL, srv.URL+"/")
		}),
	)

	if _, err := checker.Check(context.Background()); err != nil {
		t.Fatalf("Check: %v", err)
	}

	dlErrCh := make(chan error, 1)
	go func() {
		_, err := checker.Download(context.Background(), nil)
		dlErrCh <- err
	}()

	select {
	case <-downloadStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("download did not start in time")
	}

	if !checker.State().Phase.IsLocked() {
		t.Fatalf("expected locked phase during download, got %+v", checker.State())
	}

	resume, err := checker.PrepareQuit(context.Background())
	if err != nil {
		t.Fatalf("PrepareQuit: %v", err)
	}
	select {
	case dlErr := <-dlErrCh:
		if !errors.Is(dlErr, ErrUpdateCancelled) {
			t.Fatalf("expected ErrUpdateCancelled after PrepareQuit, got %v", dlErr)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("download goroutine did not exit after PrepareQuit")
	}

	if checker.HasStagedUpdate() {
		t.Fatal("cancelled download must not retain staged archive")
	}
	if _, err := checker.Download(context.Background(), nil); !errors.Is(err, ErrUpdateInProgress) {
		t.Fatalf("Download during closing must return ErrUpdateInProgress, got %v", err)
	}
	if _, err := checker.PrepareQuit(context.Background()); !errors.Is(err, ErrUpdateInProgress) {
		t.Fatalf("reentrant PrepareQuit must return ErrUpdateInProgress, got %v", err)
	}

	// 上层退出失败调用 resume() 后应恢复可下载状态
	resume()
	if checker.State().Phase != PhaseAvailable {
		t.Fatalf("expected PhaseAvailable after resume, got %+v", checker.State())
	}
}
