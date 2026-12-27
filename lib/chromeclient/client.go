package chromeclient

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

const (
	defaultTimeout    = 15 * time.Second
	maxResponseBytes  = 512 * 1024
	maxTargetURLLen   = 4096
	defaultUserAgent  = "Jeff-Panel-CloudBrowser/1.0"
)

var (
	metadataV4Prefix = netip.MustParsePrefix("169.254.0.0/16")
	linkLocalV6      = netip.MustParsePrefix("fe80::/10")
	awsIMDSv6        = netip.MustParseAddr("fd00:ec2::254")
	privatePrefixes  = []netip.Prefix{
		netip.MustParsePrefix("127.0.0.0/8"),
		netip.MustParsePrefix("10.0.0.0/8"),
		netip.MustParsePrefix("172.16.0.0/12"),
		netip.MustParsePrefix("192.168.0.0/16"),
		netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("0.0.0.0/8"),
		netip.MustParsePrefix("::1/128"),
		netip.MustParsePrefix("::/128"),
		netip.MustParsePrefix("fc00::/7"),
	}
	blockedMetadataHosts = map[string]struct{}{
		"metadata.google.internal": {},
		"metadata.goog":            {},
		"metadata":                 {},
		"instance-data":            {},
	}
)

// Options configures a cloud browser gateway client.
type Options struct {
	AllowLoopback      bool
	InsecureSkipVerify bool
	Timeout            time.Duration
	HTTPClient         *http.Client // optional override for tests
}

// APIError represents an error returned by the Jeff-Chrome / AnGe-Chrome HTTP API.
type APIError struct {
	StatusCode int
	Code       string
	Message    string
}

func (e *APIError) Error() string {
	if e.Message != "" && e.Code != "" {
		return fmt.Sprintf("cloud browser API HTTP %d (%s): %s", e.StatusCode, e.Code, e.Message)
	}
	if e.Message != "" {
		return fmt.Sprintf("cloud browser API HTTP %d: %s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("cloud browser API HTTP %d", e.StatusCode)
}

// HealthResponse matches GET /api/v1/health.
type HealthResponse struct {
	OK              bool     `json:"ok"`
	Version         string   `json:"version"`
	BrandName       string   `json:"brandName,omitempty"`
	Driver          string   `json:"driver"`
	PoolEnabled     bool     `json:"poolEnabled"`
	TargetContainer string   `json:"targetContainer"`
	State           string   `json:"state"`
	Capabilities    []string `json:"capabilities,omitempty"`
}

// WhoAmIResponse matches GET /api/v1/whoami.
type WhoAmIResponse struct {
	OK                 bool     `json:"ok"`
	Version            string   `json:"version,omitempty"`
	BrandName          string   `json:"brandName,omitempty"`
	Driver             string   `json:"driver,omitempty"`
	KeyID              string   `json:"keyId,omitempty"`
	KeyName            string   `json:"keyName,omitempty"`
	Namespace          string   `json:"namespace,omitempty"`
	EffectiveNamespace string   `json:"effectiveNamespace,omitempty"`
	DefaultUIMode      string   `json:"defaultUiMode,omitempty"`
	SingleTabMode      bool     `json:"singleTabMode"`
	IdleTimeoutSec     int      `json:"idleTimeoutSec,omitempty"`
	State              string   `json:"state,omitempty"`
	Capabilities       []string `json:"capabilities,omitempty"`
}

// StatusResponse matches GET /api/v1/status.
type StatusResponse struct {
	State              string `json:"state"`
	ActiveWS           int    `json:"activeWs"`
	LastActiveAt       int64  `json:"lastActiveAt"`
	IdleTimeoutSec     int    `json:"idleTimeoutSec"`
	DisconnectGraceSec int    `json:"disconnectGraceSec"`
	SleepInSec         *int   `json:"sleepInSec"`
	KeepAliveUntil     *int64 `json:"keepAliveUntil"`
	LastError          string `json:"lastError"`
	SingleTabMode      *bool  `json:"singleTabMode,omitempty"`
}

// TicketRequest matches POST /api/v1/tickets.
type TicketRequest struct {
	TargetURL    string `json:"targetUrl,omitempty"`
	OperatorID   string `json:"operatorId,omitempty"`
	UserID       string `json:"userId,omitempty"`
	Caller       string `json:"caller,omitempty"`
	WakeNow      bool   `json:"wakeNow"`
	KeepAliveMin int    `json:"keepAliveMin,omitempty"`
}

// TicketResponse matches POST /api/v1/tickets response.
type TicketResponse struct {
	Ticket        string `json:"ticket"`
	ExpiresIn     int    `json:"expiresIn"`
	State         string `json:"state"`
	LaunchPath    string `json:"launchPath"`
	SingleTabMode bool   `json:"singleTabMode"`
	UIMode        string `json:"uiMode,omitempty"`
}

// OpenRequest matches POST /api/v1/open.
type OpenRequest struct {
	URL     string `json:"url"`
	UserID  string `json:"userId,omitempty"`
	WakeNow bool   `json:"wakeNow"`
}

// OpenResponse matches POST /api/v1/open response.
type OpenResponse struct {
	OK            bool   `json:"ok"`
	State         string `json:"state"`
	URL           string `json:"url"`
	SingleTabMode bool   `json:"singleTabMode"`
}

// StateResponse matches POST /api/v1/wake and POST /api/v1/sleep.
type StateResponse struct {
	State string `json:"state"`
}

// KeepAliveResponse matches POST /api/v1/keepalive.
type KeepAliveResponse struct {
	KeepAliveUntil *int64 `json:"keepAliveUntil"`
}

// Client communicates with a Jeff-Chrome / AnGe-Chrome gateway over HTTP JSON APIs.
type Client struct {
	baseURL   string
	apiSecret string
	httpCli   *http.Client
}

func hasControlChars(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func isMetadataIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	addr = addr.Unmap()
	if metadataV4Prefix.Contains(addr) || linkLocalV6.Contains(addr) || addr == awsIMDSv6 {
		return true
	}
	return false
}

func isPrivateOrLoopbackIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	addr = addr.Unmap()
	if isMetadataIP(ip) || addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsUnspecified() || addr.IsMulticast() {
		return true
	}
	for _, pfx := range privatePrefixes {
		if pfx.Contains(addr) {
			return true
		}
	}
	return false
}

func isBlockedMetadataHost(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if _, ok := blockedMetadataHosts[h]; ok {
		return true
	}
	return false
}

func isLocalHostname(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	return h == "localhost" || strings.HasSuffix(h, ".localhost")
}

// ValidateEndpointURL validates a gateway PublicURL or InternalURL against protocol and SSRF rules.
func ValidateEndpointURL(raw string, allowLoopback bool) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("URL 不能为空")
	}
	if len(s) > 255 || hasControlChars(s) {
		return "", errors.New("URL 格式非法")
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", fmt.Errorf("URL 解析失败: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", errors.New("仅支持 http 或 https 协议")
	}
	if u.User != nil {
		return "", errors.New("URL 不允许内嵌账号密码")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("服务地址不允许包含查询参数或锚点")
	}
	host := u.Hostname()
	if host == "" {
		return "", errors.New("URL 缺少主机名")
	}
	if isBlockedMetadataHost(host) {
		return "", errors.New("禁止访问云元数据地址")
	}
	if ip := net.ParseIP(host); ip != nil {
		if isMetadataIP(ip) {
			return "", errors.New("禁止访问链路本地或云元数据地址")
		}
		if !allowLoopback && isPrivateOrLoopbackIP(ip) {
			return "", errors.New("当前未开启允许内网/本机控制地址，禁止访问私网 IP")
		}
	} else if !allowLoopback && isLocalHostname(host) {
		return "", errors.New("当前未开启允许内网/本机控制地址，禁止访问 localhost")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	return strings.TrimRight(u.String(), "/"), nil
}

