package guard

import (
	"net/netip"
	"testing"
)

func TestBlockedIPUsesSharedPolicy(t *testing.T) {
	for _, raw := range []string{
		"127.0.0.1", "169.254.169.254", "10.0.0.1", "172.16.0.1", "192.168.1.1",
		"::1", "fc00::1", "fe80::1", "64:ff9b::7f00:1", "::ffff:127.0.0.1",
	} {
		if !blockedIP(netip.MustParseAddr(raw)) {
			t.Errorf("%s should be blocked", raw)
		}
	}
	for _, raw := range []string{"93.184.216.34", "2606:2800:220:1:248:1893:25c8:1946"} {
		if blockedIP(netip.MustParseAddr(raw)) {
			t.Errorf("%s should be allowed", raw)
		}
	}
}
