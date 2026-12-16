package department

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

	routes := authenticated.Group("/tenant/departments")

	routes.POST(
		"",
		middleware.Permission(checker, "department:create"),
		handler.Create,
	)

	routes.GET(
		"",
		middleware.Permission(checker, "department:read"),
		handler.List,
	)

	// 固定路径必须放在 /:id 之前。
	routes.GET(
		"/tree",
		middleware.Permission(checker, "department:read"),
		handler.Tree,
	)

	routes.GET(
		"/:id",
		middleware.Permission(checker, "department:read"),
		handler.Get,
	)

	routes.PUT(
		"/:id",
		middleware.Permission(checker, "department:update"),
		handler.Update,
	)

	routes.DELETE(
		"/:id",
		middleware.Permission(checker, "department:delete"),
		handler.Delete,
	)

	routes.GET(
		"/:id/members",
		middleware.Permission(checker, "department:read"),
		handler.ListMembers,
	)

	routes.POST(
		"/:id/members",
		middleware.Permission(checker, "department:member:assign"),
		handler.AssignMember,
	)

	routes.DELETE(
		"/:id/members/:user_id",
		middleware.Permission(checker, "department:member:remove"),
		handler.RemoveMember,
	)
}