// ValidateTargetURL validates a target website URL passed to /launch or /open.
// Empty string is permitted (opens the cloud browser desktop without navigating).
func ValidateTargetURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if len(s) > maxTargetURLLen || hasControlChars(s) {
		return "", errors.New("目标网址非法或过长")
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", errors.New("目标网址格式无效")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", errors.New("云浏览器仅支持打开 http/https 网址")
	}
	host := u.Hostname()
	if host == "" {
		return "", errors.New("目标网址缺少域名或主机")
	}
	if isBlockedMetadataHost(host) {
		return "", errors.New("禁止访问云元数据地址")
	}
	if ip := net.ParseIP(host); ip != nil && isMetadataIP(ip) {
		return "", errors.New("禁止访问云元数据或链路本地地址")
	}
	return u.String(), nil
}

// BuildLaunchURL safely combines PublicURL with a gateway-issued launchPath ("/launch?ticket=...").
func BuildLaunchURL(publicURL, launchPath string) (string, error) {
	base := strings.TrimRight(strings.TrimSpace(publicURL), "/")
	lp := strings.TrimSpace(launchPath)
	if base == "" {
		return "", errors.New("公网访问地址未配置")
	}
	if !strings.HasPrefix(lp, "/") || strings.HasPrefix(lp, "//") || hasControlChars(lp) {
		return "", errors.New("网关返回了非法的 launchPath")
	}
	return base + lp, nil
}

