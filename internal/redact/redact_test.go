package redact

import (
	"strings"
	"testing"
)

func TestTextRedactsURIsJSONQuotedSlogAndHeaders(t *testing.T) {
	cases := []struct {
		name      string
		in        string
		forbidden []string
		wantSub   string
	}{
		{
			name:      "proxy_uri",
			in:        "dial socks5h://alice:s3cr3t%40pass@proxy.example.com:1080 failed",
			forbidden: []string{"s3cr3t%40pass"},
			wantSub:   "socks5h://alice:******@proxy.example.com:1080",
		},
		{
			name:      "socks_and_socks5s_uris",
			in:        "import socks://bob:hunter2@1.2.3.4:1080 and socks5s://carol:pa$$word@5.6.7.8:1081",
			forbidden: []string{"hunter2", "pa$$word"},
			wantSub:   "socks5s://carol:******@5.6.7.8:1081",
		},
		{
			name:      "quoted_slog_with_spaces_and_escapes",
			in:        `level=INFO msg="dial failed" proxy_password="my super \"secret\" pass" host=1.2.3.4`,
			forbidden: []string{"my super", "secret\" pass"},
			wantSub:   `proxy_password="******" host=1.2.3.4`,
		},
		{
			name:      "unclosed_quoted_secret",
			in:        `level=ERROR token="truncated secret with spaces`,
			forbidden: []string{"truncated secret"},
			wantSub:   `token="******"`,
		},
		{
			name:      "nested_json_payload",
			in:        `{"node":{"host":"1.2.3.4","password":"json secret value","auth":{"api_key":"k-live-999"}}}`,
			forbidden: []string{"json secret value", "k-live-999"},
			wantSub:   `"password":"******"`,
		},
		{
			name:      "authorization_and_cookie_headers",
			in:        "Proxy-Authorization: Basic dXNlcjpwYXNz\nAuthorization: Bearer eyJhbGciOiJIUzI1NiJ9.payload.sig\nCookie: sid=abc123; csrf=xyz987",
			forbidden: []string{"dXNlcjpwYXNz", "eyJhbGciOiJIUzI1NiJ9", "abc123", "xyz987"},
			wantSub:   "Authorization: ******",
		},
		{
			name:      "standalone_ini_assignment_with_spaces",
			in:        "passphrase = correct horse battery staple",
			forbidden: []string{"correct", "staple"},
			wantSub:   "passphrase = ******",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Text(tc.in)
			for _, secret := range tc.forbidden {
				if strings.Contains(got, secret) {
					t.Fatalf("Text(%q) leaked %q: %s", tc.in, secret, got)
				}
			}
			if tc.wantSub != "" && !strings.Contains(got, tc.wantSub) {
				t.Fatalf("Text(%q) = %q, missing %q", tc.in, got, tc.wantSub)
			}
		})
	}
}

func TestWithLiteralsOrderingAndLoopbackExemption(t *testing.T) {
	in := "connect sub.proxy.corp.example:443 via proxy.corp.example from 127.0.0.1 user=ab"
	got := WithLiterals(in, "proxy.corp.example", "sub.proxy.corp.example", "127.0.0.1", "localhost", "ab")
	if strings.Contains(got, "proxy.corp.example") {
		t.Fatalf("expected proxy host literals to be masked, got %q", got)
	}
	if strings.Contains(got, "sub.[REDACTED]") {
		t.Fatalf("expected longer literal to be masked before shorter substring, got %q", got)
	}
	if !strings.Contains(got, "127.0.0.1") || !strings.Contains(got, "user=ab") {
		t.Fatalf("expected loopback and <3 char literals to remain untouched, got %q", got)
	}
}

