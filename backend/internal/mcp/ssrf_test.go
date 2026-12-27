package mcp

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"
)

type fakeIPResolver struct {
	ips []net.IPAddr
	err error
}

func (f fakeIPResolver) LookupIPAddr(
	ctx context.Context,
	host string,
) ([]net.IPAddr, error) {
	return f.ips, f.err
}

func TestIsPublicIP(t *testing.T) {
	tests := []struct {
		name string
		ip   string
		want bool
	}{
		{"公网 IPv4", "8.8.8.8", true},
		{"公网 IPv6", "2606:4700:4700::1111", true},
		{"环回地址", "127.0.0.1", false},
		{"私有地址", "10.0.0.1", false},
		{"私有地址二", "192.168.1.1", false},
		{"链路本地", "169.254.169.254", false},
		{"文档保留地址", "192.0.2.1", false},
		{"组播地址", "224.0.0.1", false},
		{"未指定地址", "0.0.0.0", false},
		{"IPv4 映射环回地址", "::ffff:127.0.0.1", false},
		{"IPv6 环回地址", "::1", false},
		{"IPv6 文档地址", "2001:db8::1", false},
		{"共享地址空间", "100.64.0.1", false},
		{"基准测试地址", "198.18.0.1", false},
		{"文档保留地址二", "203.0.113.1", false},
		{"保留 IPv4 地址", "240.0.0.1", false},
		{"IPv6 唯一本地地址", "fc00::1", false},
		{"IPv6 6to4 地址", "2002::1", false},
		{"IPv6 特殊用途地址", "2001:2::1", false},
		{"IPv4 映射公网 IPv6", "::ffff:8.8.8.8", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := isPublicIP(net.ParseIP(tt.ip))
			if got != tt.want {
				t.Fatalf("isPublicIP(%s) = %v, want %v", tt.ip, got, tt.want)
			}
		})
	}
}

func TestValidatePublicHost(t *testing.T) {
	tests := []struct {
		name    string
		ips     []net.IPAddr
		wantErr bool
	}{
		{
			name: "全部公网地址",
			ips: []net.IPAddr{
				{IP: net.ParseIP("8.8.8.8")},
				{IP: net.ParseIP("1.1.1.1")},
			},
		},
		{
			name: "包含内网地址",
			ips: []net.IPAddr{
				{IP: net.ParseIP("8.8.8.8")},
				{IP: net.ParseIP("10.0.0.1")},
			},
			wantErr: true,
		},
		{
			name:    "空解析结果",
			ips:     nil,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resolver := fakeIPResolver{ips: tt.ips}

			err := validatePublicHost(
				context.Background(),
				resolver,
				"example.test",
			)

			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidatePublicHostRejectsPrivateLiteral(t *testing.T) {
	err := validatePublicHost(
		context.Background(),
		systemIPResolver{},
		"127.0.0.1",
	)
	if err == nil {
		t.Fatal("expected private IP to be rejected")
	}
}

// 测试 HTTP 重定向策略。
func TestSafeHTTPClientRejectsRedirect(t *testing.T) {
	redirectServer := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/target", http.StatusFound)
		},
	))
	defer redirectServer.Close()

	client := newSafeHTTPClient(3 * time.Second)

	// 测试使用自定义 Transport，避免本地测试地址被生产 SSRF 规则拦截。
	client.Transport = redirectServer.Client().Transport

	_, err := client.Get(redirectServer.URL)
	if err == nil {
		t.Fatal("expected redirect to be rejected")
	}

	if !errors.Is(err, http.ErrUseLastResponse) &&
		!containsText(err.Error(), "不允许 HTTP 重定向") {
		t.Fatalf("unexpected redirect error: %v", err)
	}
}

// 测试客户端整体请求超时。
func TestSafeHTTPClientTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(500 * time.Millisecond):
				w.WriteHeader(http.StatusOK)
			}
		},
	))
	defer server.Close()

	client := newSafeHTTPClient(50 * time.Millisecond)
	client.Transport = server.Client().Transport

	start := time.Now()
	_, err := client.Get(server.URL)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected request timeout")
	}

	if elapsed > 400*time.Millisecond {
		t.Fatalf("timeout took too long: %v", elapsed)
	}
}

