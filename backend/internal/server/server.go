package server

import (
	"agent-365/backend/internal/department"
	"agent-365/backend/internal/invitation"
	"agent-365/backend/internal/mcp"
	"agent-365/backend/internal/modelcenter"
	"agent-365/backend/internal/user"
	"context"
	"errors"
	"time"

	"agent-365/backend/internal/config"
	"agent-365/backend/internal/handler"
	"agent-365/backend/internal/identity"
	"agent-365/backend/internal/knowledge"
	"agent-365/backend/internal/middleware"
	"agent-365/backend/internal/qdrant"
	"agent-365/backend/internal/rbac"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type modelCenterEmbeddingResolver struct {
	service *modelcenter.Service
}

// knowledgeRAGRetriever 将 knowledge 检索服务适配为 modelcenter 接口。
type knowledgeRAGRetriever struct {
	service *knowledge.RetrievalService
}

func (r knowledgeRAGRetriever) Retrieve(
	ctx context.Context,
	tenantID uint64,
	knowledgeBaseID uint64,
	req modelcenter.RAGRetrievalRequest,
) (*modelcenter.RAGRetrievalResult, error) {
	if r.service == nil {
		return nil, errors.New("knowledge retrieval service is not configured")
	}

	result, err := r.service.Retrieve(
		ctx,
		tenantID,
		knowledgeBaseID,
		knowledge.RetrievalRequest{
			Query:          req.Query,
			TopK:           req.TopK,
			ScoreThreshold: req.ScoreThreshold,
		},
	)
	if err != nil {
		return nil, err
	}

	response := &modelcenter.RAGRetrievalResult{
		Items: make([]modelcenter.RAGRetrievalItem, 0, len(result.Items)),
	}

	for _, item := range result.Items {
		response.Items = append(response.Items, modelcenter.RAGRetrievalItem{
			ChunkID:    item.Chunk.ID,
			DocumentID: item.Chunk.DocumentID,
			ChunkIndex: item.Chunk.ChunkIndex,
			Content:    item.Chunk.Content,
			Score:      item.Score,
		})
	}

	return response, nil
}

func (r modelCenterEmbeddingResolver) ResolveEmbeddingModel(
	ctx context.Context,
	tenantID uint64,
	modelID uint64,
) (*knowledge.EmbeddingModelInfo, error) {
	if r.service == nil {
		return nil, errors.New("model center service is not configured")
	}

	model, err := r.service.GetModel(ctx, tenantID, modelID)
	if err != nil {
		return nil, err
	}

	if model == nil {
		return nil, gorm.ErrRecordNotFound
	}

	return &knowledge.EmbeddingModelInfo{
		ID:        model.ID,
		ModelCode: model.ModelCode,
		ModelType: model.ModelType,
		Status:    model.Status,
	}, nil
}

func NewRouter(cfg *config.Config, log *zap.Logger, db *gorm.DB, redisClient *redis.Client) (*gin.Engine, error) {
	if cfg.App.Env == "production" {
		gin.SetMode(gin.ReleaseMode)
	} else {
		gin.SetMode(gin.DebugMode)
	}
	if len(cfg.Auth.JWTSecret) < 32 {
		return nil, errors.New("auth.jwt_secret must be at least 32 characters")
	}

	router := gin.New()
	router.Use(middleware.RequestID(), middleware.Recovery(log), middleware.Logger(log))

	health := handler.NewHealthHandler(db, redisClient)
	router.GET("/health/live", health.Live)
	router.GET("/health/ready", health.Ready)

	v1 := router.Group("/api/v1")
	v1.GET("/ping", func(c *gin.Context) {
		c.JSON(200, gin.H{"message": "Agent 365 API is working"})
	})
	if err := identity.RegisterRoutes(v1, db, cfg.Auth.JWTSecret); err != nil {
		return nil, err
	}

	// All routes in this group require a valid Day 3 JWT.
	authenticated := v1.Group("")
	authenticated.Use(
		identity.AuthMiddleware([]byte(cfg.Auth.JWTSecret)),
	)

	// RBAC
	rbacService := rbac.NewService(
		rbac.NewRepository(db),
	)

	rbac.RegisterRoutes(authenticated, db)

	// User Management
	user.RegisterRoutes(authenticated, db, rbacService)

	// Invitation Management
	invitation.RegisterRoutes(authenticated, db, rbacService)

	department.RegisterRoutes(authenticated, db, rbacService)

	// Model Center
	if err := modelcenter.RegisterRoutes(authenticated, db, rbacService, cfg); err != nil {
		return nil, err
	}

	// MCP Tool Center
	if err := mcp.RegisterRoutes(authenticated, db, rbacService, cfg); err != nil {
		return nil, err
	}

	// Qdrant Client
	qdrantClient, err := qdrant.NewClient(qdrant.Config{
		URL:        cfg.Qdrant.URL,
		Collection: cfg.Qdrant.Collection,
		APIKey:     cfg.Qdrant.APIKey,
		Timeout:    time.Duration(cfg.Qdrant.TimeoutSeconds) * time.Second,
		VectorSize: cfg.Qdrant.VectorSize,
		Distance:   cfg.Qdrant.Distance,
	})
	if err != nil {
		return nil, err
	}

	// 确保 Collection 存在且配置正确。
	qdrantCtx, cancel := context.WithTimeout(
		context.Background(),
		15*time.Second,
	)
	defer cancel()

	if err := qdrantClient.EnsureCollection(qdrantCtx); err != nil {
		return nil, err
	}

	// 构造现有模型中心 Runtime。
	// 使用现有租户 Provider 配置、加密 API Key 和默认 Embedding 模型。
	cipher, err := modelcenter.NewAESGCMFromConfig(cfg.Security)
	if err != nil {
		return nil, err
	}

	modelService := modelcenter.NewService(
		modelcenter.NewRepository(db),
		cipher,
	)

	embeddingRuntime := modelcenter.NewEmbeddingRuntimeService(modelService)

	// 将 Runtime 适配为知识库模块使用的 EmbeddingFunc。
	embeddingFunc := func(
		ctx context.Context,
		tenantID uint64,
		modelID uint64,
		texts []string,
	) ([][]float64, error) {
		response, err := embeddingRuntime.Embed(
			ctx,
			tenantID,
			modelcenter.EmbeddingInput{
				ModelID: modelID,
				Input:   texts,
			},
		)
		if err != nil {
			return nil, err
		}

		return response.Vectors, nil
	}

	// 创建向量化服务。
	vectorizationService := knowledge.NewVectorizationService(
		db,
		qdrantClient,
		embeddingFunc,
	)

	// 创建知识库 Repository。
	knowledgeRepo := knowledge.NewRepository(db)

	// 创建 Chunk Repository。
	chunkRepo := knowledge.NewChunkRepository(db)

	// 创建向量检索服务。
	// 检索时根据知识库自动读取 EmbeddingModelID。
	retrievalService := knowledge.NewRetrievalService(
		knowledgeRepo,
		chunkRepo,
		qdrantClient,
		embeddingFunc,
	)

	// 注册知识库路由，保留原有功能。
	knowledge.RegisterRoutesWithModelBinding(
		authenticated,
		db,
		vectorizationService,
		retrievalService,
		qdrantClient,
		modelCenterEmbeddingResolver{
			service: modelService,
		},
	)

	// 注册 RAG Chat 路由。
	modelcenter.RegisterRAGChatRoutes(
		authenticated,
		db,
		rbacService,
		modelService,
		knowledgeRAGRetriever{
			service: retrievalService,
		},
	)
	return router, nil
}
