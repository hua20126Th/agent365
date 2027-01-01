package modelcenter

import (
	"agent-365/backend/internal/config"
	"agent-365/backend/internal/middleware"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterRoutes 保留原有注册入口，兼容已有调用方。
func RegisterRoutes(
	authenticated *gin.RouterGroup,
	db *gorm.DB,
	checker middleware.PermissionChecker,
	cfg *config.Config,
) error {
	cipher, err := NewAESGCMFromConfig(cfg.Security)
	if err != nil {
		return err
	}

	service := NewService(
		NewRepository(db),
		cipher,
	)

	return RegisterRoutesWithService(
		authenticated,
		db,
		checker,
		service,
	)
}

// RegisterRoutesWithService 使用外部注入的共享 Model Center Service。
func RegisterRoutesWithService(
	authenticated *gin.RouterGroup,
	db *gorm.DB,
	checker middleware.PermissionChecker,
	service *Service,
) error {
	handler := NewHandler(service)
	chatHandler := NewChatHandler(service)
	chatHistoryHandler := NewChatHistoryHandler(db)
	chatSessionHandler := NewChatSessionHandler(db, service)
	embeddingHandler := NewEmbeddingHandler(service)

	routes := authenticated.Group("/model-center")

	// Provider
	routes.POST(
		"/providers",
		middleware.Permission(checker, "model:provider:create"),
		handler.CreateProvider,
	)
	routes.GET(
		"/providers",
		middleware.Permission(checker, "model:provider:read"),
		handler.ListProviders,
	)
	routes.GET(
		"/providers/:id",
		middleware.Permission(checker, "model:provider:read"),
		handler.GetProvider,
	)
	routes.PUT(
		"/providers/:id",
		middleware.Permission(checker, "model:provider:update"),
		handler.UpdateProvider,
	)
	routes.DELETE(
		"/providers/:id",
		middleware.Permission(checker, "model:provider:delete"),
		handler.DeleteProvider,
	)

	// Model
	routes.POST(
		"/models",
		middleware.Permission(checker, "model:create"),
		handler.CreateModel,
	)
	routes.GET(
		"/models",
		middleware.Permission(checker, "model:read"),
		handler.ListModels,
	)

	// 固定路由必须放在动态 ID 路由之前。
	routes.GET(
		"/models/default",
		middleware.Permission(checker, "model:read"),
		handler.GetDefaultModel,
	)

	routes.GET(
		"/models/:id",
		middleware.Permission(checker, "model:read"),
		handler.GetModel,
	)
	routes.PUT(
		"/models/:id",
		middleware.Permission(checker, "model:update"),
		handler.UpdateModel,
	)
	routes.DELETE(
		"/models/:id",
		middleware.Permission(checker, "model:delete"),
		handler.DeleteModel,
	)

	// Model Runtime
	routes.POST(
		"/chat/completions",
		middleware.Permission(checker, "model:invoke"),
		chatHandler.Complete,
	)
	routes.POST(
		"/chat/stream",
		middleware.Permission(checker, "model:invoke"),
		chatHandler.Stream,
	)
	routes.POST(
		"/models/:id/test",
		middleware.Permission(checker, "model:invoke"),
		chatHandler.TestModel,
	)
	routes.POST(
		"/embeddings",
		middleware.Permission(checker, "model:invoke"),
		embeddingHandler.Embed,
	)

	// Chat History
	routes.POST(
		"/chat/sessions",
		middleware.Permission(checker, "model:invoke"),
		chatHistoryHandler.Create,
	)
	routes.GET(
		"/chat/sessions",
		middleware.Permission(checker, "model:invoke"),
		chatHistoryHandler.List,
	)
	routes.GET(
		"/chat/sessions/:id",
		middleware.Permission(checker, "model:invoke"),
		chatHistoryHandler.Get,
	)
	routes.DELETE(
		"/chat/sessions/:id",
		middleware.Permission(checker, "model:invoke"),
		chatHistoryHandler.Delete,
	)
	routes.POST(
		"/chat/sessions/:id/stream",
		middleware.Permission(checker, "model:invoke"),
		chatSessionHandler.Stream,
	)
	routes.POST(
		"/chat/sessions/:id/regenerate",
		middleware.Permission(checker, "model:invoke"),
		chatSessionHandler.Regenerate,
	)
	routes.POST(
		"/chat/sessions/:id/edit-resend",
		middleware.Permission(checker, "model:invoke"),
		chatSessionHandler.EditResend,
	)

	return nil
}