// 测试生产 HTTP Client 不读取系统代理配置。
func TestSafeHTTPClientDisablesProxy(t *testing.T) {
	client := newSafeHTTPClient(3 * time.Second)

	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatal("expected *http.Transport")
	}

	if transport.Proxy != nil {
		t.Fatal("expected proxy to be disabled")
	}
}

// 确认环境代理变量不会改变客户端的代理配置。
func TestSafeHTTPClientIgnoresEnvironmentProxy(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:8888")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:8888")
	t.Setenv("ALL_PROXY", "http://127.0.0.1:8888")

	client := newSafeHTTPClient(3 * time.Second)
	transport := client.Transport.(*http.Transport)

	if transport.Proxy != nil {
		t.Fatal("environment proxy should not be used")
	}

	_ = os.Getenv("HTTP_PROXY")
}

func containsText(value, substr string) bool {
	return len(substr) > 0 &&
		len(value) >= len(substr) &&
		func() bool {
			for i := 0; i <= len(value)-len(substr); i++ {
				if value[i:i+len(substr)] == substr {
					return true
				}
			}
			return false
		}()
}

// 测试 MCP Endpoint 安全校验。
func TestValidateSafeEndpoint(t *testing.T) {
	tests := []struct {
		name     string
		endpoint string
		wantErr  bool
	}{
		{
			name:     "合法公网 IPv4 HTTP",
			endpoint: "http://8.8.8.8:8080/mcp",
		},
		{
			name:     "合法公网 IPv4 HTTPS",
			endpoint: "https://1.1.1.1/mcp",
		},
		{
			name:     "拒绝私有 IPv4",
			endpoint: "http://192.168.1.1/mcp",
			wantErr:  true,
		},
		{
			name:     "拒绝环回地址",
			endpoint: "http://127.0.0.1/mcp",
			wantErr:  true,
		},
		{
			name:     "拒绝 FTP 协议",
			endpoint: "ftp://8.8.8.8/mcp",
			wantErr:  true,
		},
		{
			name:     "拒绝缺少主机名",
			endpoint: "http:///mcp",
			wantErr:  true,
		},
		{
			name:     "拒绝 URL 用户信息",
			endpoint: "http://user:password@8.8.8.8/mcp",
			wantErr:  true,
		},
		{
			name:     "拒绝超出范围的端口",
			endpoint: "http://8.8.8.8:65536/mcp",
			wantErr:  true,
		},
		{
			name:     "拒绝零端口",
			endpoint: "http://8.8.8.8:0/mcp",
			wantErr:  true,
		},
		{
			name:     "拒绝空 Endpoint",
			endpoint: "",
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateSafeEndpoint(tt.endpoint)

			if (err != nil) != tt.wantErr {
				t.Fatalf(
					"validateSafeEndpoint(%q) error = %v, wantErr = %v",
					tt.endpoint,
					err,
					tt.wantErr,
				)
			}
		})
	}
}

// 测试 MCP Endpoint 端口解析。
func TestValidateEndpointPort(t *testing.T) {
	tests := []struct {
		name    string
		url     url.URL
		want    string
		wantErr bool
	}{
		{
			name: "HTTP 默认端口",
			url: url.URL{
				Scheme: "http",
				Host:   "example.com",
			},
			want: "80",
		},
		{
			name: "HTTPS 默认端口",
			url: url.URL{
				Scheme: "https",
				Host:   "example.com",
			},
			want: "443",
		},
		{
			name: "合法自定义端口",
			url: url.URL{
				Scheme: "http",
				Host:   "example.com:8080",
			},
			want: "8080",
		},
		{
			name: "最小合法端口",
			url: url.URL{
				Scheme: "http",
				Host:   "example.com:1",
			},
			want: "1",
		},
		{
			name: "最大合法端口",
			url: url.URL{
				Scheme: "http",
				Host:   "example.com:65535",
			},
			want: "65535",
		},
		{
			name: "拒绝零端口",
			url: url.URL{
				Scheme: "http",
				Host:   "example.com:0",
			},
			wantErr: true,
		},
		{
			name: "拒绝超出范围端口",
			url: url.URL{
				Scheme: "http",
				Host:   "example.com:65536",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := validateEndpointPort(&tt.url)

			if (err != nil) != tt.wantErr {
				t.Fatalf(
					"validateEndpointPort() error = %v, wantErr = %v",
					err,
					tt.wantErr,
				)
			}

			if !tt.wantErr && got != tt.want {
				t.Fatalf(
					"validateEndpointPort() = %q, want %q",
					got,
					tt.want,
				)
			}
		})
	}
}

