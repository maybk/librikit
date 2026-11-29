package redact

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

var (
	prefixFakeIP = netip.MustParsePrefix("198.18.0.0/15")
	prefixCGNAT  = netip.MustParsePrefix("100.64.0.0/10")

	wellKnownPublicDNS = map[netip.Addr]struct{}{
		netip.MustParseAddr("1.1.1.1"):              {},
		netip.MustParseAddr("1.0.0.1"):              {},
		netip.MustParseAddr("8.8.8.8"):              {},
		netip.MustParseAddr("8.8.4.4"):              {},
		netip.MustParseAddr("9.9.9.9"):              {},
		netip.MustParseAddr("149.112.112.112"):      {},
		netip.MustParseAddr("223.5.5.5"):            {},
		netip.MustParseAddr("223.6.6.6"):            {},
		netip.MustParseAddr("119.29.29.29"):         {},
		netip.MustParseAddr("114.114.114.114"):      {},
		netip.MustParseAddr("208.67.222.222"):       {},
		netip.MustParseAddr("208.67.220.220"):       {},
		netip.MustParseAddr("2606:4700:4700::1111"): {},
		netip.MustParseAddr("2606:4700:4700::1001"): {},
		netip.MustParseAddr("2001:4860:4860::8888"): {},
		netip.MustParseAddr("2001:4860:4860::8844"): {},
		netip.MustParseAddr("2620:fe::fe"):          {},
		netip.MustParseAddr("2400:3200::1"):         {},
		netip.MustParseAddr("2400:3200:baba::1"):    {},
	}

	pseudonymPrefixes = []string{
		"fakeip:",
		"pubdns:",
		"lan4#",
		"lan6#",
		"cgnat#",
		"pub4#",
		"pub6#",
		"host#",
		"proxy#",
	}
)

// NetworkPseudonymizer produces ephemeral, export-scoped, format-preserving pseudonyms
// for IP addresses, domains, and proxy hosts so exported logs preserve cross-entry
// correlation without disclosing raw network targets.
type NetworkPseudonymizer struct {
	key []byte
}

// NewNetworkPseudonymizer creates a pseudonymizer backed by a fresh 32-byte random key
// scoped to a single diagnostic export.
func NewNetworkPseudonymizer() *NetworkPseudonymizer {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return &NetworkPseudonymizer{key: key}
}

// NewNetworkPseudonymizerWithSeed creates a deterministic pseudonymizer for tests.
func NewNetworkPseudonymizerWithSeed(seed []byte) *NetworkPseudonymizer {
	cp := make([]byte, len(seed))
	copy(cp, seed)
	if len(cp) == 0 {
		cp = []byte("librikit-test-seed")
	}
	return &NetworkPseudonymizer{key: cp}
}

// MaskAttr pseudonymizes a structured log/JSON network target attribute value based on key semantics.
func (p *NetworkPseudonymizer) MaskAttr(key, rawVal string) string {
	val := strings.TrimSpace(rawVal)
	if val == "" || val == LiteralMask || val == Mask || isAlreadyPseudonym(val) || isSafeNetworkTargetValue(key, val) {
		return rawVal
	}
	if ProxyHostKey(key) {
		return p.MaskProxyHost(val)
	}
	return p.MaskAddress(val)
}

// MaskProxyAttr pseudonymizes only non-loopback upstream proxy host attributes, leaving other
// network target keys (e.g., target_host, target_ip, qname) intact for detailed diagnostics.
func (p *NetworkPseudonymizer) MaskProxyAttr(key, rawVal string) string {
	if !ProxyHostKey(key) {
		return rawVal
	}
	return p.MaskProxyHost(rawVal)
}

// MaskProxyHost pseudonymizes a non-loopback proxy host or host:port without preserving private ports.
func (p *NetworkPseudonymizer) MaskProxyHost(raw string) string {
	val := strings.TrimSpace(raw)
	if val == "" || val == LiteralMask || val == Mask || isAlreadyPseudonym(val) || isLoopbackLiteral(val) {
		return raw
	}
	host, _, _ := splitValidHostPort(val)
	host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	if isLoopbackLiteral(host) {
		return raw
	}
	return "proxy#" + p.shortMAC("proxy", strings.ToLower(host), 6)
}

