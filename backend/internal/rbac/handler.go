package rbac

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func tenantIDFromContext(c *gin.Context) (uint64, bool) {
	v, ok := c.Get("tenant_id")
	if !ok {
		return 0, false
	}
	id, ok := v.(uint64)
	return id, ok && id > 0
}
func parsePathID(c *gin.Context) (uint64, error) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		return 0, errors.New("ID无效")
	}
	return id, nil
}
func apiError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "记录不存在"})
	default:
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": err.Error()})
	}
}
func tenantOrAbort(c *gin.Context) (uint64, bool) {
	id, ok := tenantIDFromContext(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": 401, "message": "租户身份信息缺失"})
	}
	return id, ok
}

func (h *Handler) CreateRole(c *gin.Context) {
	tenantID, ok := tenantOrAbort(c)
	if !ok {
		return
	}
	var req struct {
		Name        string `json:"name" binding:"required"`
		Code        string `json:"code" binding:"required"`
		Description string `json:"description"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"code": 400, "message": "请求参数错误"})
		return
	}
	role, err := h.service.CreateRole(c.Request.Context(), tenantID, req.Name, req.Code, req.Description)
	if err != nil {
		apiError(c, err)
		return
	}
	c.JSON(201, gin.H{"code": 0, "message": "创建成功", "data": role})
}
func (h *Handler) ListRoles(c *gin.Context) {
	tenantID, ok := tenantOrAbort(c)
	if !ok {
		return
	}
	roles, err := h.service.ListRoles(c.Request.Context(), tenantID)
	if err != nil {
		apiError(c, err)
		return
	}
	c.JSON(200, gin.H{"code": 0, "data": roles})
}
func (h *Handler) UpdateRole(c *gin.Context) {
	tenantID, ok := tenantOrAbort(c)
	if !ok {
		return
	}
	roleID, err := parsePathID(c)
	if err != nil {
		c.JSON(400, gin.H{"code": 400, "message": err.Error()})
		return
	}
	var req struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
		Status      *int8   `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"code": 400, "message": "请求参数错误"})
		return
	}
	updates := map[string]interface{}{}
	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.Status != nil {
		updates["status"] = *req.Status
	}
	if err := h.service.UpdateRole(c.Request.Context(), tenantID, roleID, updates); err != nil {
		apiError(c, err)
		return
	}
	c.JSON(200, gin.H{"code": 0, "message": "修改成功"})
}
func (h *Handler) DeleteRole(c *gin.Context) {
	tenantID, ok := tenantOrAbort(c)
	if !ok {
		return
	}
	roleID, err := parsePathID(c)
	if err != nil {
		c.JSON(400, gin.H{"code": 400, "message": err.Error()})
		return
	}
	if err := h.service.DeleteRole(c.Request.Context(), tenantID, roleID); err != nil {
		apiError(c, err)
		return
	}
	c.JSON(200, gin.H{"code": 0, "message": "删除成功"})
}
func (h *Handler) ListPermissions(c *gin.Context) {
	items, err := h.service.ListPermissions(c.Request.Context())
	if err != nil {
		apiError(c, err)
		return
	}
	c.JSON(200, gin.H{"code": 0, "data": items})
}
func (h *Handler) AssignPermissions(c *gin.Context) {
	tenantID, ok := tenantOrAbort(c)
	if !ok {
		return
	}
	roleID, err := parsePathID(c)
	if err != nil {
		c.JSON(400, gin.H{"code": 400, "message": err.Error()})
		return
	}
	var req struct {
		PermissionIDs []uint64 `json:"permission_ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"code": 400, "message": "请求参数错误"})
		return
	}
	if req.PermissionIDs == nil {
		req.PermissionIDs = []uint64{}
	}
	if err := h.service.AssignPermissions(c.Request.Context(), tenantID, roleID, req.PermissionIDs); err != nil {
		apiError(c, err)
		return
	}
	c.JSON(200, gin.H{"code": 0, "message": "权限分配成功"})
}
func (h *Handler) AssignUserRoles(c *gin.Context) {
	tenantID, ok := tenantOrAbort(c)
	if !ok {
		return
	}
	userID, err := parsePathID(c)
	if err != nil {
		c.JSON(400, gin.H{"code": 400, "message": err.Error()})
		return
	}
	var req struct {
		RoleIDs []uint64 `json:"role_ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"code": 400, "message": "请求参数错误"})
		return
	}
	if req.RoleIDs == nil {
		req.RoleIDs = []uint64{}
	}
	if err := h.service.AssignUserRoles(c.Request.Context(), tenantID, userID, req.RoleIDs); err != nil {
		apiError(c, err)
		return
	}
	c.JSON(200, gin.H{"code": 0, "message": "用户角色分配成功"})
}
func (h *Handler) ListUserRoles(c *gin.Context) {
	tenantID, ok := tenantOrAbort(c)
	if !ok {
		return
	}
	userID, err := parsePathID(c)
	if err != nil {
		c.JSON(400, gin.H{"code": 400, "message": err.Error()})
		return
	}
	roles, err := h.service.ListUserRoles(c.Request.Context(), tenantID, userID)
	if err != nil {
		apiError(c, err)
		return
	}
	c.JSON(200, gin.H{"code": 0, "data": roles})
}
