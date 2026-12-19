package knowledge

import (
	"os"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterRoutes 注册知识库模块原有路由。
// 保留原来的函数签名，兼容现有调用代码。
func RegisterRoutes(authenticated *gin.RouterGroup, db *gorm.DB) {
	registerRoutes(authenticated, db, nil, nil)
}

// RegisterRoutesWithVectorization 注册知识库模块路由及 Chunk 向量化路由。
func RegisterRoutesWithVectorization(
	authenticated *gin.RouterGroup,
	db *gorm.DB,
	vectorizationService *VectorizationService,
) {
	registerRoutes(authenticated, db, vectorizationService, nil)
}

// RegisterRoutesWithRetrieval 注册知识库、向量化和向量检索路由。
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
	)
}

// registerRoutes 统一注册知识库模块路由。
func registerRoutes(
	authenticated *gin.RouterGroup,
	db *gorm.DB,
	vectorizationService *VectorizationService,
	retrievalService *RetrievalService,
) {
	// =========================
	// 1. 知识库管理
	// =========================

	repo := NewRepository(db)
	service := NewService(repo)
	handler := NewHandler(service)

	// =========================
	// 2. 文档存储
	// =========================

	storageRoot := os.Getenv("AGENT365_STORAGE_ROOT")
	if storageRoot == "" {
		storageRoot = "./storage/knowledge"
	}

	storage := NewLocalStorage(storageRoot)

	// =========================
	// 3. 文档管理
	// =========================

	documentRepo := NewDocumentRepository(db)
	documentService := NewDocumentService(
		documentRepo,
		repo,
		storage,
	)
	documentHandler := NewDocumentHandler(documentService)

	// =========================
	// 4. 文档解析与 Chunk 管理
	// =========================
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

	// =========================
	// 5. 知识库路由组
	// =========================

	group := authenticated.Group("/knowledge-bases")

	// 知识库 CRUD
	group.POST("", handler.Create)
	group.GET("", handler.List)
	group.GET("/:id", handler.Get)
	group.PUT("/:id", handler.Update)
	group.PATCH("/:id/status", handler.UpdateStatus)
	group.DELETE("/:id", handler.Delete)

	// =========================
	// 6. 文档管理路由
	// =========================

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

	// =========================
	// 7. 文档解析与 Chunk 路由
	// =========================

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

	// =========================
	// 8. Chunk 向量化路由
	// =========================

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

	// =========================
	// 9. Chunk 向量检索路由
	// =========================

	if retrievalService != nil {
		retrievalHandler := NewRetrievalHandler(
			retrievalService,
			tenantResolver,
		)

		group.POST(
			"/:id/retrieve",
			retrievalHandler.Retrieve,
		)
	}
}
