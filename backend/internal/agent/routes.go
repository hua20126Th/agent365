package agent

import (
	"agent-365/backend/internal/knowledge"
	"agent-365/backend/internal/mcp"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"agent-365/backend/internal/middleware"
	"agent-365/backend/internal/modelcenter"
)

// RegisterRoutes 注册 Agent CRUD 路由。
func RegisterRoutes(
	authenticated *gin.RouterGroup,
	db *gorm.DB,
	checker middleware.PermissionChecker,
	modelService *modelcenter.Service,
) {
	repo := NewRepository(db)
	knowledgeRepo := knowledge.NewRepository(db)
	mcpRepo := mcp.NewRepository(db)
	service := NewService(repo, modelService, knowledgeRepo, mcpRepo)
	handler := NewHandler(service)

	routes := authenticated.Group("/tenant/agents")

	// 创建 Agent
	routes.POST(
		"",
		middleware.Permission(checker, "agent:create"),
		handler.Create,
	)

	// Agent 列表
	routes.GET(
		"",
		middleware.Permission(checker, "agent:read"),
		handler.List,
	)

	// Agent 详情
	routes.GET(
		"/:id",
		middleware.Permission(checker, "agent:read"),
		handler.Get,
	)

	// 更新 Agent
	routes.PUT(
		"/:id",
		middleware.Permission(checker, "agent:update"),
		handler.Update,
	)

	// 删除 Agent
	routes.DELETE(
		"/:id",
		middleware.Permission(checker, "agent:delete"),
		handler.Delete,
	)

	// 获取 Agent 草稿配置
	routes.GET(
		"/:id/draft/config",
		middleware.Permission(checker, "agent:read"),
		handler.GetDraftConfig,
	)

	// 更新 Agent 草稿配置
	routes.PUT(
		"/:id/draft/config",
		middleware.Permission(checker, "agent:update"),
		handler.UpdateDraftConfig,
	)

	// 获取 Agent 草稿知识库绑定
	routes.GET(
		"/:id/draft/knowledge-bases",
		middleware.Permission(checker, "agent:read"),
		handler.GetDraftKnowledgeBindings,
	)

	// 替换 Agent 草稿知识库绑定
	routes.PUT(
		"/:id/draft/knowledge-bases",
		middleware.Permission(checker, "agent:update"),
		handler.ReplaceDraftKnowledgeBindings,
	)

	// 获取 Agent 草稿版本 MCP 工具绑定
	routes.GET(
		"/:id/draft/tools",
		middleware.Permission(checker, "agent:read"),
		handler.GetDraftToolBindings,
	)

	// 整体替换 Agent 草稿版本 MCP 工具绑定
	routes.PUT(
		"/:id/draft/tools",
		middleware.Permission(checker, "agent:update"),
		handler.ReplaceDraftToolBindings,
	)

	// 获取 Agent 草稿版本完整能力配置
	routes.GET(
		"/:id/draft/capabilities",
		middleware.Permission(checker, "agent:read"),
		handler.GetDraftCapabilities,
	)

	// 获取 Agent Draft Prompt 配置。
	routes.GET(
		"/:id/draft/prompt",
		middleware.Permission(checker, "agent:read"),
		handler.GetDraftPrompt,
	)

	// 更新 Agent Draft Prompt 配置。
	routes.PUT(
		"/:id/draft/prompt",
		middleware.Permission(checker, "agent:update"),
		handler.UpdateDraftPrompt,
	)

	// 获取 Agent Draft Context 配置。
	routes.GET(
		"/:id/draft/context",
		middleware.Permission(checker, "agent:read"),
		handler.GetDraftContext,
	)

	// 更新 Agent Draft Context 配置。
	routes.PUT(
		"/:id/draft/context",
		middleware.Permission(checker, "agent:update"),
		handler.UpdateDraftContext,
	)
}
