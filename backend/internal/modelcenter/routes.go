package modelcenter

import (
	"agent-365/backend/internal/config"
	"agent-365/backend/internal/middleware"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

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

	repo := NewRepository(db)
	service := NewService(repo, cipher)
	handler := NewHandler(service)
	chatHandler := NewChatHandler(service)
	embeddingHandler := NewEmbeddingHandler(service)
	routes := authenticated.Group("/model-center")

	// Provider
	routes.POST("/providers", middleware.Permission(checker, "model:provider:create"),
		handler.CreateProvider,
	)
	routes.GET("/providers", middleware.Permission(checker, "model:provider:read"),
		handler.ListProviders,
	)
	routes.GET("/providers/:id", middleware.Permission(checker, "model:provider:read"),
		handler.GetProvider,
	)
	routes.PUT("/providers/:id", middleware.Permission(checker, "model:provider:update"),
		handler.UpdateProvider,
	)
	routes.DELETE("/providers/:id", middleware.Permission(checker, "model:provider:delete"),
		handler.DeleteProvider,
	)

	// Model
	routes.POST("/models", middleware.Permission(checker, "model:create"),
		handler.CreateModel,
	)
	routes.GET("/models", middleware.Permission(checker, "model:read"),
		handler.ListModels,
	)

	// 固定路由必须放在动态ID路由之前
	routes.GET("/models/default", middleware.Permission(checker, "model:read"),
		handler.GetDefaultModel,
	)

	routes.GET("/models/:id", middleware.Permission(checker, "model:read"),
		handler.GetModel,
	)
	routes.PUT("/models/:id", middleware.Permission(checker, "model:update"),
		handler.UpdateModel,
	)
	routes.DELETE("/models/:id", middleware.Permission(checker, "model:delete"),
		handler.DeleteModel,
	)

	// Model Runtime
	routes.POST("/chat/completions", middleware.Permission(checker, "model:invoke"),
		chatHandler.Complete,
	)

	routes.POST("/chat/stream", middleware.Permission(checker, "model:invoke"),
		chatHandler.Stream,
	)

	routes.POST("/models/:id/test", middleware.Permission(checker, "model:invoke"),
		chatHandler.TestModel,
	)

	routes.POST("/embeddings", middleware.Permission(checker, "model:invoke"),
		embeddingHandler.Embed,
	)

	return nil
}
