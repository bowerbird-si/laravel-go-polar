package polar

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/url"
	"time"
)

const (
	// ProductionBaseURL is the live Polar API origin.
	ProductionBaseURL = "https://api.polar.sh"
	// SandboxBaseURL is the Polar sandbox API origin.
	SandboxBaseURL = "https://sandbox-api.polar.sh"

	// DefaultTimeout is the default total HTTP request timeout, including
	// reading the response body.
	DefaultTimeout = 15 * time.Second
	// DefaultConnectTimeout is the default TCP and TLS connection timeout.
	DefaultConnectTimeout = 5 * time.Second
	// DefaultMaxResponseBytes is the default inclusive response body byte cap (1 MiB).
	DefaultMaxResponseBytes int64 = 1024 * 1024

	checkoutSessionsPath = "/v1/checkouts/"
	customerSessionsPath = "/v1/customer-sessions/"

	maxConsecutiveEmptyReads = 100
)

// Environment selects a built-in Polar API origin when no custom base URL is
// configured. The zero value is [EnvironmentProduction].
type Environment uint8

const (
	// EnvironmentProduction targets https://api.polar.sh.
	EnvironmentProduction Environment = iota
	// EnvironmentSandbox targets https://sandbox-api.polar.sh.
	EnvironmentSandbox
)

func (e Environment) baseURL() (string, error) {
	switch e {
	case EnvironmentProduction:
		return ProductionBaseURL, nil
	case EnvironmentSandbox:
		return SandboxBaseURL, nil
	default:
		return "", &FieldError{Field: "environment", Err: ErrInvalidRequest}
	}
}

// Client is a reusable, concurrency-safe HTTP client for Polar checkout and
// customer portal sessions.
//
// Requests execute directly over an [http.Transport] without automatic redirect
// following so Authorization: Bearer credentials are never forwarded to another
// origin and every 3xx response (even with a malformed Location header) returns
// [*APIStatusError]. Successful response bodies are read incrementally up to
// the configured byte cap. Secret token material is stored behind an unexported
// closure and omitted from [Client.String], [Client.GoString], [Client.Format],
// and [Client.LogValue] for both direct and nested values and pointers.
type Client struct {
	transport        *http.Transport
	timeout          time.Duration
	baseURL          *url.URL
	secret           func() string
	apiVersion       string
	maxResponseBytes int64
}

type clientConfig struct {
	environment       Environment
	hasBaseURL        bool
	baseURL           string
	allowLoopbackHTTP bool
	hasAPIVersion     bool
	apiVersion        string
	timeout           time.Duration
	connectTimeout    time.Duration
	maxResponseBytes  int64
}

// ClientOption configures a [Client] constructed by [NewClient] or
// [NewSandboxClient].
type ClientOption func(*clientConfig)

// WithEnvironment selects the built-in Polar API origin used when no explicit
// base URL is configured.
func WithEnvironment(env Environment) ClientOption {
	return func(cfg *clientConfig) {
		cfg.environment = env
	}
}

// WithBaseURL overrides the API base URL with an HTTPS URL without userinfo,
// query string, or fragment.
func WithBaseURL(rawURL string) ClientOption {
	return func(cfg *clientConfig) {
		cfg.hasBaseURL = true
		cfg.baseURL = rawURL
		cfg.allowLoopbackHTTP = false
	}
}

// WithInsecureLoopbackBaseURL overrides the API base URL for local tests,
// allowing plaintext http:// strictly on 127.0.0.1, [::1], or localhost.
// Plaintext loopback connections bypass proxies and pin localhost dials to
// loopback addresses without consulting DNS or /etc/hosts.
func WithInsecureLoopbackBaseURL(rawURL string) ClientOption {
	return func(cfg *clientConfig) {
		cfg.hasBaseURL = true
		cfg.baseURL = rawURL
		cfg.allowLoopbackHTTP = true
	}
}

// WithAPIVersion sets the optional Polar-Version request header using visible
// ASCII characters (0x21-0x7E).
func WithAPIVersion(version string) ClientOption {
	return func(cfg *clientConfig) {
		cfg.hasAPIVersion = true
		cfg.apiVersion = version
	}
}