// MaskAddress pseudonymizes an IP, IP:port, domain, domain:port, or wildcard domain pattern,
// preserving address class (loopback/fakeip/pubdns/lan/cgnat/pub) and valid port numbers.
func (p *NetworkPseudonymizer) MaskAddress(raw string) string {
	val := strings.TrimSpace(raw)
	if val == "" || val == LiteralMask || val == Mask || isAlreadyPseudonym(val) || isLoopbackLiteral(val) {
		return raw
	}

	host, port, hasPort := splitValidHostPort(val)
	if !hasPort {
		// Unbracket bare IPv6 literals if wrapped.
		if len(host) >= 2 && host[0] == '[' && host[len(host)-1] == ']' {
			host = host[1 : len(host)-1]
		}
	}

	// Preserve leading wildcard/negation prefix for domain rule patterns (e.g., "*.corp.local").
	patternPrefix := ""
	cleanHost := host
	if !hasPort {
		for _, prefix := range []string{"-!*", "-!", "!*.", "-*.", "*.", "!.", "-.", "."} {
			if strings.HasPrefix(cleanHost, prefix) && len(cleanHost) > len(prefix) {
				patternPrefix = prefix
				cleanHost = cleanHost[len(prefix):]
				break
			}
		}
	}

	if addr, err := netip.ParseAddr(cleanHost); err == nil {
		addr = addr.Unmap()
		masked := p.maskIP(addr)
		if hasPort {
			if addr.Is6() && strings.HasPrefix(masked, "pubdns:") {
				return "pubdns:[" + addr.String() + "]:" + port
			}
			return masked + ":" + port
		}
		return masked
	}

	if strings.EqualFold(cleanHost, "localhost") {
		return raw
	}

	normalized := strings.ToLower(strings.TrimSuffix(cleanHost, "."))
	if normalized == "" {
		return LiteralMask
	}
	masked := patternPrefix + "host#" + p.shortMAC("host", normalized, 6)
	if hasPort {
		return masked + ":" + port
	}
	return masked
}

func (p *NetworkPseudonymizer) maskIP(addr netip.Addr) string {
	if addr.IsLoopback() || addr.IsUnspecified() {
		return addr.String()
	}
	if prefixFakeIP.Contains(addr) {
		return "fakeip:" + addr.String()
	}
	if _, ok := wellKnownPublicDNS[addr]; ok {
		return "pubdns:" + addr.String()
	}
	if addr.Is4() {
		if addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() {
			return "lan4#" + p.shortMAC("ip", addr.String(), 4)
		}
		if prefixCGNAT.Contains(addr) {
			return "cgnat#" + p.shortMAC("ip", addr.String(), 4)
		}
		return "pub4#" + p.shortMAC("ip", addr.String(), 6)
	}
	if addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() {
		return "lan6#" + p.shortMAC("ip", addr.String(), 4)
	}
	return "pub6#" + p.shortMAC("ip", addr.String(), 6)
}

func (p *NetworkPseudonymizer) shortMAC(domain, value string, hexLen int) string {
	mac := hmac.New(sha256.New, p.key)
	_, _ = mac.Write([]byte(domain))
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(value))
	sum := mac.Sum(nil)
	encoded := hex.EncodeToString(sum)
	if hexLen > len(encoded) {
		return encoded
	}
	return encoded[:hexLen]
}

func normalizedAttrKey(name string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	if dot := strings.LastIndexByte(lower, '.'); dot >= 0 {
		lower = lower[dot+1:]
	}
	return lower
}

func splitValidHostPort(val string) (host, port string, ok bool) {
	h, p, err := net.SplitHostPort(val)
	if err != nil || !isValidPortString(p) {
		return val, "", false
	}
	return h, p, true
}

func isValidPortString(port string) bool {
	if port == "" {
		return false
	}
	_, err := strconv.ParseUint(port, 10, 16)
	return err == nil
}

func isAlreadyPseudonym(val string) bool {
	trimmed := strings.TrimLeft(val, "-!*.")
	for _, prefix := range pseudonymPrefixes {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	return false
}
