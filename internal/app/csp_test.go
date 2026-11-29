package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWithSecurityHeadersProductionAndDevModes(t *testing.T) {
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	t.Run("production mode restricts connect-src to self and wails", func(t *testing.T) {
		rec := httptest.NewRecorder()
		WithSecurityHeadersFor(true, nil)(okHandler).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/index.html", nil))

		csp := rec.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "script-src 'self' wails:") || strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
			t.Fatalf("unexpected script-src in production CSP: %q", csp)
		}
		if !strings.Contains(csp, "connect-src 'self' wails:;") {
			t.Fatalf("expected strict connect-src in production CSP, got %q", csp)
		}
		for _, forbidden := range []string{"ws:", "localhost", "127.0.0.1"} {
			if strings.Contains(csp, forbidden) {
				t.Fatalf("production CSP must not contain %q: %q", forbidden, csp)
			}
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
		}
	})

	t.Run("dev mode allows local HMR connections while keeping script-src strict", func(t *testing.T) {
		rec := httptest.NewRecorder()
		WithSecurityHeadersFor(false, nil)(okHandler).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/index.html", nil))

		csp := rec.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "script-src 'self' wails:") {
			t.Fatalf("unexpected script-src in dev CSP: %q", csp)
		}
		if !strings.Contains(csp, "ws:") || !strings.Contains(csp, "http://localhost:*") {
			t.Fatalf("expected dev CSP to allow local HMR connections, got %q", csp)
		}
	})

	t.Run("default middleware matches active build tag", func(t *testing.T) {
		rec := httptest.NewRecorder()
		WithSecurityHeaders(nil)(okHandler).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/index.html", nil))

		if got, want := rec.Header().Get("Content-Security-Policy"), ContentSecurityPolicy(); got != want {
			t.Fatalf("CSP = %q, want %q", got, want)
		}
	})
}
