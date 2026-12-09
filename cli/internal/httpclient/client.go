package httpclient

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	contractsclient "agent-nexus-contracts-go-client/client"

	"agent-nexus-cli/internal/buildinfo"
	"agent-nexus-cli/internal/config"
	"agent-nexus-cli/internal/errnorm"
)

var CLIVersion = buildinfo.Current

var stockTransport = http.DefaultTransport
var networkTransport = newNetworkTransport()
var activeHostTransports sync.Map // map[string]*atomic.Pointer[http.Transport]

func newNetworkTransport() *http.Transport {
	transport := stockTransport.(*http.Transport).Clone()
	dialer := &net.Dialer{
		Timeout: connectTimeout,
		KeepAliveConfig: net.KeepAliveConfig{
			Enable:   true,
			Idle:     15 * time.Second,
			Interval: 5 * time.Second,
			Count:    3,
		},
		Control: dialSocketControl,
	}
	transport.DialContext = dialer.DialContext
	transport.TLSHandshakeTimeout = connectTimeout
	return transport
}

func hostTransportSlot(host string) *atomic.Pointer[http.Transport] {
	if existing, ok := activeHostTransports.Load(host); ok {
		return existing.(*atomic.Pointer[http.Transport])
	}
	slot := &atomic.Pointer[http.Transport]{}
	slot.Store(newNetworkTransport())
	actual, _ := activeHostTransports.LoadOrStore(host, slot)
	return actual.(*atomic.Pointer[http.Transport])
}

func currentHostTransport(host string) *http.Transport {
	return hostTransportSlot(host).Load()
}

func resetHostTransport(host string, failed *http.Transport) {
	if failed == nil {
		return
	}
	slot := hostTransportSlot(host)
	if slot.Load() != failed {
		return
	}
	replacement := newNetworkTransport()
	if slot.CompareAndSwap(failed, replacement) {
		failed.CloseIdleConnections()
	}
}

func shouldResetTransport(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	switch errnorm.TransportClass(err) {
	case "timeout", "connection_reset", "connection_closed", "connection_error":
		return true
	}
	return false
}

// managedTransport scopes pooled http.Transport instances per target host and
// rotates a host's pool on transport timeouts/resets so a half-open HTTP/2
// connection cannot keep pinning heartbeats and SSE reconnects onto a dead TCP
// socket without flushing unrelated hosts' healthy connections.
type managedTransport struct{}

func (managedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	host := ""
	if req != nil && req.URL != nil {
		host = req.URL.Host
	}
	tr := currentHostTransport(host)
	resp, err := tr.RoundTrip(req)
	if shouldResetTransport(err) {
		resetHostTransport(host, tr)
	}
	return resp, err
}

type noWriteReplay struct{ base http.RoundTripper }

func (t noWriteReplay) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		req = req.Clone(req.Context())
		req.GetBody = nil
		// A non-nil, non-rewindable body also protects empty keyed writes from
		// net/http's implicit replay policy without removing the on-wire key.
		if req.Body == nil || req.Body == http.NoBody {
			req.Body = io.NopCloser(bytes.NewReader(nil))
		}
	}
	return t.base.RoundTrip(req)
}

type Client struct {
	baseURL     string
	httpClient  *http.Client
	accessToken string
	agent       string
	runID       string
	generated   *contractsclient.Client
	timeout     time.Duration
}

type RawRequest struct {
	Method  string
	Path    string
	Headers map[string]string
	Body    []byte
}

type RawResponse struct {
	StatusCode int
	Headers    http.Header
	Body       []byte
}

func New(resolved config.Resolved) (*Client, error) {
	baseURL := strings.TrimSpace(resolved.BaseURL)
	if baseURL == "" {
		return nil, fmt.Errorf("base url is required")
	}
	if _, err := url.Parse(baseURL); err != nil {
		return nil, fmt.Errorf("parse base url: %w", err)
	}
	timeout := resolved.Timeout
	if timeout <= 0 {
		timeout = config.DefaultTimeout
	}
	transport := http.DefaultTransport
	if transport == stockTransport {
		transport = managedTransport{}
	}
	httpClient := &http.Client{Timeout: timeout, Transport: attributionFallback{base: noWriteReplay{base: transport}}}
	return &Client{
		baseURL:     strings.TrimRight(baseURL, "/"),
		httpClient:  httpClient,
		accessToken: strings.TrimSpace(resolved.AccessToken),
		agent:       strings.TrimSpace(resolved.Agent),
		runID:       strings.TrimSpace(resolved.RunID),
		generated:   contractsclient.New(strings.TrimRight(baseURL, "/"), httpClient),
		timeout:     timeout,
	}, nil
}

