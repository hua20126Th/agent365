package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPClientBuildAuthHeadersNone(t *testing.T) {
	client := NewMCPClient(nil)

	headers, err := client.buildAuthHeaders(&Server{
		AuthType: AuthTypeNone,
	})
	if err != nil {
		t.Fatalf("buildAuthHeaders() error = %v", err)
	}

	if len(headers) != 0 {
		t.Fatalf("expected no auth headers, got %v", headers)
	}
}

func TestMCPClientBuildAuthHeadersBearer(t *testing.T) {
	cipher := &testCredentialCipher{}
	encrypted, err := cipher.Encrypt(1, "test-bearer-token")
	if err != nil {
		t.Fatal(err)
	}

	client := NewMCPClient(cipher)

	headers, err := client.buildAuthHeaders(&Server{
		TenantID:             1,
		AuthType:             AuthTypeBearer,
		EncryptedCredentials: encrypted,
	})
	if err != nil {
		t.Fatalf("buildAuthHeaders() error = %v", err)
	}

	if got := headers.Get("Authorization"); got != "Bearer test-bearer-token" {
		t.Fatalf("Authorization = %q, want %q", got, "Bearer test-bearer-token")
	}
}

func TestMCPClientBuildAuthHeadersAPIKeyDefault(t *testing.T) {
	cipher := &testCredentialCipher{}
	encrypted, err := cipher.Encrypt(1, "test-api-key")
	if err != nil {
		t.Fatal(err)
	}

	client := NewMCPClient(cipher)

	headers, err := client.buildAuthHeaders(&Server{
		TenantID:             1,
		AuthType:             AuthTypeAPIKey,
		EncryptedCredentials: encrypted,
	})
	if err != nil {
		t.Fatalf("buildAuthHeaders() error = %v", err)
	}

	if got := headers.Get("X-API-Key"); got != "test-api-key" {
		t.Fatalf("X-API-Key = %q, want %q", got, "test-api-key")
	}
}

func TestMCPClientBuildAuthHeadersAPICustomHeader(t *testing.T) {
	cipher := &testCredentialCipher{}
	encrypted, err := cipher.Encrypt(1, "custom-api-key")
	if err != nil {
		t.Fatal(err)
	}

	client := NewMCPClient(cipher)

	headers, err := client.buildAuthHeaders(&Server{
		TenantID:             1,
		AuthType:             AuthTypeAPIKey,
		EncryptedCredentials: encrypted,
		ConnectionConfig:     []byte(`{"api_key_header":"X-Custom-Key"}`),
	})
	if err != nil {
		t.Fatalf("buildAuthHeaders() error = %v", err)
	}

	if got := headers.Get("X-Custom-Key"); got != "custom-api-key" {
		t.Fatalf("X-Custom-Key = %q, want %q", got, "custom-api-key")
	}

	if headers.Get("X-API-Key") != "" {
		t.Fatal("default X-API-Key should not be set when custom header is configured")
	}
}

func TestMCPClientBuildAuthHeadersRejectsInvalidHeader(t *testing.T) {
	cipher := &testCredentialCipher{}
	encrypted, err := cipher.Encrypt(1, "test-api-key")
	if err != nil {
		t.Fatal(err)
	}

	client := NewMCPClient(cipher)

	_, err = client.buildAuthHeaders(&Server{
		TenantID:             1,
		AuthType:             AuthTypeAPIKey,
		EncryptedCredentials: encrypted,
		ConnectionConfig:     []byte(`{"api_key_header":"Bad Header"}`),
	})
	if err == nil {
		t.Fatal("expected invalid header error")
	}
}

func TestMCPClientBuildAuthHeadersDecryptFailure(t *testing.T) {
	client := NewMCPClient(&testCredentialCipher{})

	_, err := client.buildAuthHeaders(&Server{
		TenantID:             1,
		AuthType:             AuthTypeBearer,
		EncryptedCredentials: "sensitive-invalid-ciphertext",
	})
	if err == nil {
		t.Fatal("expected decrypt error")
	}

	if strings.Contains(err.Error(), "sensitive-invalid-ciphertext") {
		t.Fatal("error must not expose encrypted credentials")
	}
}

