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

	routes := authenticated.Group("/mcp")

	// =========================================================
	// MCP Server
	// =========================================================

	routes.POST("/servers", middleware.Permission(checker, "mcp:server:create"), handler.CreateServer)
	routes.GET("/servers", middleware.Permission(checker, "mcp:server:read"), handler.ListServers)

	routes.GET("/servers/:server_id", middleware.Permission(checker, "mcp:server:read"), handler.GetServer)
	routes.PUT("/servers/:server_id", middleware.Permission(checker, "mcp:server:update"), handler.UpdateServer)
	routes.DELETE("/servers/:server_id", middleware.Permission(checker, "mcp:server:delete"), handler.DeleteServer)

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

	return nil
}