func TestHardenedURIBearerCaseFoldAndNetworkTargets(t *testing.T) {
	if got := Text("http://:empty-user-pass@proxy.example.com:8080"); strings.Contains(got, "empty-user-pass") || !strings.Contains(got, "http://:******@proxy.example.com:8080") {
		t.Fatalf("empty username URI password leaked: %q", got)
	}
	if got := Text("socks5://alice:p@ss@word@proxy.example.com:1080/path"); strings.Contains(got, "p@ss@word") || !strings.Contains(got, "socks5://alice:******@proxy.example.com:1080/path") {
		t.Fatalf("URI password containing @ leaked: %q", got)
	}
	if got := Text("X-Api-Key: secret-123 Bearer tok_abc999"); strings.Contains(got, "secret-123") || strings.Contains(got, "tok_abc999") {
		t.Fatalf("hyphenated key or bearer token leaked: %q", got)
	}
	if got := WithLiterals("prefix İ unicode\ndial proxy.corp.com failed", "Proxy.Corp.COM"); strings.Contains(strings.ToLower(got), "proxy.corp.com") {
		t.Fatalf("case-insensitive literal redaction degraded by Unicode char: %q", got)
	}
	logLine := `level=INFO msg=flow.decision host=proxy.corp.com target_ip=10.20.30.40 target_host="db.internal" host="127.0.0.1" upstream_host=""`
	redactedLog := NetworkTargets(logLine)
	for _, secret := range []string{"proxy.corp.com", "10.20.30.40", "db.internal"} {
		if strings.Contains(redactedLog, secret) {
			t.Fatalf("NetworkTargets leaked %q: %s", secret, redactedLog)
		}
	}
	for _, want := range []string{`target_host="[REDACTED]"`, `host="127.0.0.1"`, `upstream_host=""`} {
		if !strings.Contains(redactedLog, want) {
			t.Fatalf("NetworkTargets output %q missing expected %q", redactedLog, want)
		}
	}
}

func TestNetworkTargetsRedactsDNSFieldsAndKeepsLoopbackHostPort(t *testing.T) {
	line := `level=INFO msg=dns.exchange qname=secret.corp.internal dns_server=8.8.8.8:53 peer_addr=198.51.100.20:443 proxy_addr=203.0.113.5:1080`
	got := NetworkTargets(line)
	for _, leaked := range []string{"secret.corp.internal", "8.8.8.8", "198.51.100.20", "203.0.113.5"} {
		if strings.Contains(got, leaked) {
			t.Fatalf("NetworkTargets leaked DNS field %q: %s", leaked, got)
		}
	}
	for _, want := range []string{"qname=[REDACTED]", "dns_server=[REDACTED]", "peer_addr=[REDACTED]", "proxy_addr=[REDACTED]"} {
		if !strings.Contains(got, want) {
			t.Fatalf("NetworkTargets missing %q in %s", want, got)
		}
	}

	loopbackLine := `level=INFO msg=dns.exchange proxy_addr=127.0.0.1:7890 dns_server="[::1]:53" peer_addr=localhost:1080`
	gotLoopback := NetworkTargets(loopbackLine)
	for _, want := range []string{"proxy_addr=127.0.0.1:7890", `dns_server="[::1]:53"`, "peer_addr=localhost:1080"} {
		if !strings.Contains(gotLoopback, want) {
			t.Fatalf("NetworkTargets unexpectedly redacted loopback host:port %q in %s", want, gotLoopback)
		}
	}

	// Unquoted IPv6 (real slog.TextHandler output), grouped slog keys, and invalid port literals.
	slogLine := `level=INFO msg=dns.exchange dns_server=[::1]:53 proxy_addr=[2001:db8::1]:1080 dns.qname=secret.corp.internal dns.proxy_addr=203.0.113.5:1080 peer_addr=127.0.0.1:notaport`
	gotSlog := NetworkTargets(slogLine)
	for _, leaked := range []string{"2001:db8::1", "1080", "secret.corp.internal", "203.0.113.5", "notaport"} {
		if strings.Contains(gotSlog, leaked) {
			t.Fatalf("NetworkTargets leaked %q in %s", leaked, gotSlog)
		}
	}
	for _, want := range []string{"dns_server=[::1]:53", "proxy_addr=[REDACTED]", "dns.qname=[REDACTED]", "dns.proxy_addr=[REDACTED]", "peer_addr=[REDACTED]"} {
		if !strings.Contains(gotSlog, want) {
			t.Fatalf("NetworkTargets missing %q in %s", want, gotSlog)
		}
	}
	if !IsLoopbackLiteral("[::]") || !IsLoopbackLiteral("[::1]:53") || IsLoopbackLiteral("127.0.0.1:secret") {
		t.Fatal("IsLoopbackLiteral edge cases failed")
	}
}