func TestMCPClientBuildAuthHeadersRejectsEmptyCredential(t *testing.T) {
	cipher := &testCredentialCipher{}
	encrypted, err := cipher.Encrypt(1, "   ")
	if err != nil {
		t.Fatal(err)
	}

	client := NewMCPClient(cipher)

	_, err = client.buildAuthHeaders(&Server{
		TenantID:             1,
		AuthType:             AuthTypeBearer,
		EncryptedCredentials: encrypted,
	})
	if err == nil {
		t.Fatal("expected empty credential error")
	}
}

type clientTestRoundTripperFunc func(*http.Request) (*http.Response, error)

func (f clientTestRoundTripperFunc) RoundTrip(
	request *http.Request,
) (*http.Response, error) {
	return f(request)
}

func TestAuthRoundTripperClonesAndInjectsHeaders(t *testing.T) {
	originalRequest, err := http.NewRequest(
		http.MethodGet,
		"https://example.com/mcp",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	originalRequest.Header.Set("X-Original", "original-value")

	baseCalled := false

	transport := &authRoundTripper{
		base: clientTestRoundTripperFunc(func(request *http.Request) (*http.Response, error) {
			baseCalled = true

			if got := request.Header.Get("Authorization"); got != "Bearer test-token" {
				t.Errorf("Authorization = %q, want %q", got, "Bearer test-token")
			}

			if got := request.Header.Get("X-Original"); got != "original-value" {
				t.Errorf("X-Original = %q, want %q", got, "original-value")
			}

			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader("")),
				Request:    request,
			}, nil
		}),
		headers: http.Header{
			"Authorization": []string{"Bearer test-token"},
		},
	}

	response, err := transport.RoundTrip(originalRequest)
	if err != nil {
		t.Fatalf("RoundTrip() error = %v", err)
	}
	defer response.Body.Close()

	if !baseCalled {
		t.Fatal("base transport was not called")
	}

	if originalRequest.Header.Get("Authorization") != "" {
		t.Fatal("original request must not be modified")
	}

	if originalRequest.Header.Get("X-Original") != "original-value" {
		t.Fatal("original request header was unexpectedly modified")
	}
}

func TestAuthRoundTripperHandlesNilRequestHeader(t *testing.T) {
	request, err := http.NewRequest(
		http.MethodGet,
		"https://example.com/mcp",
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	request.Header = nil

	transport := &authRoundTripper{
		base: clientTestRoundTripperFunc(func(request *http.Request) (*http.Response, error) {
			if got := request.Header.Get("X-Test-Auth"); got != "test-value" {
				t.Errorf("X-Test-Auth = %q, want %q", got, "test-value")
			}

			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader("")),
				Request:    request,
			}, nil
		}),
		headers: http.Header{
			"X-Test-Auth": []string{"test-value"},
		},
	}

	response, err := transport.RoundTrip(request)
	if err != nil {
		t.Fatalf("RoundTrip() error = %v", err)
	}
	defer response.Body.Close()
}

// newInMemoryMCPClientSession 创建真实的 MCP 内存通信测试环境。
// 不启动 HTTP 服务，不修改生产环境 SSRF 安全策略。
func newInMemoryMCPClientSession(
	t *testing.T,
	pageSize int,
	tools []*sdk.Tool,
) *sdk.ClientSession {
	t.Helper()

	server := sdk.NewServer(
		&sdk.Implementation{
			Name:    "agent365-test-server",
			Version: "1.0.0",
		},
		&sdk.ServerOptions{
			PageSize: pageSize,
		},
	)

	for _, tool := range tools {
		server.AddTool(
			tool,
			func(
				ctx context.Context,
				request *sdk.CallToolRequest,
			) (*sdk.CallToolResult, error) {
				return &sdk.CallToolResult{}, nil
			},
		)
	}

	serverTransport, clientTransport := sdk.NewInMemoryTransports()

	serverCtx, cancel := context.WithCancel(context.Background())
	serverDone := make(chan error, 1)

	go func() {
		serverDone <- server.Run(serverCtx, serverTransport)
	}()

	var session *sdk.ClientSession

	t.Cleanup(func() {
		if session != nil {
			_ = session.Close()
		}

		cancel()

		select {
		case <-serverDone:
		case <-time.After(2 * time.Second):
			t.Error("MCP test server did not stop in time")
		}
	})

	client := sdk.NewClient(
		&sdk.Implementation{
			Name:    "agent365-test-client",
			Version: "1.0.0",
		},
		nil,
	)

	var err error
	session, err = client.Connect(
		context.Background(),
		clientTransport,
		nil,
	)
	if err != nil {
		t.Fatalf("connect in-memory MCP server: %v", err)
	}

	return session
}

