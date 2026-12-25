package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

type testCredentialCipher struct{}

func (c *testCredentialCipher) Encrypt(
	tenantID uint64,
	plaintext string,
) (string, error) {
	return fmt.Sprintf("test-cipher:%d:%s", tenantID, plaintext), nil
}

func (c *testCredentialCipher) Decrypt(
	tenantID uint64,
	encoded string,
) (string, error) {
	prefix := fmt.Sprintf("test-cipher:%d:", tenantID)
	if !strings.HasPrefix(encoded, prefix) {
		return "", fmt.Errorf("invalid test ciphertext")
	}
	return strings.TrimPrefix(encoded, prefix), nil
}

func newTestService(t *testing.T) (*Service, *Repository) {
	t.Helper()

	repo := newTestRepository(t)
	service := NewService(repo, &testCredentialCipher{})

	return service, repo
}

func createTestServiceServer(
	t *testing.T,
	service *Service,
	authType string,
	credentials string,
) *ServerItem {
	t.Helper()

	item, err := service.CreateServer(context.Background(), CreateServerInput{
		TenantID:      1001,
		CreatedBy:     1,
		Name:          "test-mcp-server",
		Description:   "MCP test server",
		TransportType: TransportStreamableHTTP,
		Endpoint:      "https://example.com/mcp",
		AuthType:      authType,
		Credentials:   credentials,
	})
	if err != nil {
		t.Fatalf("create server: %v", err)
	}

	return item
}

// 测试 Bearer 凭证加密以及响应不泄露凭证。
func TestServiceCreateServerEncryptsCredentials(t *testing.T) {
	service, repo := newTestService(t)
	ctx := context.Background()

	const secret = "my-secret-token"

	item := createTestServiceServer(
		t,
		service,
		AuthTypeBearer,
		secret,
	)

	if item.AuthType != AuthTypeBearer {
		t.Fatalf("unexpected auth type: %s", item.AuthType)
	}

	server, err := repo.GetServer(ctx, 1001, item.ID)
	if err != nil {
		t.Fatalf("get server: %v", err)
	}

	if server.EncryptedCredentials == "" {
		t.Fatal("expected encrypted credentials")
	}

	if server.EncryptedCredentials == secret {
		t.Fatal("credentials were stored as plaintext")
	}

	plain, err := service.cipher.Decrypt(
		1001,
		server.EncryptedCredentials,
	)
	if err != nil {
		t.Fatalf("decrypt credentials: %v", err)
	}

	if plain != secret {
		t.Fatal("decrypted credentials do not match")
	}

	responseJSON, err := json.Marshal(item)
	if err != nil {
		t.Fatalf("marshal response: %v", err)
	}

	if strings.Contains(string(responseJSON), secret) {
		t.Fatal("API response leaked plaintext credentials")
	}

	if strings.Contains(string(responseJSON), server.EncryptedCredentials) {
		t.Fatal("API response leaked encrypted credentials")
	}
}

// 测试认证类型变更时必须提供新凭证。
func TestServiceUpdateAuthTypeRequiresNewCredentials(t *testing.T) {
	service, _ := newTestService(t)

	item := createTestServiceServer(
		t,
		service,
		AuthTypeBearer,
		"old-token",
	)

	newAuthType := AuthTypeAPIKey

	_, err := service.UpdateServer(
		context.Background(),
		UpdateServerInput{
			TenantID: 1001,
			ID:       item.ID,
			AuthType: &newAuthType,
		},
	)

	if err != ErrInvalidCredential {
		t.Fatalf("expected ErrInvalidCredential, got %v", err)
	}
}

// 测试切换到无认证模式时清除原有凭证。
func TestServiceUpdateAuthTypeToNoneClearsCredentials(t *testing.T) {
	service, repo := newTestService(t)
	ctx := context.Background()

	item := createTestServiceServer(
		t,
		service,
		AuthTypeBearer,
		"old-token",
	)

	newAuthType := AuthTypeNone

	updated, err := service.UpdateServer(ctx, UpdateServerInput{
		TenantID: 1001,
		ID:       item.ID,
		AuthType: &newAuthType,
	})
	if err != nil {
		t.Fatalf("update auth type: %v", err)
	}

	if updated.AuthType != AuthTypeNone {
		t.Fatalf("expected auth type none, got %s", updated.AuthType)
	}

	server, err := repo.GetServer(ctx, 1001, item.ID)
	if err != nil {
		t.Fatalf("get server: %v", err)
	}

	if server.EncryptedCredentials != "" {
		t.Fatal("expected old credentials to be cleared")
	}
}

