package redact

import (
	"strings"
	"testing"
)

func TestNetworkPseudonymizerClassificationAndConsistency(t *testing.T) {
	p1 := NewNetworkPseudonymizerWithSeed([]byte("seed-alpha"))
	p2 := NewNetworkPseudonymizerWithSeed([]byte("seed-beta"))

	// 1. Loopback preserved verbatim.
	for _, lb := range []string{"127.0.0.1", "127.0.0.1:7890", "[::1]:53", "localhost:1080"} {
		if got := p1.MaskAddress(lb); got != lb {
			t.Fatalf("MaskAddress(%q) = %q, want verbatim loopback", lb, got)
		}
		if got := p1.MaskProxyHost(lb); got != lb {
			t.Fatalf("MaskProxyHost(%q) = %q, want verbatim loopback", lb, got)
		}
	}

	// 2. Fake-IP (198.18.0.0/15) preserved with fakeip: prefix and port.
	if got := p1.MaskAddress("198.18.0.12"); got != "fakeip:198.18.0.12" {
		t.Fatalf("MaskAddress(fakeip) = %q", got)
	}
	if got := p1.MaskAddress("198.19.2.30:443"); got != "fakeip:198.19.2.30:443" {
		t.Fatalf("MaskAddress(fakeip:port) = %q", got)
	}

	// 3. Well-known public DNS preserved with pubdns: prefix and port.
	if got := p1.MaskAddress("8.8.8.8:53"); got != "pubdns:8.8.8.8:53" {
		t.Fatalf("MaskAddress(pubdns) = %q", got)
	}
	if got := p1.MaskAddress("[2606:4700:4700::1111]:53"); got != "pubdns:[2606:4700:4700::1111]:53" {
		t.Fatalf("MaskAddress(pubdns v6) = %q", got)
	}

	// 4. Private LAN / CGNAT / Public IP classification, port preservation, and idempotence.
	lanA := p1.MaskAddress("192.168.1.50:54321")
	lanB := p1.MaskAddress("192.168.1.50:54322")
	if !strings.HasPrefix(lanA, "lan4#") || !strings.HasSuffix(lanA, ":54321") {
		t.Fatalf("unexpected lan4 pseudonym: %q", lanA)
	}
	if strings.Split(lanA, ":")[0] != strings.Split(lanB, ":")[0] {
		t.Fatalf("same LAN IP produced different tags: %q vs %q", lanA, lanB)
	}
	if got := p1.MaskAddress(lanA); got != lanA {
		t.Fatalf("MaskAddress should be idempotent on existing pseudonym: got %q, want %q", got, lanA)
	}

	cgnat := p1.MaskAddress("100.64.10.20:8080")
	if !strings.HasPrefix(cgnat, "cgnat#") || !strings.HasSuffix(cgnat, ":8080") {
		t.Fatalf("unexpected cgnat pseudonym: %q", cgnat)
	}

	pub4 := p1.MaskAddress("203.0.113.42:443")
	if !strings.HasPrefix(pub4, "pub4#") || !strings.HasSuffix(pub4, ":443") {
		t.Fatalf("unexpected pub4 pseudonym: %q", pub4)
	}
	pub6 := p1.MaskAddress("[2001:db8::99]:443")
	if !strings.HasPrefix(pub6, "pub6#") || !strings.HasSuffix(pub6, ":443") {
		t.Fatalf("unexpected pub6 pseudonym: %q", pub6)
	}

	// 5. Domains preserve case-insensitivity, trailing-dot normalization, wildcard prefix, and cross-seed isolation.
	h1 := p1.MaskAddress("API.Example.COM")
	h2 := p1.MaskAddress("api.example.com.")
	h3 := p1.MaskAddress("api.example.com:443")
	if !strings.HasPrefix(h1, "host#") || h1 != h2 {
		t.Fatalf("domain normalization failed: %q vs %q", h1, h2)
	}
	if h3 != h1+":443" {
		t.Fatalf("domain with port = %q, want %q", h3, h1+":443")
	}
	if wc := p1.MaskAddress("*.api.example.com"); wc != "*."+h1 {
		t.Fatalf("wildcard domain = %q, want %q", wc, "*."+h1)
	}
	if other := p2.MaskAddress("api.example.com"); other == h1 {
		t.Fatalf("distinct seeds produced identical pseudonym %q", h1)
	}

	// 6. Non-loopback proxy hides private port.
	px1 := p1.MaskProxyHost("proxy.corp.example:1080")
	px2 := p1.MaskProxyHost("proxy.corp.example")
	if !strings.HasPrefix(px1, "proxy#") || strings.Contains(px1, "1080") || px1 != px2 {
		t.Fatalf("unexpected proxy host pseudonym: %q vs %q", px1, px2)
	}

	// 7. Malformed loopback-like value must not leak non-port suffix.
	bad := p1.MaskAttr("peer_addr", "127.0.0.1:notaport")
	if strings.Contains(bad, "notaport") || strings.Contains(bad, "127.0.0.1") {
		t.Fatalf("malformed loopback leaked raw content: %q", bad)
	}
}

