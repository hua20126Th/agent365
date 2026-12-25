package mcp

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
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
