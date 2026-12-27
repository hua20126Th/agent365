package mcp

import (
	"context"
	"encoding/json"
	"testing"
)

func newDiscoveredTool(name string) DiscoveredTool {
	return DiscoveredTool{
		Name:         name,
		Title:        name + " title",
		Description:  name + " description",
		InputSchema:  json.RawMessage(`{"type":"object","properties":{"query":{"type":"string"}}}`),
		OutputSchema: json.RawMessage(`{"type":"object"}`),
		Annotations:  json.RawMessage(`{"readOnlyHint":true}`),
	}
}

func TestRepositorySyncDiscoveredTools(t *testing.T) {
	ctx := context.Background()
	repo := newTestRepository(t)
	server := createTestServer(t, repo, 1)

	initial := []DiscoveredTool{
		newDiscoveredTool("search"),
		newDiscoveredTool("read"),
	}

	result, err := repo.SyncDiscoveredTools(ctx, 1, server.ID, initial)
	if err != nil {
		t.Fatalf("first sync failed: %v", err)
	}

	if result.Created != 2 || result.Updated != 0 ||
		result.Unchanged != 0 || result.Removed != 0 {
		t.Fatalf("unexpected first sync result: %+v", result)
	}

	var searchTool Tool
	if err := repo.db.Where(
		"tenant_id = ? AND server_id = ? AND tool_name = ?",
		1, server.ID, "search",
	).First(&searchTool).Error; err != nil {
		t.Fatalf("find search tool: %v", err)
	}

	if searchTool.IsEnabled {
		t.Fatal("new tool should be disabled by default")
	}

	// 模拟管理员启用 search 工具。
	if err := repo.db.Model(&Tool{}).
		Where("id = ? AND tenant_id = ?", searchTool.ID, 1).
		Update("is_enabled", true).Error; err != nil {
		t.Fatalf("enable search tool: %v", err)
	}

	// 相同定义重复同步，不应重复创建，也不应关闭已启用工具。
	result, err = repo.SyncDiscoveredTools(ctx, 1, server.ID, initial)
	if err != nil {
		t.Fatalf("second sync failed: %v", err)
	}

	if result.Created != 0 || result.Unchanged != 2 ||
		result.Updated != 0 || result.Removed != 0 {
		t.Fatalf("unexpected second sync result: %+v", result)
	}

	if err := repo.db.First(&searchTool, searchTool.ID).Error; err != nil {
		t.Fatalf("reload search tool: %v", err)
	}

	if !searchTool.IsEnabled {
		t.Fatal("unchanged tool should preserve enabled state")
	}

	// 修改 search 工具定义，预期更新并自动禁用。
	changed := newDiscoveredTool("search")
	changed.Description = "updated search description"

	result, err = repo.SyncDiscoveredTools(
		ctx,
		1,
		server.ID,
		[]DiscoveredTool{changed, initial[1]},
	)
	if err != nil {
		t.Fatalf("changed sync failed: %v", err)
	}

	if result.Updated != 1 || result.Unchanged != 1 {
		t.Fatalf("unexpected changed sync result: %+v", result)
	}

	if err := repo.db.First(&searchTool, searchTool.ID).Error; err != nil {
		t.Fatalf("reload changed search tool: %v", err)
	}

	if searchTool.IsEnabled {
		t.Fatal("changed tool should be disabled")
	}

	if searchTool.Description != changed.Description {
		t.Fatalf("description not updated: %q", searchTool.Description)
	}

	// 远端不再提供 read，预期软删除。
	result, err = repo.SyncDiscoveredTools(
		ctx,
		1,
		server.ID,
		[]DiscoveredTool{changed},
	)
	if err != nil {
		t.Fatalf("remove sync failed: %v", err)
	}

	if result.Removed != 1 {
		t.Fatalf("expected 1 removed tool, got %+v", result)
	}

	var removedTool Tool
	if err := repo.db.Unscoped().Where(
		"tenant_id = ? AND server_id = ? AND tool_name = ?",
		1, server.ID, "read",
	).First(&removedTool).Error; err != nil {
		t.Fatalf("find soft-deleted read tool: %v", err)
	}

	if !removedTool.DeletedAt.Valid {
		t.Fatal("read tool should be soft deleted")
	}
}