func TestValidatePublicHostNormalizesHostname(t *testing.T) {
	tests := []struct {
		name string
		host string
	}{
		{
			name: "去除首尾空格",
			host: " example.test ",
		},
		{
			name: "去除末尾点号",
			host: "example.test.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resolver := fakeIPResolver{
				ips: []net.IPAddr{
					{IP: net.ParseIP("8.8.8.8")},
				},
			}

			err := validatePublicHost(
				context.Background(),
				resolver,
				tt.host,
			)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

// countingIPResolver 用于记录 DNS 解析调用次数。
type countingIPResolver struct {
	ips   []net.IPAddr
	err   error
	calls int
	host  string
}

func (r *countingIPResolver) LookupIPAddr(
	ctx context.Context,
	host string,
) ([]net.IPAddr, error) {
	r.calls++
	r.host = host
	return r.ips, r.err
}

// 测试 DNS 解析失败时禁止拨号。
func TestSafeHTTPClientDialRejectsDNSFailure(t *testing.T) {
	resolver := &countingIPResolver{
		err: errors.New("mock DNS failure"),
	}

	dialCalls := 0

	client := newSafeHTTPClientWithDependencies(
		3*time.Second,
		resolver,
		func(ctx context.Context, network, address string) (net.Conn, error) {
			dialCalls++
			return nil, errors.New("mock dial")
		},
	)

	transport := client.Transport.(*http.Transport)

	_, err := transport.DialContext(
		context.Background(),
		"tcp",
		"example.test:443",
	)

	if err == nil {
		t.Fatal("expected DNS failure")
	}
	if resolver.calls != 1 {
		t.Fatalf("DNS calls = %d, want 1", resolver.calls)
	}
	if dialCalls != 0 {
		t.Fatalf("dial calls = %d, want 0", dialCalls)
	}
}

// 测试 DNS 返回空结果时禁止拨号。
func TestSafeHTTPClientDialRejectsEmptyDNSResult(t *testing.T) {
	resolver := &countingIPResolver{}

	dialCalls := 0

	client := newSafeHTTPClientWithDependencies(
		3*time.Second,
		resolver,
		func(ctx context.Context, network, address string) (net.Conn, error) {
			dialCalls++
			return nil, errors.New("mock dial")
		},
	)

	transport := client.Transport.(*http.Transport)

	_, err := transport.DialContext(
		context.Background(),
		"tcp",
		"example.test:443",
	)

	if err == nil {
		t.Fatal("expected empty DNS result to be rejected")
	}
	if resolver.calls != 1 {
		t.Fatalf("DNS calls = %d, want 1", resolver.calls)
	}
	if dialCalls != 0 {
		t.Fatalf("dial calls = %d, want 0", dialCalls)
	}
}

// 测试 DNS 同时返回公网和内网地址时整体拒绝。
func TestSafeHTTPClientDialRejectsMixedDNSResults(t *testing.T) {
	resolver := &countingIPResolver{
		ips: []net.IPAddr{
			{IP: net.ParseIP("8.8.8.8")},
			{IP: net.ParseIP("192.168.1.1")},
		},
	}

	dialCalls := 0

	client := newSafeHTTPClientWithDependencies(
		3*time.Second,
		resolver,
		func(ctx context.Context, network, address string) (net.Conn, error) {
			dialCalls++
			return nil, errors.New("mock dial")
		},
	)

	transport := client.Transport.(*http.Transport)

	_, err := transport.DialContext(
		context.Background(),
		"tcp",
		"example.test:443",
	)

	if err == nil {
		t.Fatal("expected mixed public/private DNS results to be rejected")
	}
	if dialCalls != 0 {
		t.Fatalf("dial calls = %d, want 0", dialCalls)
	}
}

// 测试拨号使用已经校验过的 IP，而不是原始域名。
func TestSafeHTTPClientDialUsesResolvedIP(t *testing.T) {
	resolver := &countingIPResolver{
		ips: []net.IPAddr{
			{IP: net.ParseIP("8.8.8.8")},
			{IP: net.ParseIP("1.1.1.1")},
		},
	}

	var dialAddresses []string

	client := newSafeHTTPClientWithDependencies(
		3*time.Second,
		resolver,
		func(ctx context.Context, network, address string) (net.Conn, error) {
			dialAddresses = append(dialAddresses, address)
			return nil, errors.New("mock dial failure")
		},
	)

	transport := client.Transport.(*http.Transport)

	_, err := transport.DialContext(
		context.Background(),
		"tcp",
		"example.test:443",
	)

	if err == nil {
		t.Fatal("expected mock dial failure")
	}

	if resolver.calls != 1 {
		t.Fatalf("DNS calls = %d, want 1", resolver.calls)
	}

	if resolver.host != "example.test" {
		t.Fatalf("resolved host = %q, want example.test", resolver.host)
	}

	if len(dialAddresses) != 2 {
		t.Fatalf("dial attempts = %d, want 2", len(dialAddresses))
	}

	want := []string{
		"8.8.8.8:443",
		"1.1.1.1:443",
	}

	for i, address := range dialAddresses {
		if address != want[i] {
			t.Errorf("dial address[%d] = %q, want %q", i, address, want[i])
		}
	}
}

// 测试无效拨号地址不能触发 DNS 解析。
func TestSafeHTTPClientDialRejectsInvalidAddress(t *testing.T) {
	resolver := &countingIPResolver{}

	dialCalls := 0

	client := newSafeHTTPClientWithDependencies(
		3*time.Second,
		resolver,
		func(ctx context.Context, network, address string) (net.Conn, error) {
			dialCalls++
			return nil, errors.New("mock dial")
		},
	)

	transport := client.Transport.(*http.Transport)

	_, err := transport.DialContext(
		context.Background(),
		"tcp",
		"example.test",
	)

	if err == nil {
		t.Fatal("expected invalid address to be rejected")
	}
	if resolver.calls != 0 {
		t.Fatalf("DNS calls = %d, want 0", resolver.calls)
	}
	if dialCalls != 0 {
		t.Fatalf("dial calls = %d, want 0", dialCalls)
	}
}

// 测试 HTTP Client 的默认依赖配置。
func TestSafeHTTPClientWithDependenciesDefaults(t *testing.T) {
	client := newSafeHTTPClientWithDependencies(
		0,
		nil,
		nil,
	)

	if client.Timeout != 15*time.Second {
		t.Fatalf(
			"client timeout = %v, want %v",
			client.Timeout,
			15*time.Second,
		)
	}

	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatal("expected *http.Transport")
	}

	if transport.DialContext == nil {
		t.Fatal("expected default DialContext")
	}

	// 使用环回地址，验证默认 DNS Resolver 能正常解析，
	// 并确认私有地址在实际拨号前被拒绝。
	_, err := transport.DialContext(
		context.Background(),
		"tcp",
		"127.0.0.1:443",
	)

	if err == nil {
		t.Fatal("expected loopback address to be rejected")
	}

	if !errors.Is(err, errUnsafeAddress) {
		t.Fatalf("expected errUnsafeAddress, got: %v", err)
	}
}

// 测试空 IP 和无法解析的 IP。
func TestIsPublicIPRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name string
		ip   net.IP
	}{
		{
			name: "nil IP",
			ip:   nil,
		},
		{
			name: "非法 IP 长度",
			ip:   net.IP{1, 2, 3},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if isPublicIP(tt.ip) {
				t.Fatal("expected invalid IP to be rejected")
			}
		})
	}
}

