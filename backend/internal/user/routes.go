package user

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

	routes := authenticated.Group("/tenant/users")

	routes.GET(
		"",
		middleware.Permission(checker, "user:read"),
		handler.ListMembers,
	)

	routes.GET(
		"/:id",
		middleware.Permission(checker, "user:read"),
		handler.GetMember,
	)

	routes.PUT(
		"/:id/status",
		middleware.Permission(checker, "user:update"),
		handler.UpdateMemberStatus,
	)

	routes.DELETE(
		"/:id",
		middleware.Permission(checker, "user:remove"),
		handler.RemoveMember,
	)
}
