package modelcenter

import (
	"agent-365/backend/internal/middleware"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterRAGChatRoutes 在检索服务初始化完成后注册 RAG Chat 路由。
func RegisterRAGChatRoutes(
	authenticated *gin.RouterGroup,
	db *gorm.DB,
	checker middleware.PermissionChecker,
	service *Service,
	retriever RAGRetriever,
) {
	handler := NewRAGChatHandler(db, service, retriever)
	routes := authenticated.Group("/model-center")

	routes.POST(
		"/chat/sessions/:id/rag-stream",
		middleware.Permission(checker, "model:invoke"),
		handler.Stream,
	)
}
