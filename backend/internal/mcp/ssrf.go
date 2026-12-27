package mcp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var errUnsafeAddress = errors.New("MCP endpoint 指向非公网地址")

type ipResolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

type systemIPResolver struct{}

type dialContextFunc func(
	ctx context.Context,
	network string,
	address string,
) (net.Conn, error)

func (systemIPResolver) LookupIPAddr(
	ctx context.Context,
	host string,
) ([]net.IPAddr, error) {
	return net.DefaultResolver.LookupIPAddr(ctx, host)
}

// newSafeHTTPClient 创建带 SSRF 防护的 HTTP 客户端。
// 所有 DNS 结果必须通过公网 IP 校验，实际连接直接使用已校验的 IP。

// newSafeHTTPClient 创建带 SSRF 防护的 HTTP 客户端。
// 生产环境使用系统 DNS 和真实网络拨号。
func newSafeHTTPClient(timeout time.Duration) *http.Client {
	return newSafeHTTPClientWithDependencies(
		timeout,
		systemIPResolver{},
		(&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
	)
}

// newSafeHTTPClientWithDependencies 支持注入 DNS Resolver 和拨号函数，
// 便于对 SSRF 防护逻辑进行隔离测试。
func newSafeHTTPClientWithDependencies(
	timeout time.Duration,
	resolver ipResolver,
	dialContext dialContextFunc,
) *http.Client {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	if resolver == nil {
		resolver = systemIPResolver{}
	}
	if dialContext == nil {
		dialer := &net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}
		dialContext = dialer.DialContext
	}

	transport := &http.Transport{
		Proxy:                 nil,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		IdleConnTimeout:       30 * time.Second,
		MaxIdleConns:          20,
		MaxIdleConnsPerHost:   5,
		MaxConnsPerHost:       10,
		DialContext: func(
			ctx context.Context,
			network string,
			address string,
		) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, fmt.Errorf("MCP 地址格式无效: %w", err)
			}

			ips, err := resolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, fmt.Errorf("MCP DNS 解析失败: %w", err)
			}
			if len(ips) == 0 {
				return nil, errors.New("MCP DNS 没有返回 IP")
			}

			// 先校验全部 DNS 结果，确保不会尝试连接混合结果中的内网地址。
			for _, item := range ips {
				if !isPublicIP(item.IP) {
					return nil, errUnsafeAddress
				}
			}

			var lastErr error
			for _, item := range ips {
				target := net.JoinHostPort(item.IP.String(), port)
				conn, dialErr := dialContext(ctx, network, target)
				if dialErr == nil {
					return conn, nil
				}
				lastErr = dialErr
			}

			if lastErr == nil {
				return nil, errors.New("MCP DNS 没有可用 IP")
			}
			return nil, lastErr
		},
	}

	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(
			req *http.Request,
			via []*http.Request,
		) error {
			return errors.New("MCP endpoint 不允许 HTTP 重定向")
		},
	}
}

// validatePublicHost 校验主机名解析出的所有 IP。
func validatePublicHost(
	ctx context.Context,
	resolver ipResolver,
	host string,
) error {
	host = strings.TrimSuffix(strings.TrimSpace(host), ".")
	if host == "" {
		return errUnsafeAddress
	}

	if ip := net.ParseIP(host); ip != nil {
		if !isPublicIP(ip) {
			return errUnsafeAddress
		}
		return nil
	}

	if resolver == nil {
		return errors.New("MCP DNS Resolver 未配置")
	}

	ips, err := resolver.LookupIPAddr(ctx, host)
	if err != nil {
		return fmt.Errorf("MCP DNS 解析失败: %w", err)
	}
	if len(ips) == 0 {
		return errors.New("MCP DNS 没有返回 IP")
	}

	// 只要 DNS 返回结果中包含非公网地址，就整体拒绝。
	for _, item := range ips {
		if !isPublicIP(item.IP) {
			return errUnsafeAddress
		}
	}

	return nil
}