func (c *Client) RawCall(ctx context.Context, req RawRequest) (RawResponse, error) {
	if c == nil {
		return RawResponse{}, fmt.Errorf("client is nil")
	}
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	safe := method == "" || method == http.MethodGet || method == http.MethodHead
	return c.retry(ctx, safe, func(attempt context.Context) (RawResponse, error) { return c.rawCallOnce(attempt, req) })
}

func (c *Client) rawCallOnce(ctx context.Context, req RawRequest) (RawResponse, error) {
	if c == nil {
		return RawResponse{}, fmt.Errorf("client is nil")
	}
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = http.MethodGet
	}
	requestURL, err := c.resolveURL(req.Path)
	if err != nil {
		return RawResponse{}, err
	}

	var body io.Reader
	if len(req.Body) > 0 {
		body = bytes.NewReader(req.Body)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, requestURL, body)
	if err != nil {
		return RawResponse{}, fmt.Errorf("build request: %w", err)
	}

	for key, value := range c.defaultHeaders() {
		httpReq.Header.Set(key, value)
	}
	if method != http.MethodGet && method != http.MethodHead && c.runID != "" {
		httpReq.Header.Set("X-ANX-Run-Id", c.runID)
	}
	for key, value := range req.Headers {
		if strings.TrimSpace(key) == "" {
			continue
		}
		httpReq.Header.Set(key, value)
	}
	if len(req.Body) > 0 && httpReq.Header.Get("Content-Type") == "" {
		httpReq.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return RawResponse{}, fmt.Errorf("perform request: %w", err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return RawResponse{}, fmt.Errorf("read response body: %w", err)
	}
	return RawResponse{StatusCode: resp.StatusCode, Headers: resp.Header.Clone(), Body: respBody}, nil
}

func (c *Client) OpenStream(ctx context.Context, req RawRequest) (*http.Response, error) {
	if c == nil {
		return nil, fmt.Errorf("client is nil")
	}
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method == "" {
		method = http.MethodGet
	}
	requestURL, err := c.resolveURL(req.Path)
	if err != nil {
		return nil, err
	}

	var body io.Reader
	if len(req.Body) > 0 {
		body = bytes.NewReader(req.Body)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, requestURL, body)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}

	for key, value := range c.defaultHeaders() {
		httpReq.Header.Set(key, value)
	}
	if method != http.MethodGet && method != http.MethodHead && c.runID != "" {
		httpReq.Header.Set("X-ANX-Run-Id", c.runID)
	}
	for key, value := range req.Headers {
		if strings.TrimSpace(key) == "" {
			continue
		}
		httpReq.Header.Set(key, value)
	}
	if len(req.Body) > 0 && httpReq.Header.Get("Content-Type") == "" {
		httpReq.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("perform request: %w", err)
	}
	return resp, nil
}

func (c *Client) resolveURL(rawPath string) (string, error) {
	rawPath = strings.TrimSpace(rawPath)
	if rawPath == "" {
		return "", fmt.Errorf("path is required")
	}
	if strings.HasPrefix(rawPath, "http://") || strings.HasPrefix(rawPath, "https://") {
		u, err := url.Parse(rawPath)
		if err != nil {
			return "", fmt.Errorf("parse path url: %w", err)
		}
		return u.String(), nil
	}

	base, err := url.Parse(c.baseURL)
	if err != nil {
		return "", fmt.Errorf("parse base url: %w", err)
	}
	if !strings.HasPrefix(rawPath, "/") {
		rawPath = "/" + rawPath
	}
	u, err := url.Parse(rawPath)
	if err != nil {
		return "", fmt.Errorf("parse request path: %w", err)
	}
	base.Path = path.Join(base.Path, u.Path)
	base.RawQuery = u.RawQuery
	return base.String(), nil
}

func (c *Client) defaultHeaders() map[string]string {
	headers := map[string]string{
		"Accept":            "application/json",
		"X-ANX-CLI-Version": CLIVersion,
	}
	if c.agent != "" {
		headers["X-ANX-Agent"] = c.agent
	}
	if c.accessToken != "" {
		headers["Authorization"] = "Bearer " + c.accessToken
	}
	return headers
}

func WithTimeout(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout <= 0 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, timeout)
}
