package knowledge

import (
	"os"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterRoutes(
	authenticated *gin.RouterGroup,
	db *gorm.DB,
) {
	repo := NewRepository(db)
	service := NewService(repo)
	handler := NewHandler(service)

	// 知识库文档存储
	storageRoot := os.Getenv("AGENT365_STORAGE_ROOT")
	if storageRoot == "" {
		storageRoot = "./storage/knowledge"
	}

	storage := NewLocalStorage(storageRoot)

	documentRepo := NewDocumentRepository(db)
	documentService := NewDocumentService(
		documentRepo,
		repo,
		storage,
	)
	documentHandler := NewDocumentHandler(documentService)

	group := authenticated.Group("/knowledge-bases")
	{
		// 知识库 CRUD
		group.POST("", handler.Create)
		group.GET("", handler.List)
		group.GET("/:id", handler.Get)
		group.PUT("/:id", handler.Update)
		group.PATCH("/:id/status", handler.UpdateStatus)
		group.DELETE("/:id", handler.Delete)

		// 文档解析与 Chunk 管理
		processingService := NewDocumentProcessingService(db, storage)
		processingHandler := NewDocumentProcessingHandler(
			processingService,
			ResolveTenantID,
		)

		// 文档管理
		group.POST("/:id/documents", processingHandler.Upload)
		group.GET("/:id/documents", processingHandler.List)
		group.GET("/:id/documents/:document_id", processingHandler.Get)
		group.GET("/:id/documents/:document_id/download", processingHandler.Download)
		group.DELETE("/:id/documents/:document_id", processingHandler.Delete)
	}
}
