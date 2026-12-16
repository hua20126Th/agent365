package invitation

import (
	"agent-365/backend/internal/middleware"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterRoutes(
	authenticated *gin.RouterGroup,
	db *gorm.DB,
	checker middleware.PermissionChecker,
) {
	service := NewService(NewRepository(db))
	handler := NewHandler(service)

	tenantRoutes := authenticated.Group("/tenant/invitations")

	tenantRoutes.POST(
		"",
		middleware.Permission(checker, "invitation:create"),
		handler.Create,
	)

	tenantRoutes.GET(
		"",
		middleware.Permission(checker, "invitation:read"),
		handler.List,
	)

	tenantRoutes.GET(
		"/:id",
		middleware.Permission(checker, "invitation:read"),
		handler.Get,
	)

	tenantRoutes.DELETE(
		"/:id",
		middleware.Permission(checker, "invitation:cancel"),
		handler.Cancel,
	)

	// 已登录用户接受发给自己邮箱的邀请。
	authenticated.POST("/invitations/accept", handler.Accept)
}
