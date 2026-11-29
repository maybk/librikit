package update

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUpdateTransactionRetainsExclusionThroughRestartAndReleasesOnFailure(t *testing.T) {
	payload := []byte("isolated update fixture")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(payload) }))
	defer server.Close()
	prepared, finishes, handoff := 0, 0, false
	failure := errors.New("isolated restart failure")
	var checker *Checker
	checker = NewChecker("0.1.0", WithProxyPrefix(""),
		WithHTTPClient(server.Client()), WithAssetURLValidator(func(string, string, string) bool { return true }),
		WithPreUpdateHook(func(context.Context) error { prepared++; return nil }),
		WithUpdateFinishedHook(func(restarting bool) { finishes++; handoff = restarting }),
		WithApplier(func(context.Context, string, ProgressFunc) (func() error, error) {
			return func() error {
				if _, err := checker.Apply(context.Background(), nil); !errors.Is(err, ErrUpdateInProgress) {
					t.Errorf("update gate released before restart: %v", err)
				}
				return failure
			}, nil
		}),
	)
	checker.cachedInfo = &ReleaseInfo{HasUpdate: true, CanSelfUpdate: true, LatestVersion: "0.2.0", AssetName: "fixture.zip", AssetURL: server.URL, AssetSHA256: fmt.Sprintf("%x", sha256.Sum256(payload))}
	if err := checker.ApplyAndRestart(context.Background()); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if prepared != 1 || finishes != 1 || handoff {
		t.Fatalf("failure completion: prepare=%d, finish=%d, handoff=%v", prepared, finishes, handoff)
	}
	failure = nil
	if err := checker.ApplyAndRestart(context.Background()); err != nil {
		t.Fatal(err)
	}
	if finishes != 2 || !handoff {
		t.Fatal("successful handoff not reported")
	}
}