func TestHardenedEscapedJSONSingleTokenURIStandaloneAndUserPaths(t *testing.T) {
	t.Run("escaped_json_in_slog_error", func(t *testing.T) {
		in := `level=ERROR msg="upstream failed" error="{\"password\":\"s3cr3t\",\"token\":\"tok123\",\"nested\":{\"api_key\":\"k-999\"}}" code=500`
		got := Text(in)
		for _, leaked := range []string{"s3cr3t", "tok123", "k-999"} {
			if strings.Contains(got, leaked) {
				t.Fatalf("escaped JSON leaked %q: %s", leaked, got)
			}
		}
		for _, want := range []string{`\"password\":\"******\"`, `\"token\":\"******\"`, `\"api_key\":\"******\"`, `code=500`} {
			if !strings.Contains(got, want) {
				t.Fatalf("escaped JSON output missing %q: %s", want, got)
			}
		}
	})

	t.Run("single_segment_and_trailing_colon_uri_userinfo", func(t *testing.T) {
		in := `git clone https://ghp_SuperSecretToken123@github.com/org/repo.git and wss://tok_xyz:@relay.example.com/ws and postgres://admin:dbpass@db.local:5432/app`
		got := Text(in)
		for _, leaked := range []string{"ghp_SuperSecretToken123", "tok_xyz", "dbpass"} {
			if strings.Contains(got, leaked) {
				t.Fatalf("URI userinfo leaked %q: %s", leaked, got)
			}
		}
		for _, want := range []string{"https://******@github.com/org/repo.git", "wss://******@relay.example.com/ws", "postgres://admin:******@db.local:5432/app"} {
			if !strings.Contains(got, want) {
				t.Fatalf("URI output missing %q: %s", want, got)
			}
		}
	})

	t.Run("standalone_assignment_preserves_trailing_structured_kv", func(t *testing.T) {
		in := `token=abc123 msg="normal log" code=500`
		got := Text(in)
		if strings.Contains(got, "abc123") {
			t.Fatalf("token leaked: %s", got)
		}
		if !strings.Contains(got, `msg="normal log"`) || !strings.Contains(got, `code=500`) {
			t.Fatalf("trailing structured log attributes were destroyed: %s", got)
		}
	})

	t.Run("word_boundary_keys_do_not_corrupt_benign_fields", func(t *testing.T) {
		in := `url="https://api.example.com/v1?pwd=mysecret&sig=mysig&bypass=true" signal=SIGTERM author=alice`
		got := Text(in)
		for _, leaked := range []string{"mysecret", "mysig"} {
			if strings.Contains(got, leaked) {
				t.Fatalf("query secret leaked %q: %s", leaked, got)
			}
		}
		for _, keep := range []string{"bypass=true", "signal=SIGTERM", "author=alice"} {
			if !strings.Contains(got, keep) {
				t.Fatalf("benign field %q was over-redacted: %s", keep, got)
			}
		}
	})

	t.Run("with_literals_word_boundary_preserves_log_structure", func(t *testing.T) {
		in := `level=INFO msg="network ready" username=info proxy=net info=ok`
		got := WithLiterals(in, "info", "net")
		for _, keep := range []string{"level=INFO", `msg="network ready"`, "info=ok"} {
			if !strings.Contains(got, keep) {
				t.Fatalf("short literal corrupted log structure (%q missing): %s", keep, got)
			}
		}
		for _, want := range []string{"username=[REDACTED]", "proxy=[REDACTED]"} {
			if !strings.Contains(got, want) {
				t.Fatalf("short literal failed to redact value (%q missing): %s", want, got)
			}
		}
	})

	t.Run("user_paths_across_three_platforms", func(t *testing.T) {
		in := strings.Join([]string{
			`mac=/Users/alice/.librikit/logs/librikit.log`,
			`macShared=/Users/Shared/LibriKit/tool`,
			`linux="/home/bob/.config/app"`,
			`url="https://example.com/home/docs"`,
			`win=C:\Users\charlie\AppData\Local\LibriKit\app.exe`,
			`winJson="C:\\Users\\diana\\.librikit\\profiles.json"`,
			`winPublic=C:\Users\Public\Documents\readme.txt`,
		}, " ")
		got := UserPaths(in)
		for _, leaked := range []string{"alice", "bob", "charlie", "diana"} {
			if strings.Contains(got, leaked) {
				t.Fatalf("UserPaths leaked OS username %q: %s", leaked, got)
			}
		}
		for _, want := range []string{
			`mac=/Users/[REDACTED]/.librikit/logs/librikit.log`,
			`macShared=/Users/Shared/LibriKit/tool`,
			`linux="/home/[REDACTED]/.config/app"`,
			`url="https://example.com/home/docs"`,
			`win=C:\Users\[REDACTED]\AppData\Local\LibriKit\app.exe`,
			`winJson="C:\\Users\\[REDACTED]\\.librikit\\profiles.json"`,
			`winPublic=C:\Users\Public\Documents\readme.txt`,
		} {
			if !strings.Contains(got, want) {
				t.Fatalf("UserPaths output missing %q: %s", want, got)
			}
		}
		// Ensure UserPaths is strictly idempotent when applied multiple times (e.g., ReplaceAttr + line writer).
		if twice := UserPaths(got); twice != got {
			t.Fatalf("UserPaths is not idempotent:\nonce:  %s\ntwice: %s", got, twice)
		}
	})

	t.Run("network_targets_json_and_extra_keys", func(t *testing.T) {
		in := `source=192.168.1.50:54321 local_addr=10.0.0.8:53210 {"target_ip":"198.51.100.7","target_host":"secret.internal","host":"127.0.0.1"} error="{\"qname\":\"private.corp\"}"`
		got := NetworkTargets(in)
		for _, leaked := range []string{"192.168.1.50", "10.0.0.8", "198.51.100.7", "secret.internal", "private.corp"} {
			if strings.Contains(got, leaked) {
				t.Fatalf("NetworkTargets leaked %q: %s", leaked, got)
			}
		}
		for _, want := range []string{`source=[REDACTED]`, `local_addr=[REDACTED]`, `"target_ip":"[REDACTED]"`, `"target_host":"[REDACTED]"`, `"host":"127.0.0.1"`, `\"qname\":\"[REDACTED]\"`} {
			if !strings.Contains(got, want) {
				t.Fatalf("NetworkTargets missing %q: %s", want, got)
			}
		}
	})

	t.Run("hardened_edge_cases", func(t *testing.T) {
		// JSON object/array sensitive values masked whole without breaking JSON.
		gotJSON := Text(`{"sealedToken":{"nonce":"abc123","ciphertext":"def456"},"credentials":["s1","s2"],"ok":true}`)
		for _, leaked := range []string{"abc123", "def456", `"s1"`, `"s2"`} {
			if strings.Contains(gotJSON, leaked) {
				t.Fatalf("JSON object/array secret leaked %q: %s", leaked, gotJSON)
			}
		}
		if !strings.Contains(gotJSON, `"ok":true`) {
			t.Fatalf("unrelated JSON field damaged: %s", gotJSON)
		}

		// Escaped JSON containing inner escaped quotes (\\\" ) and Digest Authorization header.
		gotEsc := Text(`error="{\"password\":\"foo\\\"bar\"}" ok=1`)
		if strings.Contains(gotEsc, "foo") || strings.Contains(gotEsc, "bar") || !strings.Contains(gotEsc, "ok=1") {
			t.Fatalf("escaped inner quote leaked or truncated: %s", gotEsc)
		}
		gotDigest := Text(`Authorization: Digest username="alice", response="deadbeef1234"`)
		if strings.Contains(gotDigest, "alice") || strings.Contains(gotDigest, "deadbeef1234") {
			t.Fatalf("Digest Authorization header leaked: %s", gotDigest)
		}

		// URI password with special punctuation characters.
		gotURI := Text(`dial (socks5://user:pa;s)s,1@proxy.example.com:1080) failed`)
		if strings.Contains(gotURI, "pa;s") || !strings.Contains(gotURI, "socks5://user:******@proxy.example.com:1080)") {
			t.Fatalf("URI password with punctuation failed: %s", gotURI)
		}

		// Plain English "basic auth" preserved while Base64 basic credential masked.
		gotBasic := Text(`basic auth failed; Basic QWxhZGRpbjpvcGVuIHNlc2FtZQ==`)
		if !strings.Contains(gotBasic, "basic auth failed") || strings.Contains(gotBasic, "QWxhZGRpb") {
			t.Fatalf("basic credential handling wrong: %s", gotBasic)
		}

		// CamelCase sensitive keys and sessionkey.
		for _, k := range []string{"proxyPass", "userPass", "dbPwd", "proxyAuth", "sessionkey"} {
			if !Key(k) {
				t.Fatalf("Key(%q) = false, want true", k)
			}
		}

		// Spaces in OS usernames, safe Windows folders, escaped \n, file:///, APFS /System/Volumes/Data.
		gotPaths := UserPaths(`a=C:\Users\John Doe\AppData\app.exe b=C:\Users\All Users\cfg c="err\n/Users/alice/app" d=file:///Users/bob/f e=/System/Volumes/Data/Users/carol/x`)
		for _, leaked := range []string{"John", "Doe", "alice", "bob", "carol"} {
			if strings.Contains(gotPaths, leaked) {
				t.Fatalf("UserPaths leaked %q: %s", leaked, gotPaths)
			}
		}
		if !strings.Contains(gotPaths, `C:\Users\All Users\cfg`) {
			t.Fatalf("safe Windows All Users folder damaged: %s", gotPaths)
		}

		// WithLiterals masks short hostnames in host:port while protecting JSON keys.
		gotLit := WithLiterals(`{"info":"ok"} dial tcp tokyo:1080 "tokyo:1080"`, "info", "tokyo")
		if !strings.Contains(gotLit, `{"info":"ok"}`) || strings.Contains(gotLit, "tokyo") {
			t.Fatalf("WithLiterals short literal handling wrong: %s", gotLit)
		}

		// NetworkTargets preserves activity source=user|system while still masking source=ip:port and Host: target.
		gotNet := NetworkTargets(`msg=activity source=user {"source":"system"} source=192.168.1.9:1234 Host: corp.secret.internal`)
		if !strings.Contains(gotNet, "source=user") || !strings.Contains(gotNet, `"source":"system"`) {
			t.Fatalf("NetworkTargets clobbered activity source enum: %s", gotNet)
		}
		if strings.Contains(gotNet, "192.168.1.9") || strings.Contains(gotNet, "corp.secret.internal") {
			t.Fatalf("NetworkTargets missed IP or colon Host header: %s", gotNet)
		}
	})

	t.Run("timing_telemetry_keys_not_over_redacted_while_secrets_stay_masked", func(t *testing.T) {
		for _, benign := range []string{"socks_auth_ms", "tls_auth_duration", "auth_latency", "sig_verify_ms", "socksAuthMs"} {
			if Key(benign) {
				t.Fatalf("Key(%q) = true, want false for timing telemetry key", benign)
			}
		}
		for _, sensitive := range []string{
			"auth", "socks_auth", "proxy_auth", "auth_header", "user_pass", "sig",
			"auth_token_ms", "password_ms", "secret_latency", "pwd_ms", "otp_ms", "auth_pwd_ms",
		} {
			if !Key(sensitive) {
				t.Fatalf("Key(%q) = false, want true for sensitive key", sensitive)
			}
		}
		in := `level=DEBUG msg=dns.exchange socks_auth_ms=1.25 socks_connect_ms=2.50 socks_auth=supersecret auth_token_ms=tok999`
		got := Text(in)
		if !strings.Contains(got, "socks_auth_ms=1.25") || !strings.Contains(got, "socks_connect_ms=2.50") {
			t.Fatalf("timing telemetry was over-redacted: %s", got)
		}
		for _, leaked := range []string{"supersecret", "tok999"} {
			if strings.Contains(got, leaked) {
				t.Fatalf("sensitive value %q leaked: %s", leaked, got)
			}
		}
	})
}