// 测试不属于 IPv6 全球单播范围的地址。
func TestIsPublicIPRejectsIPv6OutsideGlobalUnicastRange(t *testing.T) {
	ip := net.ParseIP("100::1")
	if ip == nil {
		t.Fatal("failed to parse test IPv6 address")
	}

	if isPublicIP(ip) {
		t.Fatal("expected IPv6 address outside 2000::/3 to be rejected")
	}
}

// 测试 validatePublicHost 的异常输入。
func TestValidatePublicHostRejectsInvalidInputs(t *testing.T) {
	tests := []struct {
		name string
		host string
	}{
		{
			name: "空 hostname",
			host: "",
		},
		{
			name: "只有空格",
			host: "   ",
		},
		{
			name: "只有结尾点",
			host: ".",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validatePublicHost(
				context.Background(),
				fakeIPResolver{},
				tt.host,
			)

			if !errors.Is(err, errUnsafeAddress) {
				t.Fatalf("expected errUnsafeAddress, got: %v", err)
			}
		})
	}
}

// 测试 DNS 返回 nil IP 时拒绝整个结果。
func TestValidatePublicHostRejectsNilIP(t *testing.T) {
	resolver := fakeIPResolver{
		ips: []net.IPAddr{
			{IP: net.ParseIP("8.8.8.8")},
			{IP: nil},
		},
	}

	err := validatePublicHost(
		context.Background(),
		resolver,
		"example.test",
	)

	if !errors.Is(err, errUnsafeAddress) {
		t.Fatalf("expected errUnsafeAddress, got: %v", err)
	}
}

