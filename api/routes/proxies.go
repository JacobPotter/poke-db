package routes

import (
	"fmt"
	"net/netip"
	"strings"
)

// ParseTrustedProxies parses TRUSTED_PROXIES: comma-separated IP addresses or
// CIDR ranges whose X-Forwarded-For header is believed. Empty means none: the
// client IP is then the connection's remote address. All bad entries are
// reported at once.
func ParseTrustedProxies(s string) ([]string, error) {
	var proxies, bad []string
	for _, entry := range strings.Split(s, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if _, err := netip.ParsePrefix(entry); err != nil {
			if _, err := netip.ParseAddr(entry); err != nil {
				bad = append(bad, fmt.Sprintf("%q", entry))
				continue
			}
		}
		proxies = append(proxies, entry)
	}
	if len(bad) > 0 {
		return nil, fmt.Errorf("TRUSTED_PROXIES: not an IP address or CIDR range: %s", strings.Join(bad, ", "))
	}
	return proxies, nil
}