// New constructs a validated cloud browser API client.
func New(baseURL, apiSecret string, opts Options) (*Client, error) {
	cleanBase, err := ValidateEndpointURL(baseURL, opts.AllowLoopback)
	if err != nil {
		return nil, err
	}
	secret := strings.TrimSpace(apiSecret)
	if secret == "" {
		return nil, errors.New("API 密钥不能为空")
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}

	httpCli := opts.HTTPClient
	if httpCli == nil {
		dialer := &net.Dialer{
			Timeout:   6 * time.Second,
			KeepAlive: 30 * time.Second,
		}
		allowLoopback := opts.AllowLoopback
		transport := &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				host, port, splitErr := net.SplitHostPort(addr)
				if splitErr != nil {
					return nil, splitErr
				}
				if isBlockedMetadataHost(host) {
					return nil, errors.New("blocked cloud metadata host")
				}
				ips, lookupErr := net.DefaultResolver.LookupIPAddr(ctx, host)
				if lookupErr != nil {
					return nil, lookupErr
				}
				if len(ips) == 0 {
					return nil, fmt.Errorf("no IP resolved for %s", host)
				}
				for _, ipAddr := range ips {
					if isMetadataIP(ipAddr.IP) {
						return nil, fmt.Errorf("blocked metadata IP %s", ipAddr.IP.String())
					}
					if !allowLoopback && isPrivateOrLoopbackIP(ipAddr.IP) {
						return nil, fmt.Errorf("blocked private/loopback IP %s (enable allowLoopback to allow)", ipAddr.IP.String())
					}
				}
				var lastErr error
				for _, ipAddr := range ips {
					conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ipAddr.IP.String(), port))
					if dialErr == nil {
						return conn, nil
					}
					lastErr = dialErr
				}
				if lastErr != nil {
					return nil, lastErr
				}
				return nil, fmt.Errorf("failed to dial %s", addr)
			},
			TLSClientConfig: &tls.Config{
				MinVersion:         tls.VersionTLS12,
				InsecureSkipVerify: opts.InsecureSkipVerify,
			},
			MaxIdleConns:          8,
			IdleConnTimeout:       30 * time.Second,
			TLSHandshakeTimeout:   6 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
		}
		httpCli = &http.Client{
			Timeout:   timeout,
			Transport: transport,
			// Never follow redirects so Authorization: Bearer <secret> can never leak across origins.
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return errors.New("redirects are disabled for cloud browser API requests")
			},
		}
	}

	return &Client{
		baseURL:   cleanBase,
		apiSecret: secret,
		httpCli:   httpCli,
	}, nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, reqBody any, out any) error {
	var bodyReader io.Reader
	if reqBody != nil {
		raw, err := json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
		bodyReader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiSecret)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", defaultUserAgent)
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpCli.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := &APIError{StatusCode: resp.StatusCode}
		var errDoc struct {
			Error   string `json:"error"`
			Message string `json:"message"`
		}
		if json.Unmarshal(body, &errDoc) == nil && (errDoc.Error != "" || errDoc.Message != "") {
			apiErr.Code = errDoc.Error
			apiErr.Message = errDoc.Message
		} else {
			apiErr.Message = strings.TrimSpace(string(body))
			if len(apiErr.Message) > 160 {
				apiErr.Message = apiErr.Message[:160]
			}
		}
		return apiErr
	}

	if out != nil && len(bytes.TrimSpace(body)) > 0 {
		if err := json.Unmarshal(body, out); err != nil {
			return fmt.Errorf("decode response JSON: %w", err)
		}
	}
	return nil
}

func (c *Client) Health(ctx context.Context) (*HealthResponse, error) {
	var out HealthResponse
	if err := c.doJSON(ctx, http.MethodGet, "/api/v1/health", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) WhoAmI(ctx context.Context) (*WhoAmIResponse, error) {
	var out WhoAmIResponse
	if err := c.doJSON(ctx, http.MethodGet, "/api/v1/whoami", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) Status(ctx context.Context, userID string) (*StatusResponse, error) {
	path := "/api/v1/status"
	if uid := strings.TrimSpace(userID); uid != "" {
		path += "?userId=" + url.QueryEscape(uid)
	}
	var out StatusResponse
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) CreateTicket(ctx context.Context, req TicketRequest) (*TicketResponse, error) {
	var out TicketResponse
	if err := c.doJSON(ctx, http.MethodPost, "/api/v1/tickets", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) OpenURL(ctx context.Context, req OpenRequest) (*OpenResponse, error) {
	var out OpenResponse
	if err := c.doJSON(ctx, http.MethodPost, "/api/v1/open", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) Wake(ctx context.Context, userID string) (*StateResponse, error) {
	payload := map[string]string{}
	if uid := strings.TrimSpace(userID); uid != "" {
		payload["userId"] = uid
	}
	var out StateResponse
	if err := c.doJSON(ctx, http.MethodPost, "/api/v1/wake", payload, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) Sleep(ctx context.Context, userID string) (*StateResponse, error) {
	payload := map[string]string{}
	if uid := strings.TrimSpace(userID); uid != "" {
		payload["userId"] = uid
	}
	var out StateResponse
	if err := c.doJSON(ctx, http.MethodPost, "/api/v1/sleep", payload, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) KeepAlive(ctx context.Context, userID string, minutes int) (*KeepAliveResponse, error) {
	payload := map[string]any{
		"minutes": minutes,
	}
	if uid := strings.TrimSpace(userID); uid != "" {
		payload["userId"] = uid
	}
	var out KeepAliveResponse
	if err := c.doJSON(ctx, http.MethodPost, "/api/v1/keepalive", payload, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
