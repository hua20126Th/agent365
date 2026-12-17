package knowledge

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

type APIResponse struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data"`
}

func success(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, APIResponse{
		Code:    0,
		Message: "success",
		Data:    data,
	})
}

func fail(c *gin.Context, status int, message string) {
	c.JSON(status, APIResponse{
		Code:    status,
		Message: message,
		Data:    nil,
	})
}

func contextUint64(c *gin.Context, key string) (uint64, bool) {
	value, exists := c.Get(key)
	if !exists {
		return 0, false
	}

	switch v := value.(type) {
	case uint64:
		return v, v > 0
	case uint:
		return uint64(v), v > 0
	case int:
		if v > 0 {
			return uint64(v), true
		}
	case int64:
		if v > 0 {
			return uint64(v), true
		}
	case string:
		n, err := strconv.ParseUint(v, 10, 64)
		return n, err == nil && n > 0
	}

	return 0, false
}

func (h *Handler) identity(
	c *gin.Context,
) (uint64, uint64, bool) {
	tenantID, ok1 := contextUint64(c, "tenant_id")
	userID, ok2 := contextUint64(c, "user_id")

	return tenantID, userID, ok1 && ok2
}

func (h *Handler) Create(c *gin.Context) {
	tenantID, userID, ok := h.identity(c)
	if !ok {
		fail(c, http.StatusUnauthorized, "身份信息无效")
		return
	}

	var req CreateKnowledgeBaseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数不正确")
		return
	}

	item, err := h.service.Create(
		c.Request.Context(),
		tenantID,
		userID,
		req,
	)
	if err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			fail(c, http.StatusConflict, "知识库集合名称已存在")
			return
		}
		fail(c, http.StatusBadRequest, err.Error())
		return
	}

	success(c, item)
}

func (h *Handler) List(c *gin.Context) {
	tenantID, _, ok := h.identity(c)
	if !ok {
		fail(c, http.StatusUnauthorized, "身份信息无效")
		return
	}

	var req KnowledgeBaseListRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		fail(c, http.StatusBadRequest, "查询参数不正确")
		return
	}

	result, err := h.service.List(
		c.Request.Context(),
		tenantID,
		req,
	)
	if err != nil {
		fail(c, http.StatusInternalServerError, "查询知识库失败")
		return
	}

	success(c, result)
}

func (h *Handler) Get(c *gin.Context) {
	tenantID, _, ok := h.identity(c)
	if !ok {
		fail(c, http.StatusUnauthorized, "身份信息无效")
		return
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		fail(c, http.StatusBadRequest, "知识库 ID 不正确")
		return
	}

	item, err := h.service.Get(
		c.Request.Context(),
		tenantID,
		id,
	)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		fail(c, http.StatusNotFound, "知识库不存在")
		return
	}

	if err != nil {
		fail(c, http.StatusInternalServerError, "查询知识库失败")
		return
	}

	success(c, item)
}

func (h *Handler) Update(c *gin.Context) {
	tenantID, _, ok := h.identity(c)
	if !ok {
		fail(c, http.StatusUnauthorized, "身份信息无效")
		return
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		fail(c, http.StatusBadRequest, "知识库 ID 不正确")
		return
	}

	var req UpdateKnowledgeBaseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "请求参数不正确")
		return
	}

	err = h.service.Update(
		c.Request.Context(),
		tenantID,
		id,
		req,
	)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		fail(c, http.StatusNotFound, "知识库不存在")
		return
	}

	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}

	success(c, gin.H{"id": id})
}

func (h *Handler) UpdateStatus(c *gin.Context) {
	tenantID, _, ok := h.identity(c)
	if !ok {
		fail(c, http.StatusUnauthorized, "身份信息无效")
		return
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		fail(c, http.StatusBadRequest, "知识库 ID 不正确")
		return
	}

	var req UpdateKnowledgeBaseStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		fail(c, http.StatusBadRequest, "状态参数不正确")
		return
	}

	err = h.service.UpdateStatus(
		c.Request.Context(),
		tenantID,
		id,
		req.Status,
	)

	if errors.Is(err, gorm.ErrRecordNotFound) {
		fail(c, http.StatusNotFound, "知识库不存在")
		return
	}

	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}

	success(c, gin.H{
		"id":     id,
		"status": req.Status,
	})
}

func (h *Handler) Delete(c *gin.Context) {
	tenantID, _, ok := h.identity(c)
	if !ok {
		fail(c, http.StatusUnauthorized, "身份信息无效")
		return
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		fail(c, http.StatusBadRequest, "知识库 ID 不正确")
		return
	}

	err = h.service.Delete(
		c.Request.Context(),
		tenantID,
		id,
	)

	if errors.Is(err, gorm.ErrRecordNotFound) {
		fail(c, http.StatusNotFound, "知识库不存在")
		return
	}

	if err != nil {
		fail(c, http.StatusInternalServerError, "删除知识库失败")
		return
	}

	success(c, gin.H{"id": id})
}
