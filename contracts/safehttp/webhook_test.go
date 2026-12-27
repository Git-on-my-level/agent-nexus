package safehttp

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"testing"
)

func TestAskWebhookDialPinsDNSAndRejectsRebinding(t *testing.T) {
	t.Parallel()
	resolved, dialed := 0, 0
	client := NewWebhookClientWithDial(func(context.Context, string, string) ([]netip.Addr, error) {
		resolved++
		if resolved == 1 {
			return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
		}
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}, func(_ context.Context, _, address string) (net.Conn, error) {
		dialed++
		if address != "93.184.216.34:443" {
			t.Fatalf("not pinned %s", address)
		}
		return nil, fmt.Errorf("test dial")
	})
	for i := 0; i < 2; i++ {
		_, _ = client.Get("https://example.com/answer")
	}
	if resolved != 2 || dialed != 1 {
		t.Fatalf("resolve=%d dial=%d", resolved, dialed)
	}
	if client.CheckRedirect(&http.Request{}, nil) != http.ErrUseLastResponse {
		t.Fatal("redirect followed")
	}
	if client.Transport.(*http.Transport).Proxy != nil {
		t.Fatal("proxy bypass")
	}
}

func TestAskWebhookSSRFAddressPolicy(t *testing.T) {
	t.Parallel()
	for _, ip := range []string{"127.0.0.1", "169.254.169.254", "10.0.0.1", "100.64.0.1", "::1", "::ffff:127.0.0.1", "fc00::1", "2002:7f00:1::"} {
		if IsPublicIP(netip.MustParseAddr(ip)) {
			t.Fatalf("allowed %s", ip)
		}
	}
	for _, u := range []string{"http://example.com", "https://localhost", "https://127.0.0.1", "https://user:pass@example.com", "https://example.com:8080", "https://example.com/#secret"} {
		if ValidateWebhookURL(u, nil) == nil {
			t.Fatalf("allowed %s", u)
		}
	}
	if err := ValidateWebhookURL("https://example.com/answer", []string{"different.example"}); err == nil {
		t.Fatal("allowlist ignored")
	}
}
