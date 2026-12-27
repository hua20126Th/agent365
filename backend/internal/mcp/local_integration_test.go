package mcp

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

const (
	localMCPTestEndpoint = "http://127.0.0.1:9000/mcp"
	localMCPTestTenantID = uint64(90001)
)

// TestLocalPythonMCPIntegration 使用真实的本地 Python MCP Server
// 验证 Go MCP Client 的连接、工具发现、工具同步和工具执行。
//
// 注意：
// 1. 需要提前启动独立的 Python MCP 测试服务。
// 2. 仅在测试实例中注入 HTTP Client，不修改生产 SSRF 安全策略。
// 3. Python 服务不可用时自动 Skip，不影响普通单元测试。
func TestLocalPythonMCPIntegration(t *testing.T) {
	// 1. 检查本地 Python MCP Server 是否运行。
	conn, err := net.DialTimeout(
		"tcp",
		"127.0.0.1:9000",
		2*time.Second,
	)
	if err != nil {
		t.Skipf(
			"本地 Python MCP Server 未启动，跳过集成测试: %v",
			err,
		)
	}
	_ = conn.Close()

	ctx := context.Background()

	// 2. 创建独立 SQLite 测试仓库和 Service。
	service, repo := newTestService(t)

	// 3. 创建真实 MCP Client。
	client := NewMCPClient(&testCredentialCipher{})

	// 只为当前测试实例注入本地 HTTP Client。
	// 生产环境仍然使用默认 SSRF 安全 HTTP Client。
	client.httpClientFactory = func(server *Server) (*http.Client, error) {
		return &http.Client{
			Transport: &http.Transport{
				Proxy: nil,
			},
			Timeout: 35 * time.Second,
		}, nil
	}

	service.client = client

	// 4. 创建 MCP Server。
	serverItem, err := service.CreateServer(
		ctx,
		CreateServerInput{
			TenantID:      localMCPTestTenantID,
			CreatedBy:     1,
			Name:          "Local Python MCP Integration Test",
			Description:   "Agent 365 本地 Python MCP 集成测试",
			TransportType: TransportStreamableHTTP,
			Endpoint:      localMCPTestEndpoint,
			AuthType:      AuthTypeNone,
		},
	)
	if err != nil {
		t.Fatalf("创建 MCP Server 失败: %v", err)
	}

	if serverItem.ID == 0 {
		t.Fatal("创建 MCP Server 后 ID 不应为 0")
	}

	t.Logf("MCP Server 创建成功，ID=%d", serverItem.ID)

	// 5. 连接 Python MCP Server，自动发现并同步 Tools。
	syncResult, err := service.ConnectServer(
		ctx,
		localMCPTestTenantID,
		serverItem.ID,
	)
	if err != nil {
		t.Fatalf("连接本地 Python MCP Server 失败: %v", err)
	}

	t.Logf(
		"工具同步完成：Created=%d Updated=%d Unchanged=%d Removed=%d",
		syncResult.Sync.Created,
		syncResult.Sync.Updated,
		syncResult.Sync.Unchanged,
		syncResult.Sync.Removed,
	)

	// 6. 验证 Server 已连接，但尚未自动启用。
	server, err := repo.GetServer(
		ctx,
		localMCPTestTenantID,
		serverItem.ID,
	)
	if err != nil {
		t.Fatalf("查询 MCP Server 失败: %v", err)
	}

	if server.ConnectionStatus != ConnectionStatusConnected {
		t.Fatalf(
			"期望连接状态为 Connected，实际为 %d",
			server.ConnectionStatus,
		)
	}

	if server.Status != ServerStatusDisabled {
		t.Fatalf(
			"连接成功后 Server 应保持禁用，实际状态为 %d",
			server.Status,
		)
	}

	// 7. 手动启用 Server。
	enabledStatus := ServerStatusEnabled

	_, err = service.UpdateServer(
		ctx,
		UpdateServerInput{
			TenantID: localMCPTestTenantID,
			ID:       serverItem.ID,
			Status:   &enabledStatus,
		},
	)
	if err != nil {
		t.Fatalf("启用 MCP Server 失败: %v", err)
	}

	// 8. 查询自动发现并同步的 Tools。
	tools, err := repo.ListTools(
		ctx,
		localMCPTestTenantID,
		serverItem.ID,
		0,
		100,
	)
	if err != nil {
		t.Fatalf("查询 MCP Tools 失败: %v", err)
	}

	if len(tools) != 2 {
		t.Fatalf(
			"期望发现 2 个 Tools，实际发现 %d 个",
			len(tools),
		)
	}

	toolIDs := make(map[string]uint64)

	for _, tool := range tools {
		toolIDs[tool.ToolName] = tool.ID

		if tool.IsEnabled {
			t.Fatalf(
				"新发现的 Tool %s 应默认禁用",
				tool.ToolName,
			)
		}
	}

	echoToolID, ok := toolIDs["echo"]
	if !ok {
		t.Fatal("未发现 echo Tool")
	}

	projectInfoToolID, ok := toolIDs["get_project_info"]
	if !ok {
		t.Fatal("未发现 get_project_info Tool")
	}

	// 9. 手动启用两个 Tools。
	enabled := true

	for _, tool := range tools {
		_, err := service.UpdateTool(
			ctx,
			UpdateToolInput{
				TenantID:  localMCPTestTenantID,
				ServerID:  serverItem.ID,
				ID:        tool.ID,
				IsEnabled: &enabled,
			},
		)
		if err != nil {
			t.Fatalf(
				"启用 Tool %s 失败: %v",
				tool.ToolName,
				err,
			)
		}
	}

	// 10. 创建真实 Executor。
	executor := NewExecutor(repo, client)

	// 11. 执行 echo。
	echoArguments := json.RawMessage(
		`{"message":"Hello Agent 365 MCP"}`,
	)

	echoResult, err := executor.Execute(
		ctx,
		localMCPTestTenantID,
		serverItem.ID,
		echoToolID,
		echoArguments,
	)
	if err != nil {
		t.Fatalf("执行 echo Tool 失败: %v", err)
	}

	if echoResult.IsError {
		t.Fatalf("echo Tool 返回了执行错误: %s", echoResult.Content)
	}

	echoContent := string(echoResult.Content)

	if !strings.Contains(
		echoContent,
		"Agent 365 MCP Echo: Hello Agent 365 MCP",
	) {
		t.Fatalf(
			"echo 返回内容不符合预期: %s",
			echoContent,
		)
	}

	t.Logf("echo 执行成功，返回内容: %s", echoContent)

	// 12. 执行 get_project_info。
	infoResult, err := executor.Execute(
		ctx,
		localMCPTestTenantID,
		serverItem.ID,
		projectInfoToolID,
		json.RawMessage(`{}`),
	)
	if err != nil {
		t.Fatalf("执行 get_project_info Tool 失败: %v", err)
	}

	if infoResult.IsError {
		t.Fatalf(
			"get_project_info Tool 返回了执行错误: %s",
			infoResult.Content,
		)
	}

	infoContent := string(infoResult.Content)

	if !strings.Contains(infoContent, "Agent 365") {
		t.Fatalf(
			"项目资料结果中缺少 Agent 365: %s",
			infoContent,
		)
	}

	if !strings.Contains(infoContent, "MCP Tool Center") {
		t.Fatalf(
			"项目资料结果中缺少 MCP Tool Center: %s",
			infoContent,
		)
	}

	t.Logf(
		"get_project_info 执行成功，返回内容: %s",
		infoContent,
	)

	t.Log("本地 Python MCP 集成测试全部通过")
}