func newTestSDKTool(name, title, description string) *sdk.Tool {
	return &sdk.Tool{
		Name:        name,
		Title:       title,
		Description: description,
		InputSchema: json.RawMessage(`{
			"type": "object",
			"properties": {
				"query": {
					"type": "string"
				}
			}
		}`),
		OutputSchema: json.RawMessage(`{
			"type": "object",
			"properties": {
				"result": {
					"type": "string"
				}
			}
		}`),
	}
}

// 测试真实 MCP 协议下的单页工具发现。
func TestListAllRemoteToolsSinglePage(t *testing.T) {
	session := newInMemoryMCPClientSession(
		t,
		10,
		[]*sdk.Tool{
			newTestSDKTool("search", "Search", "Search information"),
			newTestSDKTool("weather", "Weather", "Get weather"),
		},
	)

	result, err := listAllRemoteTools(context.Background(), session)
	if err != nil {
		t.Fatalf("listAllRemoteTools() error = %v", err)
	}

	if len(result) != 2 {
		t.Fatalf("expected 2 tools, got %d", len(result))
	}

	expected := map[string]bool{
		"search":  false,
		"weather": false,
	}

	for _, tool := range result {
		if _, exists := expected[tool.Name]; !exists {
			t.Fatalf("unexpected tool name: %q", tool.Name)
		}

		expected[tool.Name] = true

		if !json.Valid(tool.InputSchema) {
			t.Errorf("tool %q has invalid InputSchema: %s", tool.Name, tool.InputSchema)
		}

		if !json.Valid(tool.OutputSchema) {
			t.Errorf("tool %q has invalid OutputSchema: %s", tool.Name, tool.OutputSchema)
		}
	}

	for name, found := range expected {
		if !found {
			t.Errorf("tool %q was not discovered", name)
		}
	}

	if result[0].Title == "" || result[0].Description == "" {
		t.Fatal("expected tool title and description to be populated")
	}
}

// 测试真实 MCP 协议下的多页工具发现。
// PageSize=1 确保服务端每页最多返回一个工具。
func TestListAllRemoteToolsMultiplePages(t *testing.T) {
	session := newInMemoryMCPClientSession(
		t,
		1,
		[]*sdk.Tool{
			newTestSDKTool("search", "Search", "Search information"),
			newTestSDKTool("weather", "Weather", "Get weather"),
			newTestSDKTool("translate", "Translate", "Translate text"),
		},
	)

	result, err := listAllRemoteTools(context.Background(), session)
	if err != nil {
		t.Fatalf("listAllRemoteTools() error = %v", err)
	}

	if len(result) != 3 {
		t.Fatalf("expected 3 tools from multiple pages, got %d", len(result))
	}

	expected := map[string]bool{
		"search":    false,
		"weather":   false,
		"translate": false,
	}

	for _, tool := range result {
		if _, exists := expected[tool.Name]; !exists {
			t.Fatalf("unexpected tool name: %q", tool.Name)
		}

		if expected[tool.Name] {
			t.Fatalf("duplicate tool discovered: %q", tool.Name)
		}

		expected[tool.Name] = true
	}

	for name, found := range expected {
		if !found {
			t.Errorf("tool %q was not discovered", name)
		}
	}
}
