package modelcenter

import (
	"encoding/json"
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

func (h *Handler) identity(c *gin.Context) (uint64, uint64, bool) {
	tenantValue, tenantOK := c.Get("tenant_id")
	userValue, userOK := c.Get("user_id")

	tenantID, tenantTypeOK := tenantValue.(uint64)
	userID, userTypeOK := userValue.(uint64)

	if !tenantOK || !userOK ||
		!tenantTypeOK || !userTypeOK ||
		tenantID == 0 || userID == 0 {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
			"code": 401, "message": "登录身份信息无效", "data": nil,
		})
		return 0, 0, false
	}

	return tenantID, userID, true
}

func parseModelID(raw string) (uint64, error) {
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || id == 0 {
		return 0, errors.New("ID无效")
	}
	return id, nil
}

func (h *Handler) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrProviderNotFound),
		errors.Is(err, ErrModelNotFound),
		errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{
			"code": 404, "message": err.Error(), "data": nil,
		})

	case errors.Is(err, ErrProviderExists),
		errors.Is(err, ErrModelExists),
		errors.Is(err, ErrProviderHasModels):
		c.JSON(http.StatusConflict, gin.H{
			"code": 409, "message": err.Error(), "data": nil,
		})

	case errors.Is(err, ErrInvalidInput),
		errors.Is(err, ErrInvalidProvider),
		errors.Is(err, ErrInvalidModelType):
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": err.Error(), "data": nil,
		})

	default:
		c.JSON(http.StatusInternalServerError, gin.H{
			"code": 500, "message": "服务器内部错误", "data": nil,
		})
	}
}

// ---------------- Provider ----------------

func (h *Handler) CreateProvider(c *gin.Context) {
	tenantID, userID, ok := h.identity(c)
	if !ok {
		return
	}

	var req struct {
		Name         string `json:"name" binding:"required"`
		ProviderCode string `json:"provider_code" binding:"required"`
		BaseURL      string `json:"base_url" binding:"required"`
		APIKey       string `json:"api_key" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "请求参数错误", "data": nil,
		})
		return
	}

	result, err := h.service.CreateProvider(c.Request.Context(), CreateProviderInput{
		TenantID:     tenantID,
		CreatedBy:    userID,
		Name:         req.Name,
		ProviderCode: req.ProviderCode,
		BaseURL:      req.BaseURL,
		APIKey:       req.APIKey,
	})
	if err != nil {
		h.fail(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"code": 0, "message": "供应商创建成功", "data": result,
	})
}

func (h *Handler) ListProviders(c *gin.Context) {
	tenantID, _, ok := h.identity(c)
	if !ok {
		return
	}

	result, err := h.service.ListProviders(c.Request.Context(), tenantID)
	if err != nil {
		h.fail(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0, "message": "ok", "data": result,
	})
}

func (h *Handler) GetProvider(c *gin.Context) {
	tenantID, _, ok := h.identity(c)
	if !ok {
		return
	}

	id, err := parseModelID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": err.Error(), "data": nil,
		})
		return
	}

	result, err := h.service.GetProvider(c.Request.Context(), tenantID, id)
	if err != nil {
		h.fail(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0, "message": "ok", "data": result,
	})
}

func (h *Handler) UpdateProvider(c *gin.Context) {
	tenantID, _, ok := h.identity(c)
	if !ok {
		return
	}

	id, err := parseModelID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": err.Error(), "data": nil,
		})
		return
	}

	var req struct {
		Name    *string `json:"name"`
		BaseURL *string `json:"base_url"`
		APIKey  *string `json:"api_key"`
		Status  *int8   `json:"status"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "请求参数错误", "data": nil,
		})
		return
	}

	err = h.service.UpdateProvider(c.Request.Context(), UpdateProviderInput{
		TenantID: tenantID,
		ID:       id,
		Name:     req.Name,
		BaseURL:  req.BaseURL,
		APIKey:   req.APIKey,
		Status:   req.Status,
	})
	if err != nil {
		h.fail(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0, "message": "供应商修改成功", "data": nil,
	})
}

func (h *Handler) DeleteProvider(c *gin.Context) {
	tenantID, _, ok := h.identity(c)
	if !ok {
		return
	}

	id, err := parseModelID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": err.Error(), "data": nil,
		})
		return
	}

	if err := h.service.DeleteProvider(c.Request.Context(), tenantID, id); err != nil {
		h.fail(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0, "message": "供应商删除成功", "data": nil,
	})
}

// ---------------- Model ----------------

