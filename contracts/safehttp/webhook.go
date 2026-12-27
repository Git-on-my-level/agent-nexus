package safehttp

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

// ValidateWebhookURL checks the endpoint and optional host allowlist.
// Use NewWebhookClient to validate DNS answers at connection time.
func ValidateWebhookURL(raw string, allow []string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || len(raw) > 2048 {
		return errors.New("webhook requires an HTTPS URL without credentials or fragment")
	}
	if u.Port() != "" && u.Port() != "443" {
		return errors.New("webhook port must be 443")
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if len(allow) > 0 {
		found := false
		for _, h := range allow {
			if strings.EqualFold(strings.TrimSpace(h), host) {
				found = true
			}
		}
		if !found {
			return errors.New("webhook host is not allowlisted")
		}
	}
	if ip, err := netip.ParseAddr(host); err == nil && !IsPublicIP(ip) {
		return errors.New("webhook address is not public")
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return errors.New("webhook host is not public")
	}
	return nil
}

// IsPublicIP reports whether the webhook address policy permits ip.
func IsPublicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	if !ip.IsValid() || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	for _, cidr := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "2001:db8::/32", "2001::/23", "64:ff9b::/96", "64:ff9b:1::/48", "2002::/16", "3fff::/20", "100::/64"} {
		if netip.MustParsePrefix(cidr).Contains(ip) {
			return false
		}
	}
	return true
}

// NewWebhookClient resolves inside DialContext and dials the validated IP
// so a second lookup cannot rebind the hostname to a private address.
func NewWebhookClient() *http.Client {
	return NewWebhookClientWithDial(net.DefaultResolver.LookupNetIP, (&net.Dialer{Timeout: 3 * time.Second}).DialContext)
}

// NewWebhookClientWithDial uses the supplied resolver and dialer.
func NewWebhookClientWithDial(resolve func(context.Context, string, string) ([]netip.Addr, error), dial func(context.Context, string, string) (net.Conn, error)) *http.Client {
	transport := &http.Transport{Proxy: nil, TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, TLSHandshakeTimeout: 3 * time.Second, ResponseHeaderTimeout: 5 * time.Second, MaxResponseHeaderBytes: 16 << 10, DisableKeepAlives: true}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		ips, err := resolve(ctx, "ip", host)
		if err != nil {
			return nil, fmt.Errorf("DNS resolution failed")
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("DNS returned no addresses")
		}
		for _, ip := range ips {
			if !IsPublicIP(ip) {
				return nil, fmt.Errorf("DNS address is not public")
			}
		}
		// DNS is evaluated anew for each retry and never again between validation
		// and connect. TLS still verifies the original hostname through Transport.
		return dial(ctx, network, net.JoinHostPort(ips[0].String(), port))
	}
	return &http.Client{Transport: transport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
