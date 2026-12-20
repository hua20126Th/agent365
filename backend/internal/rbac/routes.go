package rbac

import (
	"agent-365/backend/internal/middleware"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterRoutes(authenticated *gin.RouterGroup, db *gorm.DB) {
	service := NewService(NewRepository(db))
	h := NewHandler(service)
	routes := authenticated.Group("/rbac")
	routes.GET("/me/permissions", h.ListMyPermissions)
	routes.GET("/roles", middleware.Permission(service, "role:read"), h.ListRoles)
	routes.POST("/roles", middleware.Permission(service, "role:create"), h.CreateRole)
	routes.PUT("/roles/:id", middleware.Permission(service, "role:update"), h.UpdateRole)
	routes.DELETE("/roles/:id", middleware.Permission(service, "role:delete"), h.DeleteRole)
	routes.GET("/permissions", middleware.Permission(service, "role:read"), h.ListPermissions)
	routes.GET("/roles/:id/permissions", middleware.Permission(service, "role:read"), h.ListRolePermissions)
	routes.PUT("/roles/:id/permissions", middleware.Permission(service, "role:assign"), h.AssignPermissions)
	routes.PUT("/users/:id/roles", middleware.Permission(service, "role:assign"), h.AssignUserRoles)
	routes.GET("/users/:id/roles", middleware.Permission(service, "role:read"), h.ListUserRoles)
}
