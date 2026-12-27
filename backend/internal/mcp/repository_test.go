package mcp

import (
	"context"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func newTestRepository(t *testing.T) *Repository {
	t.Helper()

	db, err := gorm.Open(
		sqlite.Open(":memory:"),
		&gorm.Config{},
	)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}

	if err := db.AutoMigrate(&Server{}, &Tool{}); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}

	return NewRepository(db)
}

func createTestServer(t *testing.T, repo *Repository, tenantID uint64) *Server {
	t.Helper()

	server := &Server{
		TenantID:      tenantID,
		Name:          "test-server",
		Description:   "test",
		TransportType: TransportStreamableHTTP,
		Endpoint:      "https://example.com/mcp",
		AuthType:      AuthTypeNone,
		Status:        ServerStatusEnabled,
	}

	if err := repo.CreateServer(context.Background(), server); err != nil {
		t.Fatalf("create server: %v", err)
	}

	return server
}

func TestRepositoryTenantIsolation(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	server := createTestServer(t, repo, 1001)

	_, err := repo.GetServer(ctx, 1002, server.ID)
	if err != ErrServerNotFound {
		t.Fatalf("expected ErrServerNotFound, got %v", err)
	}

	name := "changed-by-other-tenant"
	err = repo.UpdateServer(ctx, UpdateServerInput{
		TenantID: 1002,
		ID:       server.ID,
		Name:     &name,
	}, nil)

	if err != ErrServerNotFound {
		t.Fatalf("expected ErrServerNotFound, got %v", err)
	}

	got, err := repo.GetServer(ctx, 1001, server.ID)
	if err != nil {
		t.Fatalf("get original server: %v", err)
	}

	if got.Name != "test-server" {
		t.Fatalf("server was modified by another tenant: %s", got.Name)
	}
}

func TestRepositoryWriteOperationsTenantIsolation(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	// 租户 1001 创建 Server 和 Tool。
	server := createTestServer(t, repo, 1001)

	tool := &Tool{
		TenantID:    1001,
		ServerID:    server.ID,
		ToolName:    "search",
		Title:       "Original Search",
		Description: "Original description",
		InputSchema: []byte(`{"type":"object"}`),
		IsEnabled:   true,
	}

	if err := repo.CreateTool(ctx, tool); err != nil {
		t.Fatalf("create tool: %v", err)
	}

	// 租户 1002 尝试修改租户 1001 的 Tool。
	changedTitle := "changed-by-other-tenant"
	err := repo.UpdateTool(ctx, UpdateToolInput{
		TenantID: 1002,
		ServerID: server.ID,
		ID:       tool.ID,
		Title:    &changedTitle,
	})
	if err != ErrToolNotFound {
		t.Fatalf("expected ErrToolNotFound when updating another tenant's tool, got %v", err)
	}

	// 租户 1002 尝试删除租户 1001 的 Tool。
	err = repo.DeleteTool(ctx, 1002, server.ID, tool.ID)
	if err != ErrToolNotFound {
		t.Fatalf("expected ErrToolNotFound when deleting another tenant's tool, got %v", err)
	}

	// 租户 1002 尝试删除租户 1001 的 Server。
	err = repo.DeleteServer(ctx, 1002, server.ID)
	if err != ErrServerNotFound {
		t.Fatalf("expected ErrServerNotFound when deleting another tenant's server, got %v", err)
	}

	// 验证租户 1001 的 Server 仍然存在。
	gotServer, err := repo.GetServer(ctx, 1001, server.ID)
	if err != nil {
		t.Fatalf("original server should still exist: %v", err)
	}

	// 验证租户 1001 的 Tool 仍然存在且没有被修改。
	gotTool, err := repo.GetTool(ctx, 1001, server.ID, tool.ID)
	if err != nil {
		t.Fatalf("original tool should still exist: %v", err)
	}

	if gotTool.Title != "Original Search" {
		t.Fatalf("tool title was modified by another tenant: %s", gotTool.Title)
	}

	if !gotTool.IsEnabled {
		t.Fatal("tool enabled status was modified by another tenant")
	}

	if gotServer.ID != server.ID {
		t.Fatal("original server was unexpectedly changed")
	}
}