// WithTimeout sets the total request timeout, including reading the response
// body. The timeout must be positive; the default is [DefaultTimeout].
func WithTimeout(timeout time.Duration) ClientOption {
	return func(cfg *clientConfig) {
		cfg.timeout = timeout
	}
}

// WithConnectTimeout sets the TCP and TLS connection timeout. The timeout must
// be positive; the default is [DefaultConnectTimeout].
func WithConnectTimeout(timeout time.Duration) ClientOption {
	return func(cfg *clientConfig) {
		cfg.connectTimeout = timeout
	}
}

// WithMaxResponseBytes sets the inclusive byte cap for successful API response
// bodies. The limit must be positive, fit in Go's int slice length on the
// current architecture, and fit within the process memory budget. The default
// is [DefaultMaxResponseBytes] (1 MiB).
func WithMaxResponseBytes(maxBytes int64) ClientOption {
	return func(cfg *clientConfig) {
		cfg.maxResponseBytes = maxBytes
	}
}

// NewClient constructs a Polar API client targeting Production by default.
// Pass [ClientOption] values to select Sandbox, a custom base URL, timeouts,
// API version, or response byte cap.
func NewClient(accessToken string, opts ...ClientOption) (*Client, error) {
	cfg := clientConfig{
		environment:      EnvironmentProduction,
		timeout:          DefaultTimeout,
		connectTimeout:   DefaultConnectTimeout,
		maxResponseBytes: DefaultMaxResponseBytes,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	rawURL := cfg.baseURL
	allowLoopback := cfg.allowLoopbackHTTP
	if !cfg.hasBaseURL {
		var err error
		rawURL, err = cfg.environment.baseURL()
		if err != nil {
			return nil, err
		}
		allowLoopback = false
	}
	baseURL, err := parseBaseURL(rawURL, allowLoopback)
	if err != nil {
		return nil, err
	}
	if cfg.maxResponseBytes <= 0 || cfg.maxResponseBytes > int64(math.MaxInt) {
		return nil, ErrInvalidResponseLimit
	}
	if cfg.timeout <= 0 || cfg.connectTimeout <= 0 {
		return nil, ErrClientSetup
	}
	authHeader, err := bearerHeader(accessToken)
	if err != nil {
		return nil, err
	}
	apiVersion := ""
	if cfg.hasAPIVersion {
		if !isVisibleASCII(cfg.apiVersion) {
			return nil, ErrInvalidAPIVersion
		}
		apiVersion = cfg.apiVersion
	}

	dialer := &net.Dialer{
		Timeout:   cfg.connectTimeout,
		KeepAlive: 30 * time.Second,
	}
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   cfg.connectTimeout,
		ExpectContinueTimeout: 1 * time.Second,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
	}
	if baseURL.Scheme == "http" {
		transport.Proxy = nil
		transport.DialContext = loopbackDialContext(dialer)
	}

	return &Client{
		transport:        transport,
		timeout:          cfg.timeout,
		baseURL:          baseURL,
		secret:           func() string { return authHeader },
		apiVersion:       apiVersion,
		maxResponseBytes: cfg.maxResponseBytes,
	}, nil
}

// NewSandboxClient constructs a Polar API client targeting
// [EnvironmentSandbox] by default.
func NewSandboxClient(accessToken string, opts ...ClientOption) (*Client, error) {
	allOpts := make([]ClientOption, 0, len(opts)+1)
	allOpts = append(allOpts, WithEnvironment(EnvironmentSandbox))
	allOpts = append(allOpts, opts...)
	return NewClient(accessToken, allOpts...)
}

// String formats c without exposing credentials or endpoint details.
func (c Client) String() string {
	return fmt.Sprintf("Client{maxResponseBytes: %d}", c.maxResponseBytes)
}

// GoString formats c for %#v without exposing credentials or endpoint details.
func (c Client) GoString() string {
	return fmt.Sprintf("polar.Client{maxResponseBytes: %d}", c.maxResponseBytes)
}

// Format implements [fmt.Formatter] so every fmt verb on both Client values and
// *Client pointers omits credentials.
func (c Client) Format(f fmt.State, verb rune) {
	if verb == 'v' && f.Flag('#') {
		_, _ = io.WriteString(f, c.GoString())
		return
	}
	_, _ = io.WriteString(f, c.String())
}

