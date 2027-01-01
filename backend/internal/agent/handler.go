package agent

import (
	"errors"
	"net/http"
	"strconv"

	"agent-365/backend/internal/modelcenter"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// tenantOrAbort 从 JWT Middleware 注入的 Context 中获取租户 ID。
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

// userOrAbort 获取当前操作人 ID。
func (h *Handler) userOrAbort(c *gin.Context) (uint64, bool) {
	value, exists := c.Get("user_id")
	if !exists {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "用户身份信息缺失",
			"data":    nil,
		})
		return 0, false
	}

	userID, ok := value.(uint64)
	if !ok || userID == 0 {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
			"code":    401,
			"message": "用户身份信息无效",
			"data":    nil,
		})
		return 0, false
	}

	return userID, true
}

func parseAgentID(value string) (uint64, error) {
	id, err := strconv.ParseUint(value, 10, 64)
	if err != nil || id == 0 {
		return 0, ErrInvalidInput
	}
	return id, nil
}

func (h *Handler) respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound),
		errors.Is(err, modelcenter.ErrModelNotFound):
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": err.Error(),
			"data":    nil,
		})

	case errors.Is(err, ErrInvalidInput),
		errors.Is(err, ErrInvalidModel),
		errors.Is(err, ErrInvalidKnowledgeBase),
		errors.Is(err, ErrInvalidMCPTool),
		errors.Is(err, ErrInvalidContextConfig),
		errors.Is(err, modelcenter.ErrInvalidInput):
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

// POST /api/v1/tenant/agents
func (h *Handler) Create(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	userID, ok := h.userOrAbort(c)
	if !ok {
		return
	}

	var req struct {
		Name           string  `json:"name" binding:"required"`
		Description    string  `json:"description"`
		Avatar         string  `json:"avatar"`
		ModelID        uint64  `json:"model_id" binding:"required"`
		SystemPrompt   string  `json:"system_prompt"`
		Temperature    float64 `json:"temperature"`
		MaxTokens      uint32  `json:"max_tokens"`
		MaxIterations  uint16  `json:"max_iterations"`
		TimeoutSeconds uint32  `json:"timeout_seconds"`
	}

	if err := c.ShouldBindJSON(&req); err != nil || req.ModelID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误",
			"data":    nil,
		})
		return
	}

	agent, draft, err := h.service.CreateAgent(
		c.Request.Context(),
		CreateAgentInput{
			TenantID:       tenantID,
			CreatedBy:      userID,
			Name:           req.Name,
			Description:    req.Description,
			Avatar:         req.Avatar,
			ModelID:        req.ModelID,
			SystemPrompt:   req.SystemPrompt,
			Temperature:    req.Temperature,
			MaxTokens:      req.MaxTokens,
			MaxIterations:  req.MaxIterations,
			TimeoutSeconds: req.TimeoutSeconds,
		},
	)
	if err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"code":    0,
		"message": "Agent 创建成功",
		"data": gin.H{
			"agent": agent,
			"draft": draft,
		},
	})
}

