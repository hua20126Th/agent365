package server

import (
	"agent-365/backend/internal/department"
	"agent-365/backend/internal/invitation"
	"agent-365/backend/internal/modelcenter"
	"agent-365/backend/internal/user"
	"errors"

	"agent-365/backend/internal/config"
	"agent-365/backend/internal/handler"
	"agent-365/backend/internal/identity"
	"agent-365/backend/internal/knowledge"
	"agent-365/backend/internal/middleware"
	"agent-365/backend/internal/rbac"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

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

	knowledge.RegisterRoutes(authenticated, db)

	// 使用模块二现有的存储实例
	storage := knowledge.NewLocalStorage("./storage/knowledge")

	// 初始化文档解析服务
	processingService := knowledge.NewDocumentProcessingService(
		db,
		storage,
	)

	// 创建租户身份解析器
	tenantResolver := func(c *gin.Context) (uint64, error) {
		value, exists := c.Get("tenant_id")
		if !exists {
			return 0, errors.New("tenant_id not found")
		}

		tenantID, ok := value.(uint64)
		if !ok || tenantID == 0 {
			return 0, errors.New("invalid tenant_id")
		}

		return tenantID, nil
	}

	// 初始化 Handler
	processingHandler := knowledge.NewDocumentProcessingHandler(
		processingService,
		tenantResolver,
	)

	// 注册解析路由
	knowledge.RegisterDocumentProcessingRoutes(
		v1,
		processingHandler,
	)

	return router, nil
}