func TestRepositoryDeleteServerAndTools(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	server := createTestServer(t, repo, 1001)

	tool := &Tool{
		TenantID:    1001,
		ServerID:    server.ID,
		ToolName:    "search",
		Title:       "Search",
		Description: "Search test",
		InputSchema: []byte(`{"type":"object"}`),
		IsEnabled:   false,
	}

	if err := repo.CreateTool(ctx, tool); err != nil {
		t.Fatalf("create tool: %v", err)
	}

	if err := repo.DeleteServer(ctx, 1001, server.ID); err != nil {
		t.Fatalf("delete server: %v", err)
	}

	_, err := repo.GetServer(ctx, 1001, server.ID)
	if err != ErrServerNotFound {
		t.Fatalf("expected server not found after delete, got %v", err)
	}

	_, err = repo.GetTool(ctx, 1001, server.ID, tool.ID)
	if err != ErrToolNotFound {
		t.Fatalf("expected tool not found after delete, got %v", err)
	}
}

func TestRepositoryUpdateToolZeroValue(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	server := createTestServer(t, repo, 1001)

	tool := &Tool{
		TenantID:    1001,
		ServerID:    server.ID,
		ToolName:    "search",
		Title:       "Search",
		InputSchema: []byte(`{"type":"object"}`),
		IsEnabled:   true,
	}

	if err := repo.CreateTool(ctx, tool); err != nil {
		t.Fatalf("create tool: %v", err)
	}

	disabled := false

	err := repo.UpdateTool(ctx, UpdateToolInput{
		TenantID:  1001,
		ServerID:  server.ID,
		ID:        tool.ID,
		IsEnabled: &disabled,
	})
	if err != nil {
		t.Fatalf("update tool: %v", err)
	}

	got, err := repo.GetTool(ctx, 1001, server.ID, tool.ID)
	if err != nil {
		t.Fatalf("get tool: %v", err)
	}

	if got.IsEnabled {
		t.Fatal("expected tool to be disabled")
	}
}

func TestRepositoryUpdateCredentialsPreservesOldValue(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	server := createTestServer(t, repo, 1001)

	server.EncryptedCredentials = "old-ciphertext"
	if err := repo.db.WithContext(ctx).Save(server).Error; err != nil {
		t.Fatalf("save credentials: %v", err)
	}

	name := "renamed-server"
	err := repo.UpdateServer(ctx, UpdateServerInput{
		TenantID: 1001,
		ID:       server.ID,
		Name:     &name,
	}, nil)

	if err != nil {
		t.Fatalf("update server: %v", err)
	}

	got, err := repo.GetServer(ctx, 1001, server.ID)
	if err != nil {
		t.Fatalf("get server: %v", err)
	}

	if got.EncryptedCredentials != "old-ciphertext" {
		t.Fatalf("credentials were overwritten: %s", got.EncryptedCredentials)
	}
}

func TestRepositoryNotFoundErrors(t *testing.T) {
	repo := newTestRepository(t)
	ctx := context.Background()

	_, err := repo.GetServer(ctx, 1001, 999)
	if err != ErrServerNotFound {
		t.Fatalf("expected ErrServerNotFound, got %v", err)
	}

	_, err = repo.GetTool(ctx, 1001, 1, 999)
	if err != ErrToolNotFound {
		t.Fatalf("expected ErrToolNotFound, got %v", err)
	}

	err = repo.DeleteTool(ctx, 1001, 1, 999)
	if err != ErrToolNotFound {
		t.Fatalf("expected ErrToolNotFound, got %v", err)
	}
}
