package mcp

import (
	"context"
	"errors"
	"time"
)

var ErrServerConnectionFailed = errors.New("MCP Server 连接失败")

// ToolDiscoverer 定义远端 MCP Tool 发现能力。
// 生产环境使用 MCPClient，单元测试可以注入 Fake 实现。
type ToolDiscoverer interface {
	DiscoverTools(
		ctx context.Context,
		server *Server,
	) ([]DiscoveredTool, error)
}

// ConnectServerResult 是 MCP Server 连接及 Tool 同步结果。
type ConnectServerResult struct {
	Server *ServerItem    `json:"server"`
	Sync   ToolSyncResult `json:"sync"`
}

const (
	// 单次连接、初始化和 Tool 分页发现的总超时时间。
	mcpConnectTimeout = 30 * time.Second

	// 不向 API 和数据库暴露底层网络、SDK 或认证错误。
	mcpConnectionFailureMessage = "连接失败，请检查 MCP Server 地址、认证配置和网络"
)

// ConnectServer 连接远端 MCP Server，发现并同步全部 Tools。
//
// 处理流程：
// 1. 按 tenantID 查询 Server，确保租户隔离。
// 2. 建立带总超时的 MCP 连接。
// 3. 发现远端全部 Tools。
// 4. 在同一个数据库事务中同步 Tools 并更新连接状态。
// 5. 返回 Server 和同步统计信息。
//
// 注意：连接成功不会自动启用 Server 或 Tool。
func (s *Service) ConnectServer(
	ctx context.Context,
	tenantID uint64,
	serverID uint64,
) (*ConnectServerResult, error) {
	if tenantID == 0 || serverID == 0 {
		return nil, ErrInvalidInput
	}

	if s.client == nil {
		return nil, ErrServerConnectionFailed
	}

	server, err := s.repo.GetServer(ctx, tenantID, serverID)
	if err != nil {
		return nil, err
	}

	if server.TransportType != TransportStreamableHTTP {
		return nil, ErrInvalidTransport
	}

	connectCtx, cancel := context.WithTimeout(ctx, mcpConnectTimeout)
	defer cancel()

	discovered, err := s.client.DiscoverTools(connectCtx, server)
	if err != nil {
		// 即使连接失败，也尽量记录连接状态。
		// 不保存底层错误，防止泄露凭证、请求头或内部网络信息。
		_ = s.repo.UpdateServerConnectionStatus(
			ctx,
			tenantID,
			serverID,
			ConnectionStatusError,
			mcpConnectionFailureMessage,
		)

		return nil, ErrServerConnectionFailed
	}

	// Tool 同步和 Server 连接成功状态必须原子提交。
	syncResult, err := s.repo.SyncDiscoveredToolsAndConnect(
		ctx,
		tenantID,
		serverID,
		discovered,
	)
	if err != nil {
		_ = s.repo.UpdateServerConnectionStatus(
			ctx,
			tenantID,
			serverID,
			ConnectionStatusError,
			mcpConnectionFailureMessage,
		)

		return nil, ErrServerConnectionFailed
	}

	// 重新读取数据库中的 Server，确保返回最新连接状态。
	updatedServer, err := s.repo.GetServer(ctx, tenantID, serverID)
	if err != nil {
		// 此时同步事务已经成功，不应错误地将连接状态回滚为失败。
		return nil, errors.New("MCP Server 已连接，但读取连接结果失败")
	}

	item := toServerItem(updatedServer)

	return &ConnectServerResult{
		Server: &item,
		Sync:   syncResult,
	}, nil
}