// GET /api/v1/tenant/agents
func (h *Handler) List(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	var status *AgentStatus
	if value := c.Query("status"); value != "" {
		parsed, err := strconv.ParseUint(value, 10, 8)
		if err != nil {
			h.respondError(c, ErrInvalidInput)
			return
		}

		s := AgentStatus(parsed)
		status = &s
	}

	result, err := h.service.ListAgents(
		c.Request.Context(),
		AgentListFilter{
			TenantID: tenantID,
			Keyword:  c.Query("keyword"),
			Status:   status,
			Page:     page,
			PageSize: pageSize,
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

// GET /api/v1/tenant/agents/:id
func (h *Handler) Get(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	agentID, err := parseAgentID(c.Param("id"))
	if err != nil {
		h.respondError(c, err)
		return
	}

	result, err := h.service.GetAgent(
		c.Request.Context(),
		tenantID,
		agentID,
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

// PUT /api/v1/tenant/agents/:id
func (h *Handler) Update(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	userID, ok := h.userOrAbort(c)
	if !ok {
		return
	}

	agentID, err := parseAgentID(c.Param("id"))
	if err != nil {
		h.respondError(c, err)
		return
	}

	var req struct {
		Name        *string      `json:"name"`
		Description *string      `json:"description"`
		Avatar      *string      `json:"avatar"`
		Status      *AgentStatus `json:"status"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误",
			"data":    nil,
		})
		return
	}

	err = h.service.UpdateAgent(
		c.Request.Context(),
		UpdateAgentInput{
			TenantID:    tenantID,
			ID:          agentID,
			UpdatedBy:   userID,
			Name:        req.Name,
			Description: req.Description,
			Avatar:      req.Avatar,
			Status:      req.Status,
		},
	)
	if err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "Agent 修改成功",
		"data":    nil,
	})
}

// DELETE /api/v1/tenant/agents/:id
func (h *Handler) Delete(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	agentID, err := parseAgentID(c.Param("id"))
	if err != nil {
		h.respondError(c, err)
		return
	}

	if err := h.service.DeleteAgent(
		c.Request.Context(),
		tenantID,
		agentID,
	); err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "Agent 删除成功",
		"data":    nil,
	})
}

// GET /api/v1/tenant/agents/:id/draft/config
// 获取 Agent 当前草稿配置。
func (h *Handler) GetDraftConfig(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	agentID, err := parseAgentID(c.Param("id"))
	if err != nil {
		h.respondError(c, err)
		return
	}

	result, err := h.service.GetDraftConfig(
		c.Request.Context(),
		tenantID,
		agentID,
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

// PUT /api/v1/tenant/agents/:id/draft/config
// 更新 Agent 当前草稿配置。
func (h *Handler) UpdateDraftConfig(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	agentID, err := parseAgentID(c.Param("id"))
	if err != nil {
		h.respondError(c, err)
		return
	}

	var req struct {
		ModelID        uint64  `json:"model_id" binding:"required"`
		SystemPrompt   string  `json:"system_prompt" binding:"required"`
		Temperature    float64 `json:"temperature"`
		MaxTokens      uint32  `json:"max_tokens" binding:"required"`
		MaxIterations  uint16  `json:"max_iterations" binding:"required"`
		TimeoutSeconds uint32  `json:"timeout_seconds" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误",
			"data":    nil,
		})
		return
	}

	result, err := h.service.UpdateDraftConfig(
		c.Request.Context(),
		UpdateAgentDraftConfigInput{
			TenantID:       tenantID,
			AgentID:        agentID,
			ModelID:        req.ModelID,
			SystemPrompt:   req.SystemPrompt,
			Temperature:    req.Temperature,
			MaxTokens:      req.MaxTokens,
			MaxIterations:  req.MaxIterations,
			TimeoutSeconds: req.TimeoutSeconds,
		},
	)
	if err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "Agent 草稿配置更新成功",
		"data":    result,
	})
}

// GET /api/v1/tenant/agents/:id/draft/knowledge-bases
// 获取 Agent 当前草稿版本绑定的知识库。
func (h *Handler) GetDraftKnowledgeBindings(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	agentID, err := parseAgentID(c.Param("id"))
	if err != nil {
		h.respondError(c, err)
		return
	}

	result, err := h.service.GetDraftKnowledgeBindings(
		c.Request.Context(),
		tenantID,
		agentID,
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

// PUT /api/v1/tenant/agents/:id/draft/knowledge-bases
// 整体替换 Agent 当前草稿版本绑定的知识库。
func (h *Handler) ReplaceDraftKnowledgeBindings(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	agentID, err := parseAgentID(c.Param("id"))
	if err != nil {
		h.respondError(c, err)
		return
	}

	var req struct {
		KnowledgeBaseIDs *[]uint64 `json:"knowledge_base_ids"`
	}

	if err := c.ShouldBindJSON(&req); err != nil ||
		req.KnowledgeBaseIDs == nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误，knowledge_base_ids 必须是数组",
			"data":    nil,
		})
		return
	}

	result, err := h.service.ReplaceDraftKnowledgeBindings(
		c.Request.Context(),
		tenantID,
		agentID,
		*req.KnowledgeBaseIDs,
	)
	if err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "Agent 草稿知识库绑定更新成功",
		"data":    result,
	})
}

