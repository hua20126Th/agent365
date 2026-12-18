package knowledge

import (
	"os"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterRoutes 必须传入已经挂载认证中间件的路由组。
// 本模块的所有知识库、文档及解析接口均注册在该认证组下。
func RegisterRoutes(authenticated *gin.RouterGroup, db *gorm.DB) {
	repo := NewRepository(db)
	service := NewService(repo)
	handler := NewHandler(service)

	storageRoot := os.Getenv("AGENT365_STORAGE_ROOT")
	if storageRoot == "" {
		storageRoot = "./storage/knowledge"
	}
	storage := NewLocalStorage(storageRoot)

	documentRepo := NewDocumentRepository(db)
	documentService := NewDocumentService(documentRepo, repo, storage)
	documentHandler := NewDocumentHandler(documentService)

	processingService := NewDocumentProcessingService(db, storage)
	processingHandler := NewDocumentProcessingHandler(processingService, func(c *gin.Context) (uint64, error) {
		tenantID, ok := contextUint64(c, "tenant_id")
		if !ok {
			return 0, ErrUnauthorizedTenant
		}
		return tenantID, nil
	})

	group := authenticated.Group("/knowledge-bases")
	group.POST("", handler.Create)
	group.GET("", handler.List)
	group.GET("/:id", handler.Get)
	group.PUT("/:id", handler.Update)
	group.PATCH("/:id/status", handler.UpdateStatus)
	group.DELETE("/:id", handler.Delete)

	group.POST("/:id/documents", documentHandler.Upload)
	group.GET("/:id/documents", documentHandler.List)
	group.GET("/:id/documents/:document_id", documentHandler.Get)
	group.GET("/:id/documents/:document_id/download", documentHandler.Download)
	group.DELETE("/:id/documents/:document_id", documentHandler.Delete)

	group.POST("/:id/documents/:document_id/parse", processingHandler.Parse)
	group.POST("/:id/documents/:document_id/reparse", processingHandler.Reparse)
	group.GET("/:id/documents/:document_id/chunks", processingHandler.ListChunks)
	group.GET("/:id/documents/:document_id/parse-status", processingHandler.GetParseStatus)
}
