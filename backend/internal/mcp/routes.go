package mcp

import (
	"agent-365/backend/internal/config"
	"agent-365/backend/internal/middleware"
	"agent-365/backend/internal/modelcenter"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterRoutes 注册 MCP Server 和 Tool 管理路由。
func RegisterRoutes(
	authenticated *gin.RouterGroup,
	db *gorm.DB,
	checker middleware.PermissionChecker,
	cfg *config.Config,
) error {
	// 复用 Model Center 的 AES-256-GCM 凭证加密能力。
	cipher, err := modelcenter.NewAESGCMFromConfig(cfg.Security)
	if err != nil {
		return err
	}

	repo := NewRepository(db)
	service := NewService(repo, cipher)
	handler := NewHandler(service)
	handler.SetExecutionLogRepository(repo)
	mcpClient := NewMCPClient(cipher)

	// 只有 development 环境明确开启配置时，才允许使用本地开发连接策略。
	mcpClient.allowLocalEndpoints =
		cfg.App.Env == "development" &&
			cfg.MCP.AllowLocalEndpoints
	// ConnectServer 和 Executor 必须共用同一个 MCP Client。
	service.client = mcpClient
	executor := NewExecutor(repo, mcpClient)

	// 初始化 MCP Tool 执行器。
	handler.SetExecutor(executor)

	routes := authenticated.Group("/mcp")

	// =========================================================
	// MCP Server
	// =========================================================

	routes.POST("/servers", middleware.Permission(checker, "mcp:server:create"), handler.CreateServer)
	routes.GET("/servers", middleware.Permission(checker, "mcp:server:read"), handler.ListServers)

	routes.GET("/servers/:server_id", middleware.Permission(checker, "mcp:server:read"), handler.GetServer)
	routes.PUT("/servers/:server_id", middleware.Permission(checker, "mcp:server:update"), handler.UpdateServer)
	routes.DELETE("/servers/:server_id", middleware.Permission(checker, "mcp:server:delete"), handler.DeleteServer)

	routes.POST("/servers/:server_id/connect", middleware.Permission(checker, "mcp:server:connect"), handler.ConnectServer)
	// =========================================================
	// MCP Tools
	// =========================================================

	routes.POST(
		"/servers/:server_id/tools",
		middleware.Permission(checker, "mcp:tool:create"),
		handler.CreateTool,
	)

	routes.GET(
		"/servers/:server_id/tools",
		middleware.Permission(checker, "mcp:tool:read"),
		handler.ListTools,
	)

	routes.GET(
		"/servers/:server_id/tools/:id",
		middleware.Permission(checker, "mcp:tool:read"),
		handler.GetTool,
	)

	routes.PUT(
		"/servers/:server_id/tools/:id",
		middleware.Permission(checker, "mcp:tool:update"),
		handler.UpdateTool,
	)

	routes.DELETE(
		"/servers/:server_id/tools/:id",
		middleware.Permission(checker, "mcp:tool:delete"),
		handler.DeleteTool,
	)

	// MCP Tool 执行
	routes.POST(
		"/servers/:server_id/tools/:id/execute",
		middleware.Permission(checker, "mcp:tool:invoke"),
		handler.ExecuteTool,
	)

	// MCP Tool 执行历史
	routes.GET(
		"/executions",
		middleware.Permission(checker, "mcp:execution:read"),
		handler.ListExecutions,
	)

	return nil
}
