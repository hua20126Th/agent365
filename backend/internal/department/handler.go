package department

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) tenantOrAbort(c *gin.Context) (uint64, bool) {
	value, exists := c.Get("tenant_id")
	if !exists {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "租户身份信息缺失",
			"data":    nil,
		})
		return 0, false
	}

	tenantID, ok := value.(uint64)
	if !ok || tenantID == 0 {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "租户身份信息无效",
			"data":    nil,
		})
		return 0, false
	}

	return tenantID, true
}

func parseID(value, field string) (uint64, error) {
	id, err := strconv.ParseUint(value, 10, 64)
	if err != nil || id == 0 {
		return 0, errors.New(field + "无效")
	}
	return id, nil
}

func (h *Handler) respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound),
		errors.Is(err, ErrDepartmentNotFound),
		errors.Is(err, ErrParentNotFound),
		errors.Is(err, ErrMemberNotFound):
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": err.Error(),
			"data":    nil,
		})

	case errors.Is(err, ErrDepartmentExists),
		errors.Is(err, ErrDepartmentNotEmpty),
		errors.Is(err, ErrMemberAssigned),
		errors.Is(err, ErrMemberNotAssigned):
		c.JSON(http.StatusConflict, gin.H{
			"code":    409,
			"message": err.Error(),
			"data":    nil,
		})

	case errors.Is(err, ErrInvalidInput),
		errors.Is(err, ErrDepartmentCycle):
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": err.Error(),
			"data":    nil,
		})

	default:
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "服务器内部错误",
			"data":    nil,
		})
	}
}

func (h *Handler) Create(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	var req struct {
		ParentID    uint64 `json:"parent_id"`
		Name        string `json:"name" binding:"required"`
		Code        string `json:"code" binding:"required"`
		Description string `json:"description"`
		Sort        int    `json:"sort"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "请求参数错误", "data": nil,
		})
		return
	}

	result, err := h.service.Create(c.Request.Context(), CreateDepartmentInput{
		TenantID:    tenantID,
		ParentID:    req.ParentID,
		Name:        req.Name,
		Code:        req.Code,
		Description: req.Description,
		Sort:        req.Sort,
	})
	if err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"code": 0, "message": "部门创建成功", "data": result,
	})
}

func (h *Handler) List(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	result, err := h.service.List(c.Request.Context(), tenantID)
	if err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0, "message": "ok", "data": result,
	})
}

func (h *Handler) Tree(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	result, err := h.service.Tree(c.Request.Context(), tenantID)
	if err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0, "message": "ok", "data": result,
	})
}

func (h *Handler) Get(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	departmentID, err := parseID(c.Param("id"), "部门ID")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": err.Error(), "data": nil,
		})
		return
	}

	result, err := h.service.Get(c.Request.Context(), tenantID, departmentID)
	if err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0, "message": "ok", "data": result,
	})
}

func (h *Handler) Update(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	departmentID, err := parseID(c.Param("id"), "部门ID")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": err.Error(), "data": nil,
		})
		return
	}

	var req struct {
		ParentID    *uint64 `json:"parent_id"`
		Name        *string `json:"name"`
		Description *string `json:"description"`
		Sort        *int    `json:"sort"`
		Status      *int8   `json:"status"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "请求参数错误", "data": nil,
		})
		return
	}

	err = h.service.Update(c.Request.Context(), UpdateDepartmentInput{
		TenantID:     tenantID,
		DepartmentID: departmentID,
		ParentID:     req.ParentID,
		Name:         req.Name,
		Description:  req.Description,
		Sort:         req.Sort,
		Status:       req.Status,
	})
	if err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0, "message": "部门修改成功", "data": nil,
	})
}

func (h *Handler) Delete(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	departmentID, err := parseID(c.Param("id"), "部门ID")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": err.Error(), "data": nil,
		})
		return
	}

	if err := h.service.Delete(c.Request.Context(), tenantID, departmentID); err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0, "message": "部门删除成功", "data": nil,
	})
}

func (h *Handler) ListMembers(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	departmentID, err := parseID(c.Param("id"), "部门ID")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": err.Error(), "data": nil,
		})
		return
	}

	result, err := h.service.ListMembers(c.Request.Context(), tenantID, departmentID)
	if err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0, "message": "ok", "data": result,
	})
}

func (h *Handler) AssignMember(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	departmentID, err := parseID(c.Param("id"), "部门ID")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": err.Error(), "data": nil,
		})
		return
	}

	var req struct {
		UserID uint64 `json:"user_id" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil || req.UserID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "user_id无效", "data": nil,
		})
		return
	}

	if err := h.service.AssignMember(
		c.Request.Context(), tenantID, departmentID, req.UserID,
	); err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0, "message": "部门成员分配成功", "data": nil,
	})
}

func (h *Handler) RemoveMember(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	departmentID, err := parseID(c.Param("id"), "部门ID")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": err.Error(), "data": nil,
		})
		return
	}

	userID, err := parseID(c.Param("user_id"), "用户ID")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": err.Error(), "data": nil,
		})
		return
	}

	if err := h.service.RemoveMember(
		c.Request.Context(), tenantID, departmentID, userID,
	); err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0, "message": "部门成员移除成功", "data": nil,
	})
}
