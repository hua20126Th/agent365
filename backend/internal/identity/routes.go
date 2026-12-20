package identity

import (
	"errors"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func RegisterRoutes(v1 *gin.RouterGroup, db *gorm.DB, jwtSecret string) error {
	if db == nil {
		return errors.New("identity: nil database")
	}
	if len(jwtSecret) < 32 {
		return errors.New("identity: JWT secret must be at least 32 characters")
	}
	h := &Handler{db: db, secret: []byte(jwtSecret)}
	v1.POST("/auth/register", h.Register)
	v1.POST("/auth/login", h.Login)
	auth := v1.Group("")
	auth.Use(AuthMiddleware(h.secret))

	auth.GET("/auth/me", h.Me)
	auth.GET("/tenants", h.ListTenants)
	auth.GET("/tenants/current", h.CurrentTenant)
	auth.POST("/tenants/switch", h.SwitchTenant)
	return nil
}