func TestNetworkTargetsWithAndApplyLiteralMapPreserveKeysAndCorrelation(t *testing.T) {
	p := NewNetworkPseudonymizerWithSeed([]byte("corr-seed"))
	line := `level=DEBUG msg=dns.exchange qname=secret.corp.example dns_server=8.8.8.8:53 peer_addr=203.0.113.20:443 proxy_addr=[2001:db8::1]:1080 local_addr=192.168.1.5:55000 source=user target_ip=198.18.0.7`
	masked := NetworkTargetsWith(line, p.MaskAttr)

	for _, leaked := range []string{"secret.corp.example", "203.0.113.20", "2001:db8::1", "1080", "192.168.1.5"} {
		if strings.Contains(masked, leaked) {
			t.Fatalf("NetworkTargetsWith leaked %q:\n%s", leaked, masked)
		}
	}
	wantHost := p.MaskAddress("secret.corp.example")
	wantPeer := p.MaskAddress("203.0.113.20:443")
	wantProxy := p.MaskProxyHost("[2001:db8::1]:1080")
	for _, want := range []string{
		"qname=" + wantHost,
		"dns_server=pubdns:8.8.8.8:53",
		"peer_addr=" + wantPeer,
		"proxy_addr=" + wantProxy,
		"local_addr=lan4#",
		":55000",
		"source=user",
		"target_ip=fakeip:198.18.0.7",
	} {
		if !strings.Contains(masked, want) {
			t.Fatalf("NetworkTargetsWith missing %q:\n%s", want, masked)
		}
	}

	// Verify ApplyLiteralMap never corrupts logfmt/JSON key names (including 8+ char words like "internal" and prefixes like "local_addr=").
	in := `local_addr=lan4#1234 internal_state=ready {"internal_code":"ok","local_port":53} host#abc123 path=/tmp/secret.corp.example`
	out := ApplyLiteralMap(in, map[string]string{
		"local":               LiteralMask,
		"internal":            LiteralMask,
		"host":                LiteralMask,
		"secret.corp.example": wantHost,
	})
	for _, intact := range []string{"local_addr=", "internal_state=", `"internal_code"`, `"local_port"`, "host#abc123", "path=/tmp/" + wantHost} {
		if !strings.Contains(out, intact) {
			t.Fatalf("ApplyLiteralMap corrupted %q:\n%s", intact, out)
		}
	}

	// Verify MaskProxyAttr redacts proxy host keys while leaving targets intact, and ApplyLiteralMap is deterministic on mixed-case keys.
	detailed := NetworkTargetsWith(line, p.MaskProxyAttr)
	if !strings.Contains(detailed, "qname=secret.corp.example") || !strings.Contains(detailed, "proxy_addr="+wantProxy) {
		t.Fatalf("MaskProxyAttr unexpected result:\n%s", detailed)
	}
	mixed := map[string]string{"Example.NET": "MASK_UPPER", "example.net": "MASK_LOWER"}
	first := ApplyLiteralMap("visit example.net now", mixed)
	for range 20 {
		if got := ApplyLiteralMap("visit example.net now", mixed); got != first {
			t.Fatalf("ApplyLiteralMap not deterministic on mixed-case keys: %q vs %q", got, first)
		}
	}
}
