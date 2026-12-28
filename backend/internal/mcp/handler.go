package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Handler 负责 MCP HTTP 请求处理。
// 所有业务逻辑交给 Service，不直接访问数据库。
type Handler struct {
	service          *Service
	executor         *Executor
	executionLogRepo *Repository
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// SetExecutor 注入 MCP Tool 执行器。
func (h *Handler) SetExecutor(executor *Executor) {
	h.executor = executor
}

// SetExecutionLogRepository 注入 MCP 执行审计日志 Repository。
func (h *Handler) SetExecutionLogRepository(repo *Repository) {
	h.executionLogRepo = repo
}

// -------------------------
// 身份与参数解析
// -------------------------

func mcpTenantID(c *gin.Context) (uint64, bool) {
	value, exists := c.Get("tenant_id")
	if !exists {
		return 0, false
	}

	id, ok := value.(uint64)
	return id, ok && id > 0
}

func mcpUserID(c *gin.Context) (uint64, bool) {
	value, exists := c.Get("user_id")
	if !exists {
		return 0, false
	}

	id, ok := value.(uint64)
	return id, ok && id > 0
}

func parseMCPPathID(value string) (uint64, error) {
	id, err := strconv.ParseUint(value, 10, 64)
	if err != nil || id == 0 {
		return 0, ErrInvalidInput
	}
	return id, nil
}

func parseMCPPagination(c *gin.Context) (int, int, error) {
	offset := 0
	limit := 20

	if value := c.Query("offset"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 0 {
			return 0, 0, ErrInvalidInput
		}
		offset = parsed
	}

	if value := c.Query("limit"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > 100 {
			return 0, 0, ErrInvalidInput
		}
		limit = parsed
	}

	return offset, limit, nil
}

// -------------------------
// 统一响应
// -------------------------

func mcpSuccess(c *gin.Context, message string, data interface{}) {
	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": message,
		"data":    data,
	})
}

func mcpCreated(c *gin.Context, message string, data interface{}) {
	c.JSON(http.StatusCreated, gin.H{
		"code":    0,
		"message": message,
		"data":    data,
	})
}

func mcpError(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{
		"code":    status,
		"message": message,
		"data":    nil,
	})
}

func (h *Handler) tenantOrAbort(c *gin.Context) (uint64, bool) {
	tenantID, ok := mcpTenantID(c)
	if !ok {
		mcpError(c, http.StatusUnauthorized, "租户身份信息缺失")
		c.Abort()
		return 0, false
	}
	return tenantID, true
}

func (h *Handler) userOrAbort(c *gin.Context) (uint64, bool) {
	userID, ok := mcpUserID(c)
	if !ok {
		mcpError(c, http.StatusUnauthorized, "用户身份信息缺失")
		c.Abort()
		return 0, false
	}
	return userID, true
}

// fail 统一处理 MCP 业务错误。
// 不直接向客户端暴露数据库错误、内部网络信息或加密凭证。
func (h *Handler) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput),
		errors.Is(err, ErrInvalidTransport),
		errors.Is(err, ErrInvalidAuthType),
		errors.Is(err, ErrInvalidCredential),
		errors.Is(err, ErrInvalidToolSchema):
		mcpError(c, http.StatusBadRequest, err.Error())

	case errors.Is(err, ErrServerExists),
		errors.Is(err, ErrToolExists):
		mcpError(c, http.StatusConflict, err.Error())

	case errors.Is(err, ErrServerNotFound),
		errors.Is(err, ErrToolNotFound),
		errors.Is(err, gorm.ErrRecordNotFound):
		mcpError(c, http.StatusNotFound, "MCP 资源不存在")

	case errors.Is(err, ErrServerNotConnected),
		errors.Is(err, ErrServerDisabled),
		errors.Is(err, ErrToolDisabled):
		mcpError(c, http.StatusConflict, err.Error())
	case errors.Is(err, ErrInvalidToolArguments):
		mcpError(c, http.StatusBadRequest, "MCP Tool 参数无效")

	case errors.Is(err, ErrToolResultTooLarge):
		mcpError(c, http.StatusRequestEntityTooLarge, "MCP Tool 执行结果超过大小限制")
	case errors.Is(err, ErrToolExecutionTimeout):
		mcpError(c, http.StatusGatewayTimeout, "MCP Tool 执行超时")
	case errors.Is(err, ErrToolExecutionFailed):
		mcpError(c, http.StatusBadGateway, "MCP Tool 执行失败")
	default:
		mcpError(c, http.StatusInternalServerError, "MCP 服务处理失败")
	}
}