func TestRepositorySyncRestoresDeletedToolDisabled(t *testing.T) {
	ctx := context.Background()
	repo := newTestRepository(t)
	server := createTestServer(t, repo, 1)

	remote := []DiscoveredTool{newDiscoveredTool("search")}

	if _, err := repo.SyncDiscoveredTools(ctx, 1, server.ID, remote); err != nil {
		t.Fatalf("initial sync failed: %v", err)
	}

	if _, err := repo.SyncDiscoveredTools(ctx, 1, server.ID, nil); err != nil {
		t.Fatalf("delete sync failed: %v", err)
	}

	result, err := repo.SyncDiscoveredTools(ctx, 1, server.ID, remote)
	if err != nil {
		t.Fatalf("restore sync failed: %v", err)
	}

	if result.Updated != 1 {
		t.Fatalf("expected 1 restored tool, got %+v", result)
	}

	var tool Tool
	if err := repo.db.Where(
		"tenant_id = ? AND server_id = ? AND tool_name = ?",
		1, server.ID, "search",
	).First(&tool).Error; err != nil {
		t.Fatalf("find restored tool: %v", err)
	}

	if tool.DeletedAt.Valid {
		t.Fatal("restored tool should not be deleted")
	}

	if tool.IsEnabled {
		t.Fatal("restored tool should be disabled")
	}
}

func TestRepositorySyncRejectsDuplicateNames(t *testing.T) {
	ctx := context.Background()
	repo := newTestRepository(t)
	server := createTestServer(t, repo, 1)

	remote := []DiscoveredTool{
		newDiscoveredTool("search"),
		newDiscoveredTool("search"),
	}

	_, err := repo.SyncDiscoveredTools(ctx, 1, server.ID, remote)
	if err == nil {
		t.Fatal("expected duplicate tool name error")
	}
}

func TestRepositorySyncTenantIsolation(t *testing.T) {
	ctx := context.Background()
	repo := newTestRepository(t)
	server := createTestServer(t, repo, 1)

	_, err := repo.SyncDiscoveredTools(
		ctx,
		2,
		server.ID,
		[]DiscoveredTool{newDiscoveredTool("search")},
	)
	if err == nil {
		t.Fatal("expected tenant isolation error")
	}

	var count int64
	if err := repo.db.Model(&Tool{}).
		Where("tenant_id = ? AND server_id = ?", 1, server.ID).
		Count(&count).Error; err != nil {
		t.Fatalf("count tools: %v", err)
	}

	if count != 0 {
		t.Fatalf("tenant isolation failure: found %d tools", count)
	}
}

func TestRepositorySyncRejectsInvalidSchemaWithoutChangingData(t *testing.T) {
	ctx := context.Background()
	repo := newTestRepository(t)
	server := createTestServer(t, repo, 1)

	// 创建原有 Tool，并保持启用状态。
	existing := newDiscoveredTool("existing-search")

	if _, err := repo.SyncDiscoveredTools(
		ctx, 1, server.ID, []DiscoveredTool{existing},
	); err != nil {
		t.Fatalf("initial sync failed: %v", err)
	}

	var existingTool Tool
	if err := repo.db.Where(
		"tenant_id = ? AND server_id = ? AND tool_name = ?",
		1, server.ID, "existing-search",
	).First(&existingTool).Error; err != nil {
		t.Fatalf("find existing tool: %v", err)
	}

	if err := repo.db.Model(&Tool{}).
		Where("id = ? AND tenant_id = ?", existingTool.ID, 1).
		Update("is_enabled", true).Error; err != nil {
		t.Fatalf("enable existing tool: %v", err)
	}

	// 根节点合法，但内部 JSON Schema 类型非法。
	invalid := newDiscoveredTool("invalid-search")
	invalid.InputSchema = json.RawMessage(`{
		"type": "object",
		"properties": {
			"query": {
				"type": "not-a-json-type"
			}
		}
	}`)

	result, err := repo.SyncDiscoveredTools(
		ctx, 1, server.ID,
		[]DiscoveredTool{invalid},
	)

	if err != ErrInvalidToolSchema {
		t.Fatalf("expected ErrInvalidToolSchema, got %v", err)
	}

	if result != (ToolSyncResult{}) {
		t.Fatalf("expected empty sync result, got %+v", result)
	}

	// 确认数据库仍然只有原来的 Tool。
	var tools []Tool
	if err := repo.db.Where(
		"tenant_id = ? AND server_id = ?",
		1, server.ID,
	).Find(&tools).Error; err != nil {
		t.Fatalf("query tools: %v", err)
	}

	if len(tools) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(tools))
	}

	got := tools[0]

	if got.ToolName != "existing-search" {
		t.Fatalf("unexpected tool name: %s", got.ToolName)
	}

	if !got.IsEnabled {
		t.Fatal("existing tool should remain enabled")
	}

	if got.DeletedAt.Valid {
		t.Fatal("existing tool should not be deleted")
	}
}