func (h *Handler) CreateModel(c *gin.Context) {
	tenantID, _, ok := h.identity(c)
	if !ok {
		return
	}

	var req struct {
		ProviderID      uint64          `json:"provider_id" binding:"required"`
		ModelCode       string          `json:"model_code" binding:"required"`
		ModelName       string          `json:"model_name" binding:"required"`
		ModelType       string          `json:"model_type" binding:"required"`
		ContextWindow   uint32          `json:"context_window"`
		MaxOutputTokens uint32          `json:"max_output_tokens"`
		SupportsStream  bool            `json:"supports_stream"`
		Parameters      json.RawMessage `json:"parameters"`
		IsDefault       bool            `json:"is_default"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "请求参数错误", "data": nil,
		})
		return
	}

	result, err := h.service.CreateModel(c.Request.Context(), CreateModelInput{
		TenantID:        tenantID,
		ProviderID:      req.ProviderID,
		ModelCode:       req.ModelCode,
		ModelName:       req.ModelName,
		ModelType:       req.ModelType,
		ContextWindow:   req.ContextWindow,
		MaxOutputTokens: req.MaxOutputTokens,
		SupportsStream:  req.SupportsStream,
		Parameters:      []byte(req.Parameters),
		IsDefault:       req.IsDefault,
	})
	if err != nil {
		h.fail(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"code": 0, "message": "模型创建成功", "data": result,
	})
}

func (h *Handler) ListModels(c *gin.Context) {
	tenantID, _, ok := h.identity(c)
	if !ok {
		return
	}

	result, err := h.service.ListModels(
		c.Request.Context(),
		tenantID,
		c.Query("model_type"),
	)
	if err != nil {
		h.fail(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0, "message": "ok", "data": result,
	})
}

func (h *Handler) GetModel(c *gin.Context) {
	tenantID, _, ok := h.identity(c)
	if !ok {
		return
	}

	id, err := parseModelID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": err.Error(), "data": nil,
		})
		return
	}

	result, err := h.service.GetModel(c.Request.Context(), tenantID, id)
	if err != nil {
		h.fail(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0, "message": "ok", "data": result,
	})
}

func (h *Handler) GetDefaultModel(c *gin.Context) {
	tenantID, _, ok := h.identity(c)
	if !ok {
		return
	}

	modelType := c.Query("model_type")
	if modelType == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "model_type不能为空", "data": nil,
		})
		return
	}

	result, err := h.service.GetDefaultModel(
		c.Request.Context(), tenantID, modelType,
	)
	if err != nil {
		h.fail(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0, "message": "ok", "data": result,
	})
}

func (h *Handler) UpdateModel(c *gin.Context) {
	tenantID, _, ok := h.identity(c)
	if !ok {
		return
	}

	id, err := parseModelID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": err.Error(), "data": nil,
		})
		return
	}

	var req struct {
		ProviderID      *uint64          `json:"provider_id"`
		ModelName       *string          `json:"model_name"`
		ModelType       *string          `json:"model_type"`
		ContextWindow   *uint32          `json:"context_window"`
		MaxOutputTokens *uint32          `json:"max_output_tokens"`
		SupportsStream  *bool            `json:"supports_stream"`
		Parameters      *json.RawMessage `json:"parameters"`
		IsDefault       *bool            `json:"is_default"`
		Status          *int8            `json:"status"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": "请求参数错误", "data": nil,
		})
		return
	}

	var parameters *[]byte
	if req.Parameters != nil {
		value := []byte(*req.Parameters)
		parameters = &value
	}

	err = h.service.UpdateModel(c.Request.Context(), UpdateModelInput{
		TenantID:        tenantID,
		ID:              id,
		ProviderID:      req.ProviderID,
		ModelName:       req.ModelName,
		ModelType:       req.ModelType,
		ContextWindow:   req.ContextWindow,
		MaxOutputTokens: req.MaxOutputTokens,
		SupportsStream:  req.SupportsStream,
		Parameters:      parameters,
		IsDefault:       req.IsDefault,
		Status:          req.Status,
	})
	if err != nil {
		h.fail(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0, "message": "模型修改成功", "data": nil,
	})
}

func (h *Handler) DeleteModel(c *gin.Context) {
	tenantID, _, ok := h.identity(c)
	if !ok {
		return
	}

	id, err := parseModelID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code": 400, "message": err.Error(), "data": nil,
		})
		return
	}

	if err := h.service.DeleteModel(c.Request.Context(), tenantID, id); err != nil {
		h.fail(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 0, "message": "模型删除成功", "data": nil,
	})
}
