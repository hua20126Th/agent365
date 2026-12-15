package middleware

import (
	"context"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
)

// PermissionChecker avoids a middleware -> rbac package dependency.
type PermissionChecker interface {
	CheckPermission(ctx context.Context, tenantID, userID uint64, permissionCode string) (bool, error)
}

func Permission(checker PermissionChecker, permissionCode string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID, userOK := c.Get("user_id")
		tenantID, tenantOK := c.Get("tenant_id")
		uid, uidOK := userID.(uint64)
		tid, tidOK := tenantID.(uint64)
		fmt.Println(permissionCode)
		if !userOK || !tenantOK || !uidOK || !tidOK || uid == 0 || tid == 0 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": 401, "message": "身份认证信息缺失或无效"})
			return
		}

		allowed, err := checker.CheckPermission(c.Request.Context(), tid, uid, permissionCode)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "权限检查失败"})
			return
		}
		if !allowed {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"code": 403, "message": "没有执行该操作的权限"})
			return
		}
		c.Next()
	}
}
