package asklint

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"agent-nexus-core/internal/askpolicy"
)

// HookFinding is one diagnostic returned by an external checker.
type HookFinding struct {
	Code, Field, Message string
}

// CallHook posts a bounded ask to the workspace hook. Transport failures
// warn and do not block: a down hook must not stop filing. The product does
// not run a model; this only calls the URL the workspace configured.
func CallHook(ctx context.Context, hook askpolicy.Hook, a Ask) []Finding {
	if hook.URL == "" || hook.Mode == "" || hook.Mode == askpolicy.Off {
		return nil
	}
	timeout := time.Duration(hook.TimeoutMS) * time.Millisecond
	if timeout == 0 {
		timeout = 750 * time.Millisecond
	}
	findings, err := postHook(ctx, hook.URL, timeout, a)
	if err != nil {
		return []Finding{{
			Code: "semantic_hook_unavailable", Field: "lint.hook", Severity: "warn", Level: askpolicy.Warn,
			Message: "External lint hook did not answer. The ask was not blocked.",
		}}
	}
	out := make([]Finding, 0, len(findings))
	for _, f := range findings {
		if f.Code == "" || f.Message == "" || utf8.RuneCountInString(f.Message) > 240 {
			continue
		}
		level := hook.Mode
		severity := "warn"
		if level == askpolicy.Enforce {
			severity = "error"
		}
		out = append(out, Finding{Code: f.Code, Field: f.Field, Message: f.Message, Level: level, Severity: severity})
		if len(out) == 8 {
			break
		}
	}
	return out
}

func postHook(ctx context.Context, raw string, timeout time.Duration, a Ask) ([]HookFinding, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, errBadHook
	}
	if !hookAllowPrivate && privateHost(u.Hostname()) {
		return nil, errBadHook
	}
	body, _ := json.Marshal(map[string]any{
		"title": a.Title, "body": clip(a.ReaderText, 4000), "recommendation": clip(a.Recommendation, 240),
		"review_links": len(a.Links), "items": a.Items, "missing_context": clip(a.MissingContext, 500),
	})
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	client := hookHTTPClient
	if client == nil {
		client = &http.Client{Timeout: timeout, Transport: hookTransport}
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, errBadHook
	}
	rawBody, err := io.ReadAll(io.LimitReader(res.Body, 8192))
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Findings []HookFinding `json:"findings"`
	}
	if json.Unmarshal(rawBody, &parsed) != nil {
		return nil, errBadHook
	}
	return parsed.Findings, nil
}

// hookAllowPrivate is test-only. Production stays false so a workspace
// cannot point the hook at a loopback or private address.
var hookAllowPrivate bool

var hookHTTPClient = &http.Client{Timeout: 3 * time.Second, Transport: hookTransport}

var errBadHook = errString("semantic hook rejected")

type errString string

func (e errString) Error() string { return string(e) }

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func privateHost(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
}

// hookTransport refuses connections to private addresses after DNS resolution.
var hookTransport = &http.Transport{
	DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		for _, ip := range ips {
			if !hookAllowPrivate && privateHost(ip.IP.String()) {
				return nil, errBadHook
			}
		}
		if len(ips) == 0 {
			return nil, errBadHook
		}
		dialer := &net.Dialer{Timeout: 500 * time.Millisecond}
		return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
	},
}
