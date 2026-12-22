package knowledge

import (
	"os"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterRoutes 注册知识库模块原有路由，保持兼容。
func RegisterRoutes(authenticated *gin.RouterGroup, db *gorm.DB) {
	registerRoutes(authenticated, db, nil, nil, nil, nil)
}

// RegisterRoutesWithVectorization 注册知识库和向量化路由。
func RegisterRoutesWithVectorization(
	authenticated *gin.RouterGroup,
	db *gorm.DB,
	vectorizationService *VectorizationService,
) {
	registerRoutes(authenticated, db, vectorizationService, nil, nil, nil)
}

// RegisterRoutesWithRetrieval 注册知识库、向量化和检索路由。
func RegisterRoutesWithRetrieval(
	authenticated *gin.RouterGroup,
	db *gorm.DB,
	vectorizationService *VectorizationService,
	retrievalService *RetrievalService,
) {
	registerRoutes(
		authenticated,
		db,
		vectorizationService,
		retrievalService,
		nil,
		nil,
	)
}

func RegisterRoutesWithModelBinding(
	authenticated *gin.RouterGroup,
	db *gorm.DB,
	vectorizationService *VectorizationService,
	retrievalService *RetrievalService,
	vectorDeleter VectorDeleter,
	embeddingModels EmbeddingModelResolver,
) {
	registerRoutes(
		authenticated,
		db,
		vectorizationService,
		retrievalService,
		vectorDeleter,
		embeddingModels,
	)
}

// RegisterRoutesWithCleanup 注册完整知识库路由，包括文档清理服务。
func RegisterRoutesWithCleanup(
	authenticated *gin.RouterGroup,
	db *gorm.DB,
	vectorizationService *VectorizationService,
	retrievalService *RetrievalService,
	vectorDeleter VectorDeleter,
) {
	registerRoutes(
		authenticated,
		db,
		vectorizationService,
		retrievalService,
		vectorDeleter,
		nil,
	)
}

func registerRoutes(
	authenticated *gin.RouterGroup,
	db *gorm.DB,
	vectorizationService *VectorizationService,
	retrievalService *RetrievalService,
	vectorDeleter VectorDeleter,
	embeddingModels EmbeddingModelResolver,
) {
	// 1. 知识库管理
	repo := NewRepository(db)
	service := NewServiceWithEmbeddingModelResolver(
		repo,
		embeddingModels,
	)
	handler := NewHandler(service)

	// 2. 统一创建文件存储。
	storageRoot := os.Getenv("AGENT365_STORAGE_ROOT")
	if storageRoot == "" {
		storageRoot = "./storage/knowledge"
	}
	storage := NewLocalStorage(storageRoot)

	// 3. 文档管理与清理服务共用同一个 Storage。
	documentRepo := NewDocumentRepository(db)
	documentService := NewDocumentService(documentRepo, repo, storage)

	if vectorDeleter != nil {
		cleanupService := NewDocumentCleanupService(
			db,
			vectorDeleter,
			storage,
		)
		documentService.SetCleanupService(cleanupService)
	}

	documentHandler := NewDocumentHandler(documentService)

	// 4. 文档解析与 Chunk 管理。
	tenantResolver := TenantIDResolver(
		func(c *gin.Context) (uint64, error) {
			tenantID, ok := contextUint64(c, "tenant_id")
			if !ok {
				return 0, ErrUnauthorizedTenant
			}
			return tenantID, nil
		},
	)

	processingService := NewDocumentProcessingService(db, storage)
	processingHandler := NewDocumentProcessingHandler(
		processingService,
		tenantResolver,
	)

	// 5. 知识库路由组。
	group := authenticated.Group("/knowledge-bases")

	group.POST("", handler.Create)
	group.GET("", handler.List)
	group.GET("/:id", handler.Get)
	group.PUT("/:id", handler.Update)
	group.PATCH("/:id/status", handler.UpdateStatus)
	group.DELETE("/:id", handler.Delete)

	// 6. 文档管理。
	group.POST("/:id/documents", documentHandler.Upload)
	group.GET("/:id/documents", documentHandler.List)
	group.GET("/:id/documents/:document_id", documentHandler.Get)
	group.GET(
		"/:id/documents/:document_id/download",
		documentHandler.Download,
	)
	group.DELETE(
		"/:id/documents/:document_id",
		documentHandler.Delete,
	)

	// 7. 文档解析与 Chunk。
	group.POST(
		"/:id/documents/:document_id/parse",
		processingHandler.Parse,
	)
	group.POST(
		"/:id/documents/:document_id/reparse",
		processingHandler.Reparse,
	)
	group.GET(
		"/:id/documents/:document_id/chunks",
		processingHandler.ListChunks,
	)
	group.GET(
		"/:id/documents/:document_id/parse-status",
		processingHandler.GetParseStatus,
	)

	// 8. Chunk 向量化。
	if vectorizationService != nil {
		vectorizationHandler := NewVectorizationHandler(
			vectorizationService,
			tenantResolver,
		)
		group.POST(
			"/:id/documents/:document_id/vectorize",
			vectorizationHandler.Vectorize,
		)
	}

	// 9. Chunk 向量检索。
	if retrievalService != nil {
		retrievalHandler := NewRetrievalHandler(
			retrievalService,
			tenantResolver,
		)
		group.POST("/:id/retrieve", retrievalHandler.Retrieve)
	}
}