// 测试未连接的 Server 不能启用。
func TestServiceCannotEnableUnconnectedServer(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()

	item := createTestServiceServer(
		t,
		service,
		AuthTypeNone,
		"",
	)

	enabled := ServerStatusEnabled

	_, err := service.UpdateServer(ctx, UpdateServerInput{
		TenantID: 1001,
		ID:       item.ID,
		Status:   &enabled,
	})

	if err != ErrServerNotConnected {
		t.Fatalf("expected ErrServerNotConnected, got %v", err)
	}
}

// 测试未启用的 Server 不能启用 Tool。
func TestServiceCannotEnableToolOnDisabledServer(t *testing.T) {
	service, repo := newTestService(t)
	ctx := context.Background()

	item := createTestServiceServer(
		t,
		service,
		AuthTypeNone,
		"",
	)

	// 模拟连接测试成功，但 Server 管理状态仍然禁用。
	if err := repo.UpdateServerConnectionStatus(
		ctx,
		1001,
		item.ID,
		ConnectionStatusConnected,
		"",
	); err != nil {
		t.Fatalf("update connection status: %v", err)
	}

	tool, err := service.CreateTool(ctx, CreateToolInput{
		TenantID:    1001,
		ServerID:    item.ID,
		ToolName:    "search",
		Title:       "Search",
		Description: "Search tool",
		InputSchema: json.RawMessage(`{"type":"object"}`),
	})
	if err != nil {
		t.Fatalf("create tool: %v", err)
	}

	enabled := true

	_, err = service.UpdateTool(ctx, UpdateToolInput{
		TenantID:  1001,
		ServerID:  item.ID,
		ID:        tool.ID,
		IsEnabled: &enabled,
	})

	if err != ErrServerDisabled {
		t.Fatalf("expected ErrServerDisabled, got %v", err)
	}
}

// 测试非法 Endpoint 和 JSON Schema 被拒绝。
func TestServiceRejectsInvalidEndpointAndSchema(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()

	_, err := service.CreateServer(ctx, CreateServerInput{
		TenantID:      1001,
		Name:          "invalid-server",
		TransportType: TransportStreamableHTTP,
		Endpoint:      "file:///etc/passwd",
		AuthType:      AuthTypeNone,
	})

	if err != ErrInvalidInput {
		t.Fatalf("expected ErrInvalidInput for endpoint, got %v", err)
	}

	item := createTestServiceServer(
		t,
		service,
		AuthTypeNone,
		"",
	)

	_, err = service.CreateTool(ctx, CreateToolInput{
		TenantID:    1001,
		ServerID:    item.ID,
		ToolName:    "invalid-tool",
		InputSchema: json.RawMessage(`{"type":"string"}`),
	})

	if err != ErrInvalidToolSchema {
		t.Fatalf("expected ErrInvalidToolSchema, got %v", err)
	}
}

// 测试正常的连接、启用 Server、创建和启用 Tool 流程。
func TestServiceEnableServerAndTool(t *testing.T) {
	service, repo := newTestService(t)
	ctx := context.Background()

	server, err := service.CreateServer(ctx, CreateServerInput{
		TenantID:      1001,
		CreatedBy:     1,
		Name:          "connected-server",
		TransportType: TransportStreamableHTTP,
		Endpoint:      "https://example.com/mcp",
		AuthType:      AuthTypeNone,
	})
	if err != nil {
		t.Fatalf("create server: %v", err)
	}

	// 模拟后续 MCP 连接测试成功。
	if err := repo.UpdateServerConnectionStatus(
		ctx,
		1001,
		server.ID,
		ConnectionStatusConnected,
		"",
	); err != nil {
		t.Fatalf("update connection status: %v", err)
	}

	enabled := ServerStatusEnabled

	server, err = service.UpdateServer(ctx, UpdateServerInput{
		TenantID: 1001,
		ID:       server.ID,
		Status:   &enabled,
	})
	if err != nil {
		t.Fatalf("enable server: %v", err)
	}

	if server.Status != ServerStatusEnabled {
		t.Fatal("server was not enabled")
	}

	tool, err := service.CreateTool(ctx, CreateToolInput{
		TenantID:    1001,
		ServerID:    server.ID,
		ToolName:    "search",
		Title:       "Search",
		Description: "Search tool",
		InputSchema: json.RawMessage(`{"type":"object"}`),
	})
	if err != nil {
		t.Fatalf("create tool: %v", err)
	}

	if tool.IsEnabled {
		t.Fatal("new tool should be disabled by default")
	}

	enableTool := true

	tool, err = service.UpdateTool(ctx, UpdateToolInput{
		TenantID:  1001,
		ServerID:  server.ID,
		ID:        tool.ID,
		IsEnabled: &enableTool,
	})
	if err != nil {
		t.Fatalf("enable tool: %v", err)
	}

	if !tool.IsEnabled {
		t.Fatal("tool was not enabled")
	}
}