// LogValue implements [slog.LogValuer] so structured logs never record
// credentials for either Client values or *Client pointers.
func (c Client) LogValue() slog.Value {
	return slog.GroupValue(slog.Int64("max_response_bytes", c.maxResponseBytes))
}

// CreateCheckoutSession validates req and submits POST /v1/checkouts/.
func (c *Client) CreateCheckoutSession(ctx context.Context, req *CreateCheckoutRequest) (*CheckoutSession, error) {
	if err := c.checkReady(ctx); err != nil {
		return nil, err
	}
	if err := req.validate(); err != nil {
		return nil, err
	}
	var session CheckoutSession
	if err := c.post(ctx, checkoutSessionsPath, req, &session); err != nil {
		return nil, err
	}
	return &session, nil
}

// CreateCustomerSession validates req and submits POST /v1/customer-sessions/.
func (c *Client) CreateCustomerSession(ctx context.Context, req *CreateCustomerSessionRequest) (*CustomerSession, error) {
	if err := c.checkReady(ctx); err != nil {
		return nil, err
	}
	if err := req.validate(); err != nil {
		return nil, err
	}
	var session CustomerSession
	if err := c.post(ctx, customerSessionsPath, req, &session); err != nil {
		return nil, err
	}
	return &session, nil
}

func (c *Client) checkReady(ctx context.Context) error {
	if c == nil || c.transport == nil || c.timeout <= 0 || c.baseURL == nil ||
		c.secret == nil || c.secret() == "" || c.maxResponseBytes <= 0 {
		return ErrClientSetup
	}
	if ctx == nil {
		return &FieldError{Field: "ctx", Err: ErrInvalidRequest}
	}
	return nil
}

func (c *Client) post(ctx context.Context, path string, reqBody any, dst any) error {
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return ErrInvalidJSON
	}

	endpoint := *c.baseURL
	endpoint.Path = path
	endpoint.RawPath = ""
	endpoint.RawQuery = ""
	endpoint.Fragment = ""

	reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint.String(), bytes.NewReader(payload))
	if err != nil {
		return ErrClientSetup
	}
	httpReq.Header.Set("Authorization", c.secret())
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	if c.apiVersion != "" {
		httpReq.Header.Set("Polar-Version", c.apiVersion)
	}

	// Execute directly over http.Transport so redirects are never followed and
	// malformed Location headers on 3xx responses still report *APIStatusError.
	resp, err := c.transport.RoundTrip(httpReq)
	if err != nil {
		return ErrTransport
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return &APIStatusError{Status: resp.StatusCode}
	}

	body, err := readBoundedResponse(resp.Body, c.maxResponseBytes)
	if err != nil {
		return err
	}
	return decodeStrictJSON(body, dst)
}

func readBoundedResponse(body io.Reader, maxBytes int64) ([]byte, error) {
	var out []byte
	var buf [32 * 1024]byte
	emptyReads := 0
	for {
		n, err := body.Read(buf[:])
		if n > 0 {
			emptyReads = 0
			remaining := maxBytes - int64(len(out))
			if int64(n) > remaining {
				return nil, &ResponseTooLargeError{MaxBytes: maxBytes}
			}
			out = append(out, buf[:n]...)
		} else if err == nil {
			emptyReads++
			if emptyReads >= maxConsecutiveEmptyReads {
				return nil, ErrTransport
			}
			continue
		}
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return nil, ErrTransport
		}
	}
}

func bearerHeader(token string) (string, error) {
	if !isVisibleASCII(token) {
		return "", ErrInvalidAccessToken
	}
	return "Bearer " + token, nil
}

func isVisibleASCII(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 0x21 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

func loopbackDialContext(dialer *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, ErrTransport
		}
		switch {
		case host == "127.0.0.1" || host == "::1":
			return dialer.DialContext(ctx, network, net.JoinHostPort(host, port))
		case asciiEqualFold(host, "localhost"):
			conn, err4 := dialer.DialContext(ctx, network, net.JoinHostPort("127.0.0.1", port))
			if err4 == nil {
				return conn, nil
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort("::1", port))
		default:
			return nil, ErrTransport
		}
	}
}
