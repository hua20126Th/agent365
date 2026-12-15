package user

import (
	"errors"
	"fmt"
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

// 从 JWT Middleware 中获取租户 ID
func tenantIDFromContext(c *gin.Context) (uint64, bool) {
	value, exists := c.Get("tenant_id")
	if !exists {
		return 0, false
	}

	id, ok := value.(uint64)
	return id, ok && id > 0
}

// 解析用户 ID
func userIDFromPath(c *gin.Context) (uint64, error) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		return 0, errors.New("用户ID无效")
	}
	return id, nil
}

func (h *Handler) tenantOrAbort(c *gin.Context) (uint64, bool) {
	id, ok := tenantIDFromContext(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "租户身份信息缺失",
		})
		return 0, false
	}
	return id, true
}

func (h *Handler) respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "企业成员不存在",
		})

	case errors.Is(err, ErrLastOwner):
		c.JSON(http.StatusConflict, gin.H{
			"code":    409,
			"message": err.Error(),
		})

	case errors.Is(err, ErrInvalidStatus),
		errors.Is(err, ErrInvalidUserID):
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": err.Error(),
		})

	default:
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "服务器内部错误",
		})
	}
}

// GET /api/v1/tenant/users
func (h *Handler) ListMembers(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "10"))
	keyword := c.Query("keyword")

	result, err := h.service.ListMembers(
		c.Request.Context(),
		tenantID,
		page,
		pageSize,
		keyword,
	)
	if err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "ok",
		"data":    result,
	})
}

// GET /api/v1/tenant/users/:id
func (h *Handler) GetMember(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	userID, err := userIDFromPath(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": err.Error(),
		})
		return
	}

	fmt.Println(tenantID)
	fmt.Println(userID)

	result, err := h.service.GetMember(
		c.Request.Context(),
		tenantID,
		userID,
	)
	if err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "ok",
		"data":    result,
	})
}

// PUT /api/v1/tenant/users/:id/status
func (h *Handler) UpdateMemberStatus(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	userID, err := userIDFromPath(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": err.Error(),
		})
		return
	}

	var req struct {
		Status *uint8 `json:"status" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil || req.Status == nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "status必须为0或1",
		})
		return
	}

	err = h.service.UpdateMemberStatus(
		c.Request.Context(),
		tenantID,
		userID,
		*req.Status,
	)
	if err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "成员状态修改成功",
		"data": gin.H{
			"user_id": userID,
			"status":  *req.Status,
		},
	})
}

// DELETE /api/v1/tenant/users/:id
func (h *Handler) RemoveMember(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	userID, err := userIDFromPath(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": err.Error(),
		})
		return
	}

	if err := h.service.RemoveMember(
		c.Request.Context(),
		tenantID,
		userID,
	); err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "企业成员移除成功",
		"data": gin.H{
			"user_id": userID,
		},
	})
}
