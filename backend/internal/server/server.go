package server

import (
	"context"
	"errors"
	"time"

	"agent-365/backend/internal/agent"
	"agent-365/backend/internal/config"
	"agent-365/backend/internal/department"
	"agent-365/backend/internal/handler"
	"agent-365/backend/internal/identity"
	"agent-365/backend/internal/invitation"
	"agent-365/backend/internal/knowledge"
	"agent-365/backend/internal/mcp"
	"agent-365/backend/internal/middleware"
	"agent-365/backend/internal/modelcenter"
	"agent-365/backend/internal/qdrant"
	"agent-365/backend/internal/rbac"
	"agent-365/backend/internal/user"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type modelCenterEmbeddingResolver struct {
	service *modelcenter.Service
}

// knowledgeRAGRetriever 将 Knowledge 检索服务适配为 Model Center 接口。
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

func NewRouter(
	cfg *config.Config,
	log *zap.Logger,
	db *gorm.DB,
	redisClient *redis.Client,
) (*gin.Engine, error) {
	if cfg.App.Env == "production" {
		gin.SetMode(gin.ReleaseMode)
	} else {
		gin.SetMode(gin.DebugMode)
	}

	if len(cfg.Auth.JWTSecret) < 32 {
		return nil, errors.New("auth.jwt_secret must be at least 32 characters")
	}

	router := gin.New()
	router.Use(
		middleware.RequestID(),
		middleware.Recovery(log),
		middleware.Logger(log),
	)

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

	// 所有业务路由均要求有效 JWT。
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

	// Department Management
	department.RegisterRoutes(authenticated, db, rbacService)

	// =========================================================
	// Shared Model Center Service
	// 整个 Server 只创建一个 Model Center Service。
	// =========================================================

	cipher, err := modelcenter.NewAESGCMFromConfig(cfg.Security)
	if err != nil {
		return nil, err
	}

	modelService := modelcenter.NewService(
		modelcenter.NewRepository(db),
		cipher,
	)

	// Model Center CRUD / Runtime / Chat Routes
	if err := modelcenter.RegisterRoutesWithService(
		authenticated,
		db,
		rbacService,
		modelService,
	); err != nil {
		return nil, err
	}

	// Agent CRUD Routes
	// Agent Service 复用共享的 Model Center Service。
	agent.RegisterRoutes(
		authenticated,
		db,
		rbacService,
		modelService,
	)

	// MCP Tool Center
	if err := mcp.RegisterRoutes(
		authenticated,
		db,
		rbacService,
		cfg,
	); err != nil {
		return nil, err
	}

	// =========================================================
	// Qdrant Client
	// =========================================================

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

	// =========================================================
	// Embedding Runtime
	// 使用共享 Model Center Service。
	// =========================================================

	embeddingRuntime := modelcenter.NewEmbeddingRuntimeService(modelService)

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

	// =========================================================
	// Knowledge Runtime
	// =========================================================

	vectorizationService := knowledge.NewVectorizationService(
		db,
		qdrantClient,
		embeddingFunc,
	)

	knowledgeRepo := knowledge.NewRepository(db)
	chunkRepo := knowledge.NewChunkRepository(db)

	retrievalService := knowledge.NewRetrievalService(
		knowledgeRepo,
		chunkRepo,
		qdrantClient,
		embeddingFunc,
	)

	// Knowledge Routes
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

	// RAG Chat Routes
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