// 测试 DNS 解析错误会保留底层错误。
func TestValidatePublicHostPreservesDNSError(t *testing.T) {
	dnsErr := errors.New("mock DNS failure")

	resolver := fakeIPResolver{
		err: dnsErr,
	}

	err := validatePublicHost(
		context.Background(),
		resolver,
		"example.test",
	)

	if !errors.Is(err, dnsErr) {
		t.Fatalf("expected wrapped DNS error, got: %v", err)
	}
}

// 测试 DNS Resolver 未配置时返回错误，而不是 panic。
func TestValidatePublicHostRejectsNilResolver(t *testing.T) {
	err := validatePublicHost(
		context.Background(),
		nil,
		"example.test",
	)

	if err == nil {
		t.Fatal("expected nil resolver to be rejected")
	}

	if !containsText(err.Error(), "Resolver 未配置") {
		t.Fatalf("unexpected error: %v", err)
	}
}

// 测试开发环境本机 MCP Endpoint 校验。
func TestValidateLocalEndpoint(t *testing.T) {
	tests := []struct {
		name     string
		endpoint string
		wantErr  bool
	}{
		{
			name:     "允许 IPv4 本机地址",
			endpoint: "http://127.0.0.1:9000/mcp",
		},
		{
			name:     "允许 IPv6 本机地址",
			endpoint: "http://[::1]:9000/mcp",
		},
		{
			name:     "拒绝 localhost 域名",
			endpoint: "http://localhost:9000/mcp",
			wantErr:  true,
		},
		{
			name:     "拒绝局域网地址",
			endpoint: "http://192.168.1.1:9000/mcp",
			wantErr:  true,
		},
		{
			name:     "拒绝公网地址",
			endpoint: "http://8.8.8.8:9000/mcp",
			wantErr:  true,
		},
		{
			name:     "拒绝 HTTPS",
			endpoint: "https://127.0.0.1:9000/mcp",
			wantErr:  true,
		},
		{
			name:     "拒绝 FTP",
			endpoint: "ftp://127.0.0.1:9000/mcp",
			wantErr:  true,
		},
		{
			name:     "拒绝 URL 用户信息",
			endpoint: "http://user:password@127.0.0.1:9000/mcp",
			wantErr:  true,
		},
		{
			name:     "拒绝零端口",
			endpoint: "http://127.0.0.1:0/mcp",
			wantErr:  true,
		},
		{
			name:     "拒绝超出范围的端口",
			endpoint: "http://127.0.0.1:65536/mcp",
			wantErr:  true,
		},
		{
			name:     "拒绝空 Endpoint",
			endpoint: "",
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateLocalEndpoint(tt.endpoint)

			if (err != nil) != tt.wantErr {
				t.Fatalf(
					"validateLocalEndpoint(%q) error = %v, wantErr = %v",
					tt.endpoint,
					err,
					tt.wantErr,
				)
			}
		})
	}
}

// 测试开发环境本机 HTTP Client 拒绝重定向。
func TestLocalHTTPClientRejectsRedirect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/target", http.StatusFound)
		},
	))
	defer server.Close()

	client := newLocalHTTPClient(3 * time.Second)

	_, err := client.Get(server.URL)
	if err == nil {
		t.Fatal("expected local HTTP client to reject redirect")
	}

	if !containsText(err.Error(), "不允许 HTTP 重定向") {
		t.Fatalf("unexpected redirect error: %v", err)
	}
}

// 确保生产环境仍然拒绝本机 MCP Endpoint。
func TestProductionEndpointStillRejectsLocalhost(t *testing.T) {
	err := validateSafeEndpoint("http://127.0.0.1:9000/mcp")

	if err == nil {
		t.Fatal("production endpoint validation must reject localhost")
	}
}