// isPublicIP 只允许公网单播地址。
// 除 Go 标准库识别的私有、环回、链路本地地址外，
// 进一步拒绝常见的特殊用途和文档保留网段。
func isPublicIP(ip net.IP) bool {
	if ip == nil {
		return false
	}

	parsed, err := netip.ParseAddr(ip.String())
	if err != nil {
		return false
	}

	parsed = parsed.Unmap()

	if !parsed.IsValid() ||
		!parsed.IsGlobalUnicast() ||
		parsed.IsPrivate() ||
		parsed.IsLoopback() ||
		parsed.IsLinkLocalUnicast() ||
		parsed.IsLinkLocalMulticast() ||
		parsed.IsMulticast() ||
		parsed.IsUnspecified() {
		return false
	}

	if parsed.Is4() {
		return !matchesPrefix(parsed, []string{
			"0.0.0.0/8",
			"10.0.0.0/8",
			"100.64.0.0/10",
			"127.0.0.0/8",
			"169.254.0.0/16",
			"172.16.0.0/12",
			"192.0.0.0/24",
			"192.0.2.0/24",
			"192.88.99.0/24",
			"192.168.0.0/16",
			"198.18.0.0/15",
			"198.51.100.0/24",
			"203.0.113.0/24",
			"224.0.0.0/4",
			"240.0.0.0/4",
		})
	}

	// IPv6 仅允许 2000::/3 全球单播空间。
	if !mustBeInPrefix(parsed, "2000::/3") {
		return false
	}

	return !matchesPrefix(parsed, []string{
		"2001::/23",
		"2001:db8::/32",
		"2002::/16",
		"3fff::/20",
	})
}

func matchesPrefix(addr netip.Addr, prefixes []string) bool {
	for _, value := range prefixes {
		prefix, err := netip.ParsePrefix(value)
		if err == nil && prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func mustBeInPrefix(addr netip.Addr, value string) bool {
	prefix, err := netip.ParsePrefix(value)
	return err == nil && prefix.Contains(addr)
}

// validateSafeEndpoint 在建立网络连接前检查 Endpoint。
func validateSafeEndpoint(endpoint string) error {
	u, err := url.ParseRequestURI(endpoint)
	if err != nil {
		return ErrInvalidInput
	}

	if (u.Scheme != "http" && u.Scheme != "https") ||
		u.Hostname() == "" ||
		u.User != nil {
		return ErrInvalidInput
	}

	host := u.Hostname()
	if _, err := validateEndpointPort(u); err != nil {
		return ErrInvalidInput
	}

	return validatePublicHost(
		context.Background(),
		systemIPResolver{},
		host,
	)
}

func validateEndpointPort(u *url.URL) (string, error) {
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			return "443", nil
		}
		return "80", nil
	}

	value, err := strconv.Atoi(port)
	if err != nil || value < 1 || value > 65535 {
		return "", ErrInvalidInput
	}
	return port, nil
}

// validateLocalEndpoint 只允许明确指定的本机 MCP Endpoint。
// 不解析 DNS，不接受域名、HTTPS 或其他内网地址。
func validateLocalEndpoint(endpoint string) error {
	u, err := url.ParseRequestURI(endpoint)
	if err != nil {
		return ErrInvalidInput
	}

	if u.Scheme != "http" ||
		u.User != nil ||
		u.Hostname() == "" {
		return ErrInvalidInput
	}

	host := strings.ToLower(u.Hostname())
	if host != "127.0.0.1" && host != "::1" {
		return ErrInvalidInput
	}

	if _, err := validateEndpointPort(u); err != nil {
		return ErrInvalidInput
	}

	return nil
}

// newLocalHTTPClient 创建仅用于开发环境的本机 MCP HTTP Client。
// 实际拨号时再次校验主机名，不进行 DNS 解析。
func newLocalHTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}

	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}

	transport := &http.Transport{
		Proxy:                 nil,
		ForceAttemptHTTP2:     false,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
		IdleConnTimeout:       30 * time.Second,
		MaxIdleConns:          20,
		MaxIdleConnsPerHost:   5,
		MaxConnsPerHost:       10,
		DialContext: func(
			ctx context.Context,
			network string,
			address string,
		) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, fmt.Errorf("MCP 本机地址格式无效: %w", err)
			}

			// 再次检查实际拨号目标，禁止域名和其他 IP。
			if host != "127.0.0.1" && host != "::1" {
				return nil, errUnsafeAddress
			}

			if _, err := strconv.Atoi(port); err != nil {
				return nil, ErrInvalidInput
			}

			return dialer.DialContext(
				ctx,
				network,
				net.JoinHostPort(host, port),
			)
		},
	}

	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(
			req *http.Request,
			via []*http.Request,
		) error {
			return errors.New("MCP 本机开发 Endpoint 不允许 HTTP 重定向")
		},
	}
}