// -------------------------
// MCP Server
// -------------------------

// CreateServer
// POST /mcp/servers
func (h *Handler) CreateServer(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	userID, ok := h.userOrAbort(c)
	if !ok {
		return
	}

	var req CreateServerInput
	if err := c.ShouldBindJSON(&req); err != nil {
		mcpError(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}

	// 身份字段只能来自 JWT，不能来自客户端。
	req.TenantID = tenantID
	req.CreatedBy = userID

	result, err := h.service.CreateServer(
		c.Request.Context(),
		req,
	)
	if err != nil {
		h.fail(c, err)
		return
	}

	mcpCreated(c, "MCP Server 创建成功", result)
}

// ListServers
// GET /mcp/servers
func (h *Handler) ListServers(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	offset, limit, err := parseMCPPagination(c)
	if err != nil {
		h.fail(c, err)
		return
	}

	result, err := h.service.ListServers(
		c.Request.Context(),
		tenantID,
		offset,
		limit,
	)
	if err != nil {
		h.fail(c, err)
		return
	}

	mcpSuccess(c, "查询成功", gin.H{
		"items":  result,
		"offset": offset,
		"limit":  limit,
		"total":  len(result),
	})
}

// GetServer
// GET /mcp/servers/:id
func (h *Handler) GetServer(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	serverID, err := parseMCPPathID(c.Param("server_id"))
	if err != nil {
		h.fail(c, err)
		return
	}

	result, err := h.service.GetServer(
		c.Request.Context(),
		tenantID,
		serverID,
	)
	if err != nil {
		h.fail(c, err)
		return
	}

	mcpSuccess(c, "查询成功", result)
}

// UpdateServer
// PUT /mcp/servers/:id
func (h *Handler) UpdateServer(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	serverID, err := parseMCPPathID(c.Param("server_id"))
	if err != nil {
		h.fail(c, err)
		return
	}

	var req UpdateServerInput
	if err := c.ShouldBindJSON(&req); err != nil {
		mcpError(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}

	req.TenantID = tenantID
	req.ID = serverID

	result, err := h.service.UpdateServer(
		c.Request.Context(),
		req,
	)
	if err != nil {
		h.fail(c, err)
		return
	}

	mcpSuccess(c, "MCP Server 更新成功", result)
}

// DeleteServer
// DELETE /mcp/servers/:id
func (h *Handler) DeleteServer(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	serverID, err := parseMCPPathID(c.Param("server_id"))
	if err != nil {
		h.fail(c, err)
		return
	}

	if err := h.service.DeleteServer(
		c.Request.Context(),
		tenantID,
		serverID,
	); err != nil {
		h.fail(c, err)
		return
	}

	mcpSuccess(c, "MCP Server 删除成功", nil)
}

// -------------------------
// MCP Tool
// -------------------------

// CreateTool
// POST /mcp/servers/:server_id/tools
func (h *Handler) CreateTool(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	serverID, err := parseMCPPathID(c.Param("server_id"))
	if err != nil {
		h.fail(c, err)
		return
	}

	var req CreateToolInput
	if err := c.ShouldBindJSON(&req); err != nil {
		mcpError(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}

	req.TenantID = tenantID
	req.ServerID = serverID

	result, err := h.service.CreateTool(
		c.Request.Context(),
		req,
	)
	if err != nil {
		h.fail(c, err)
		return
	}

	mcpCreated(c, "MCP Tool 创建成功", result)
}

// ListTools
// GET /mcp/servers/:server_id/tools
func (h *Handler) ListTools(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	serverID, err := parseMCPPathID(c.Param("server_id"))
	if err != nil {
		h.fail(c, err)
		return
	}

	offset, limit, err := parseMCPPagination(c)
	if err != nil {
		h.fail(c, err)
		return
	}

	result, err := h.service.ListTools(
		c.Request.Context(),
		tenantID,
		serverID,
		offset,
		limit,
	)
	if err != nil {
		h.fail(c, err)
		return
	}

	mcpSuccess(c, "查询成功", gin.H{
		"items":  result,
		"offset": offset,
		"limit":  limit,
		"total":  len(result),
	})
}

// GetTool
// GET /mcp/servers/:server_id/tools/:id
func (h *Handler) GetTool(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	serverID, err := parseMCPPathID(c.Param("server_id"))
	if err != nil {
		h.fail(c, err)
		return
	}

	toolID, err := parseMCPPathID(c.Param("id"))
	if err != nil {
		h.fail(c, err)
		return
	}

	result, err := h.service.GetTool(
		c.Request.Context(),
		tenantID,
		serverID,
		toolID,
	)
	if err != nil {
		h.fail(c, err)
		return
	}

	mcpSuccess(c, "查询成功", result)
}

// UpdateTool
// PUT /mcp/servers/:server_id/tools/:id
func (h *Handler) UpdateTool(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	serverID, err := parseMCPPathID(c.Param("server_id"))
	if err != nil {
		h.fail(c, err)
		return
	}

	toolID, err := parseMCPPathID(c.Param("id"))
	if err != nil {
		h.fail(c, err)
		return
	}

	var req UpdateToolInput
	if err := c.ShouldBindJSON(&req); err != nil {
		mcpError(c, http.StatusBadRequest, "请求参数格式错误")
		return
	}

	req.TenantID = tenantID
	req.ServerID = serverID
	req.ID = toolID

	result, err := h.service.UpdateTool(
		c.Request.Context(),
		req,
	)
	if err != nil {
		h.fail(c, err)
		return
	}

	mcpSuccess(c, "MCP Tool 更新成功", result)
}

// DeleteTool
// DELETE /mcp/servers/:server_id/tools/:id
func (h *Handler) DeleteTool(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	serverID, err := parseMCPPathID(c.Param("server_id"))
	if err != nil {
		h.fail(c, err)
		return
	}

	toolID, err := parseMCPPathID(c.Param("id"))
	if err != nil {
		h.fail(c, err)
		return
	}

	if err := h.service.DeleteTool(
		c.Request.Context(),
		tenantID,
		serverID,
		toolID,
	); err != nil {
		h.fail(c, err)
		return
	}

	mcpSuccess(c, "MCP Tool 删除成功", nil)
}

// ConnectServer
// POST /mcp/servers/:server_id/connect
// 连接 MCP Server，并自动发现、同步远端 Tools。
func (h *Handler) ConnectServer(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	serverID, err := parseMCPPathID(c.Param("server_id"))
	if err != nil {
		h.fail(c, err)
		return
	}

	result, err := h.service.ConnectServer(
		c.Request.Context(),
		tenantID,
		serverID,
	)
	if err != nil {
		h.fail(c, err)
		return
	}

	mcpSuccess(c, "MCP Server 连接成功，Tools 同步完成", result)
}

// ExecuteToolRequest MCP Tool 执行请求。
type ExecuteToolRequest struct {
	Arguments json.RawMessage `json:"arguments" binding:"required"`
}

// ExecuteTool 执行指定 MCP Server 下的 Tool。
// POST /mcp/servers/:server_id/tools/:id/execute
func (h *Handler) ExecuteTool(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	userID, ok := h.userOrAbort(c)
	if !ok {
		return
	}

	// 审计依赖缺失时，不允许继续执行，避免产生无审计记录的调用。
	if h.executionLogRepo == nil {
		mcpError(c, http.StatusInternalServerError, "MCP 执行审计服务不可用")
		return
	}

	if h.executor == nil {
		h.fail(c, ErrToolExecutionFailed)
		return
	}

	serverID, err := parseMCPPathID(c.Param("server_id"))
	if err != nil {
		h.fail(c, err)
		return
	}

	toolID, err := parseMCPPathID(c.Param("id"))
	if err != nil {
		h.fail(c, err)
		return
	}

	var request ExecuteToolRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		h.fail(c, ErrInvalidToolArguments)
		return
	}

	// 获取 Server 和 Tool 名称快照。
	// 查询失败不阻断执行，审计记录仍然保留 ID。
	var serverName string
	var toolName string

	server, serverErr := h.executionLogRepo.GetServer(
		c.Request.Context(),
		tenantID,
		serverID,
	)
	if serverErr == nil && server != nil {
		serverName = server.Name
	}

	tool, toolErr := h.executionLogRepo.GetTool(
		c.Request.Context(),
		tenantID,
		serverID,
		toolID,
	)
	if toolErr == nil && tool != nil {
		toolName = tool.ToolName
	}

	// 记录 Tool 实际执行耗时，不包含前面的名称查询时间。
	startTime := time.Now()

	result, executeErr := h.executor.Execute(
		c.Request.Context(),
		tenantID,
		serverID,
		toolID,
		request.Arguments,
	)

	duration := time.Since(startTime).Milliseconds()
	if duration < 0 {
		duration = 0
	}

	// 默认按执行失败处理。
	status := ExecutionStatusFailed
	errorMessage := "MCP Tool 执行失败"

	if errors.Is(executeErr, ErrToolExecutionTimeout) {
		status = ExecutionStatusTimeout
		errorMessage = "MCP Tool 执行超时"
	} else if executeErr == nil && result != nil && !result.IsError {
		status = ExecutionStatusSuccess
		errorMessage = ""
	} else if executeErr == nil && result != nil && result.IsError {
		// Tool 自身报告业务错误，但不改变原有 HTTP 响应行为。
		errorMessage = "MCP Tool 返回业务错误"
	}

	// 使用独立的短超时上下文，避免客户端取消请求后无法写入审计记录。
	auditCtx, cancel := context.WithTimeout(
		context.WithoutCancel(c.Request.Context()),
		3*time.Second,
	)
	defer cancel()

	executionLog := &ExecutionLog{
		TenantID:     tenantID,
		UserID:       userID,
		ServerID:     serverID,
		ServerName:   serverName,
		ToolID:       toolID,
		ToolName:     toolName,
		Status:       status,
		DurationMS:   uint64(duration),
		ErrorMessage: errorMessage,
	}

	if logErr := h.executionLogRepo.CreateExecutionLog(
		auditCtx,
		executionLog,
	); logErr != nil {
		// 不记录调用参数、完整结果或底层敏感错误。
		log.Printf(
			"[MCP] execution audit log write failed: tenant_id=%d server_id=%d tool_id=%d",
			tenantID,
			serverID,
			toolID,
		)
	}

	// 审计记录完成后，再处理原始执行结果。
	if executeErr != nil {
		h.fail(c, executeErr)
		return
	}

	if result == nil {
		h.fail(c, ErrToolExecutionFailed)
		return
	}

	// 保持原有行为：Tool 业务错误仍然通过执行结果返回。
	mcpSuccess(c, "MCP Tool 执行成功", result)
}

// ListExecutions 查询当前租户的 MCP Tool 执行审计历史。
// GET /mcp/executions
func (h *Handler) ListExecutions(c *gin.Context) {
	tenantID, ok := h.tenantOrAbort(c)
	if !ok {
		return
	}

	if h.executionLogRepo == nil {
		mcpError(c, http.StatusInternalServerError, "MCP 执行审计服务不可用")
		return
	}

	// 解析分页参数。
	offset, limit, err := parseMCPPagination(c)
	if err != nil {
		h.fail(c, err)
		return
	}

	query := ExecutionLogQuery{
		TenantID: tenantID,
		Offset:   offset,
		Limit:    limit,
	}

	// 可选筛选：Server ID。
	if value := c.Query("server_id"); value != "" {
		serverID, parseErr := strconv.ParseUint(value, 10, 64)
		if parseErr != nil || serverID == 0 {
			h.fail(c, ErrInvalidInput)
			return
		}
		query.ServerID = serverID
	}

	// 可选筛选：Tool ID。
	if value := c.Query("tool_id"); value != "" {
		toolID, parseErr := strconv.ParseUint(value, 10, 64)
		if parseErr != nil || toolID == 0 {
			h.fail(c, ErrInvalidInput)
			return
		}
		query.ToolID = toolID
	}

	// 可选筛选：执行状态。
	if value := c.Query("status"); value != "" {
		status, parseErr := strconv.ParseUint(value, 10, 8)
		if parseErr != nil ||
			status < uint64(ExecutionStatusSuccess) ||
			status > uint64(ExecutionStatusTimeout) {
			h.fail(c, ErrInvalidInput)
			return
		}

		statusValue := uint8(status)
		query.Status = &statusValue
	}

	ctx := c.Request.Context()

	// 先查询真实总数。
	total, err := h.executionLogRepo.CountExecutionLogs(ctx, query)
	if err != nil {
		h.fail(c, err)
		return
	}

	// 再查询当前页记录。
	items, err := h.executionLogRepo.ListExecutionLogs(ctx, query)
	if err != nil {
		h.fail(c, err)
		return
	}

	if items == nil {
		items = make([]ExecutionLog, 0)
	}

	mcpSuccess(c, "查询 MCP 执行历史成功", ExecutionLogList{
		Items:  items,
		Total:  total,
		Offset: offset,
		Limit:  limit,
	})
}