// GET /api/v1/tenant/agents/:id/draft/tools
// 获取 Agent 当前草稿版本绑定的 MCP 工具。
func (h *Handler) GetDraftToolBindings(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	agentID, err := parseAgentID(c.Param("id"))
	if err != nil {
		h.respondError(c, err)
		return
	}

	result, err := h.service.GetDraftToolBindings(
		c.Request.Context(),
		tenantID,
		agentID,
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

// GET /api/v1/tenant/agents/:id/draft/capabilities
// 获取 Agent 当前草稿版本的完整能力配置。
func (h *Handler) GetDraftCapabilities(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	agentID, err := parseAgentID(c.Param("id"))
	if err != nil {
		h.respondError(c, err)
		return
	}

	result, err := h.service.GetDraftCapabilities(
		c.Request.Context(),
		tenantID,
		agentID,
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

// PUT /api/v1/tenant/agents/:id/draft/tools
// 整体替换 Agent 当前草稿版本绑定的 MCP 工具。
func (h *Handler) ReplaceDraftToolBindings(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	agentID, err := parseAgentID(c.Param("id"))
	if err != nil {
		h.respondError(c, err)
		return
	}

	var req struct {
		Bindings *[]AgentDraftToolBindingInput `json:"bindings"`
	}

	// 必须提供 bindings 字段。
	// 空数组表示清空，null 或缺失均不允许。
	if err := c.ShouldBindJSON(&req); err != nil ||
		req.Bindings == nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误，bindings 必须是数组",
			"data":    nil,
		})
		return
	}

	result, err := h.service.ReplaceDraftToolBindings(
		c.Request.Context(),
		tenantID,
		agentID,
		*req.Bindings,
	)
	if err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "Agent 草稿 MCP 工具绑定更新成功",
		"data":    result,
	})
}

// GET /api/v1/tenant/agents/:id/draft/prompt
// 获取 Agent 当前 Draft 的 Prompt 配置。
func (h *Handler) GetDraftPrompt(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	agentID, err := parseAgentID(c.Param("id"))
	if err != nil {
		h.respondError(c, err)
		return
	}

	result, err := h.service.GetDraftPrompt(
		c.Request.Context(),
		tenantID,
		agentID,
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

// PUT /api/v1/tenant/agents/:id/draft/prompt
// 整体更新 Agent 当前 Draft 的 Prompt 配置。
func (h *Handler) UpdateDraftPrompt(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	agentID, err := parseAgentID(c.Param("id"))
	if err != nil {
		h.respondError(c, err)
		return
	}

	var req struct {
		Template  *string                `json:"template"`
		Variables *[]AgentPromptVariable `json:"variables"`
	}

	// template 和 variables 必须提供。
	// variables 允许传空数组，用于清空变量定义。
	// 不允许缺失或传 null。
	if err := c.ShouldBindJSON(&req); err != nil ||
		req.Template == nil ||
		req.Variables == nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误，template 和 variables 均必须提供",
			"data":    nil,
		})
		return
	}

	result, err := h.service.UpdateDraftPrompt(
		c.Request.Context(),
		UpdateAgentDraftPromptInput{
			TenantID:  tenantID,
			AgentID:   agentID,
			Template:  *req.Template,
			Variables: *req.Variables,
		},
	)
	if err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "Agent Prompt 配置更新成功",
		"data":    result,
	})
}

// GET /api/v1/tenant/agents/:id/draft/context
// 获取 Agent 当前 Draft 的上下文配置。
func (h *Handler) GetDraftContext(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	agentID, err := parseAgentID(c.Param("id"))
	if err != nil {
		h.respondError(c, err)
		return
	}

	result, err := h.service.GetDraftContext(
		c.Request.Context(),
		tenantID,
		agentID,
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

// PUT /api/v1/tenant/agents/:id/draft/context
// 整体更新 Agent 当前 Draft 的上下文配置。
func (h *Handler) UpdateDraftContext(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	agentID, err := parseAgentID(c.Param("id"))
	if err != nil {
		h.respondError(c, err)
		return
	}

	var req struct {
		Context *AgentContextConfig `json:"context"`
	}

	// context 必须提供，不能缺失或为 null。
	if err := c.ShouldBindJSON(&req); err != nil ||
		req.Context == nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "请求参数错误，context 必须提供有效配置",
			"data":    nil,
		})
		return
	}

	result, err := h.service.UpdateDraftContext(
		c.Request.Context(),
		UpdateAgentDraftContextInput{
			TenantID: tenantID,
			AgentID:  agentID,
			Config:   *req.Context,
		},
	)
	if err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "Agent 上下文配置更新成功",
		"data":    result,
	})
}
