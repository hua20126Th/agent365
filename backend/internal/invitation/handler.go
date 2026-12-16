package invitation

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

func invitationTenantID(c *gin.Context) (uint64, bool) {
	value, exists := c.Get("tenant_id")
	if !exists {
		return 0, false
	}
	id, ok := value.(uint64)
	return id, ok && id > 0
}

func invitationUserID(c *gin.Context) (uint64, bool) {
	value, exists := c.Get("user_id")
	if !exists {
		return 0, false
	}
	id, ok := value.(uint64)
	return id, ok && id > 0
}

func (h *Handler) tenantOrAbort(c *gin.Context) (uint64, bool) {
	id, ok := invitationTenantID(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "租户身份信息缺失",
			"data":    nil,
		})
		return 0, false
	}
	return id, true
}

func (h *Handler) userOrAbort(c *gin.Context) (uint64, bool) {
	id, ok := invitationUserID(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "用户身份信息缺失",
			"data":    nil,
		})
		return 0, false
	}
	return id, true
}

func (h *Handler) respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound),
		errors.Is(err, ErrInvitationNotFound):
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "邀请记录不存在",
			"data":    nil,
		})

	case errors.Is(err, ErrInvitationExists),
		errors.Is(err, ErrInvitationAccepted),
		errors.Is(err, ErrInvitationCanceled),
		errors.Is(err, ErrAlreadyMember):
		c.JSON(http.StatusConflict, gin.H{
			"code":    409,
			"message": err.Error(),
			"data":    nil,
		})

	case errors.Is(err, ErrInvitationExpired):
		c.JSON(http.StatusGone, gin.H{
			"code":    410,
			"message": err.Error(),
			"data":    nil,
		})

	case errors.Is(err, ErrEmailMismatch):
		c.JSON(http.StatusForbidden, gin.H{
			"code":    403,
			"message": err.Error(),
			"data":    nil,
		})

	case errors.Is(err, ErrInvalidInput),
		errors.Is(err, ErrInvalidRoles),
		errors.Is(err, ErrInvitationInvalid):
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

// POST /api/v1/tenant/invitations
func (h *Handler) Create(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	inviterID, ok := h.userOrAbort(c)
	if !ok {
		return
	}

	var req struct {
		Email   string   `json:"email" binding:"required,email,max=191"`
		RoleIDs []uint64 `json:"role_ids" binding:"required,min=1"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "邮箱或角色参数不正确",
			"data":    nil,
		})
		return
	}

	result, err := h.service.Create(
		c.Request.Context(),
		CreateInvitationInput{
			TenantID:  tenantID,
			InviterID: inviterID,
			Email:     req.Email,
			RoleIDs:   req.RoleIDs,
		},
	)
	if err != nil {
		h.respondError(c, err)
		return
	}

	// Token 仅在创建成功时返回一次，数据库不保存明文。
	c.JSON(http.StatusCreated, gin.H{
		"code":    0,
		"message": "邀请创建成功",
		"data": gin.H{
			"id":         result.Invitation.ID,
			"email":      result.Invitation.Email,
			"status":     result.Invitation.Status,
			"expires_at": result.Invitation.ExpiresAt,
			"role_ids":   req.RoleIDs,
			"token":      result.Token,
		},
	})
}

// GET /api/v1/tenant/invitations
func (h *Handler) List(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	page, err := parseOptionalInt(c, "page", 1)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "page 参数必须是正整数", "data": nil,
		})
		return
	}

	pageSize, err := parseOptionalInt(c, "page_size", 10)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "page_size 参数必须是正整数", "data": nil,
		})
		return
	}

	var status *uint8
	if raw := c.Query("status"); raw != "" {
		value, parseErr := strconv.ParseUint(raw, 10, 8)
		if parseErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"code": 400, "message": "status 参数无效", "data": nil,
			})
			return
		}
		v := uint8(value)
		status = &v
	}

	result, err := h.service.List(
		c.Request.Context(),
		ListInvitationsParams{
			TenantID: tenantID,
			Page:     page,
			PageSize: pageSize,
			Keyword:  c.Query("keyword"),
			Status:   status,
		},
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

// GET /api/v1/tenant/invitations/:id
func (h *Handler) Get(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	invitationID, err := parseInvitationID(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "邀请 ID 无效", "data": nil,
		})
		return
	}

	result, err := h.service.Get(
		c.Request.Context(),
		tenantID,
		invitationID,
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

// DELETE /api/v1/tenant/invitations/:id
func (h *Handler) Cancel(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	invitationID, err := parseInvitationID(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "邀请 ID 无效", "data": nil,
		})
		return
	}

	if err := h.service.Cancel(
		c.Request.Context(),
		tenantID,
		invitationID,
	); err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "邀请已取消",
		"data": gin.H{
			"id":     invitationID,
			"status": StatusCanceled,
		},
	})
}

// POST /api/v1/invitations/accept
func (h *Handler) Accept(c *gin.Context) {
	userID, ok := h.userOrAbort(c)
	if !ok {
		return
	}

	var req struct {
		Token string `json:"token" binding:"required,min=20,max=512"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "邀请 Token 无效", "data": nil,
		})
		return
	}

	if err := h.service.Accept(
		c.Request.Context(),
		req.Token,
		userID,
	); err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "已成功加入企业",
		"data": gin.H{
			"user_id": userID,
		},
	})
}

func parseInvitationID(c *gin.Context) (uint64, error) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		return 0, errors.New("invalid invitation id")
	}
	return id, nil
}

func parseOptionalInt(c *gin.Context, key string, defaultValue int) (int, error) {
	raw := c.Query(key)
	if raw == "" {
		return defaultValue, nil
	}

	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 {
		return 0, errors.New("invalid integer")
	}
	return value, nil
}
