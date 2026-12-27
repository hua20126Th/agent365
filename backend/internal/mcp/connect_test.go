package mcp

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// fakeToolDiscoverer 模拟远端 MCP Server。
type fakeToolDiscoverer struct {
	tools []DiscoveredTool
	err   error
}

func (f *fakeToolDiscoverer) DiscoverTools(
	ctx context.Context,
	server *Server,
) ([]DiscoveredTool, error) {
	if f.err != nil {
		return nil, f.err
	}

	return f.tools, nil
}

// 创建用于连接测试的 MCP Server。
func createConnectTestServer(
	t *testing.T,
	service *Service,
) *ServerItem {
	t.Helper()

	return createTestServiceServer(
		t,
		service,
		AuthTypeNone,
		"",
	)
}

// 测试连接成功后自动发现和同步 Tools。
func TestConnectServerSuccess(t *testing.T) {
	service, repo := newTestService(t)

	server := createConnectTestServer(t, service)

	service.client = &fakeToolDiscoverer{
		tools: []DiscoveredTool{
			{
				Name:        "search",
				Title:       "Search",
				Description: "Search information",
				InputSchema: []byte(`{"type":"object","properties":{"query":{"type":"string"}}}`),
			},
			{
				Name:        "weather",
				Title:       "Weather",
				Description: "Get weather",
				InputSchema: []byte(`{"type":"object"}`),
			},
		},
	}

	result, err := service.ConnectServer(
		context.Background(),
		1001,
		server.ID,
	)
	if err != nil {
		t.Fatalf("connect server: %v", err)
	}

	if result == nil || result.Server == nil {
		t.Fatal("expected connection result")
	}

	if result.Server.ConnectionStatus != ConnectionStatusConnected {
		t.Fatalf(
			"expected connected status, got %d",
			result.Server.ConnectionStatus,
		)
	}

	if result.Server.Status != ServerStatusDisabled {
		t.Fatal("connecting server must not automatically enable it")
	}

	if result.Sync.Created != 2 {
		t.Fatalf("expected 2 created tools, got %d", result.Sync.Created)
	}

	if result.Sync.Updated != 0 ||
		result.Sync.Unchanged != 0 ||
		result.Sync.Removed != 0 {
		t.Fatalf("unexpected sync result: %+v", result.Sync)
	}

	tools, err := repo.ListTools(
		context.Background(),
		1001,
		server.ID,
		0,
		20,
	)
	if err != nil {
		t.Fatalf("list synchronized tools: %v", err)
	}

	if len(tools) != 2 {
		t.Fatalf("expected 2 tools in database, got %d", len(tools))
	}

	for _, tool := range tools {
		if tool.IsEnabled {
			t.Fatalf("new tool %q should be disabled", tool.ToolName)
		}
	}

	storedServer, err := repo.GetServer(
		context.Background(),
		1001,
		server.ID,
	)
	if err != nil {
		t.Fatalf("get connected server: %v", err)
	}

	if storedServer.ConnectionStatus != ConnectionStatusConnected {
		t.Fatal("database connection status was not updated")
	}

	if storedServer.LastConnectedAt == nil {
		t.Fatal("expected last_connected_at to be populated")
	}

	if storedServer.LastError != "" {
		t.Fatalf("expected empty last_error, got %q", storedServer.LastError)
	}
}

// 测试远端连接失败时记录通用错误，不泄露底层异常。
func TestConnectServerFailureSanitizesError(t *testing.T) {
	service, repo := newTestService(t)

	server := createConnectTestServer(t, service)

	const secretError = "authorization=super-secret-token internal-ip=10.0.0.1"

	service.client = &fakeToolDiscoverer{
		err: errors.New(secretError),
	}

	result, err := service.ConnectServer(
		context.Background(),
		1001,
		server.ID,
	)

	if result != nil {
		t.Fatal("expected nil result after connection failure")
	}

	if err != ErrServerConnectionFailed {
		t.Fatalf(
			"expected ErrServerConnectionFailed, got %v",
			err,
		)
	}

	if strings.Contains(err.Error(), secretError) ||
		strings.Contains(err.Error(), "super-secret-token") {
		t.Fatal("connection error leaked sensitive information")
	}

	storedServer, getErr := repo.GetServer(
		context.Background(),
		1001,
		server.ID,
	)
	if getErr != nil {
		t.Fatalf("get server: %v", getErr)
	}

	if storedServer.ConnectionStatus != ConnectionStatusError {
		t.Fatalf(
			"expected connection error status, got %d",
			storedServer.ConnectionStatus,
		)
	}

	if storedServer.LastError != mcpConnectionFailureMessage {
		t.Fatalf("unexpected last_error: %q", storedServer.LastError)
	}

	if strings.Contains(storedServer.LastError, "super-secret-token") {
		t.Fatal("database last_error leaked sensitive information")
	}
}

// 测试租户不能连接其他租户的 MCP Server。
func TestConnectServerTenantIsolation(t *testing.T) {
	service, repo := newTestService(t)

	server := createConnectTestServer(t, service)

	fake := &fakeToolDiscoverer{
		tools: []DiscoveredTool{
			{
				Name:        "search",
				InputSchema: []byte(`{"type":"object"}`),
			},
		},
	}

	service.client = fake

	result, err := service.ConnectServer(
		context.Background(),
		1002,
		server.ID,
	)

	if result != nil {
		t.Fatal("expected nil result for another tenant")
	}

	if err != ErrServerNotFound {
		t.Fatalf("expected ErrServerNotFound, got %v", err)
	}

	// 确认没有调用远端 MCP Server。
	if service.client != fake {
		t.Fatal("unexpected discoverer replacement")
	}

	storedServer, getErr := repo.GetServer(
		context.Background(),
		1001,
		server.ID,
	)
	if getErr != nil {
		t.Fatalf("get original server: %v", getErr)
	}

	if storedServer.ConnectionStatus != ConnectionStatusUntested {
		t.Fatal("another tenant changed the original server connection status")
	}

	tools, listErr := repo.ListTools(
		context.Background(),
		1001,
		server.ID,
		0,
		20,
	)
	if listErr != nil {
		t.Fatalf("list tools: %v", listErr)
	}

	if len(tools) != 0 {
		t.Fatal("another tenant unexpectedly synchronized tools")
	}
}
