package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// MCP Tool 单次执行最大时间。
	mcpToolExecutionTimeout = 30 * time.Second

	// MCP Tool 执行结果最大序列化字节数。
	maxMCPToolResultSize = 1 << 20
)

var (
	ErrToolExecutionFailed  = errors.New("MCP Tool 执行失败")
	ErrToolExecutionTimeout = errors.New("MCP Tool 执行超时")
	ErrInvalidToolArguments = errors.New("MCP Tool 参数无效")
	ErrToolResultTooLarge   = errors.New("MCP Tool 执行结果超过大小限制")
)

// MCPToolCaller 定义 MCP Tool 调用能力。
// 生产环境由 MCPClient 实现，测试环境可以注入模拟调用器。
type MCPToolCaller interface {
	CallTool(
		ctx context.Context,
		server *Server,
		toolName string,
		arguments json.RawMessage,
	) (*sdk.CallToolResult, error)
}

// ExecuteToolResult 是 MCP Tool 执行结果。
type ExecuteToolResult struct {
	Content           json.RawMessage `json:"content"`
	StructuredContent json.RawMessage `json:"structured_content,omitempty"`
	IsError           bool            `json:"is_error"`
}

// Executor 负责执行已经启用的 MCP Tool。
type Executor struct {
	repo    *Repository
	client  MCPToolCaller
	timeout time.Duration
}

// NewExecutor 创建 MCP Tool 执行器。
// 生产环境默认使用 30 秒执行超时。
func NewExecutor(
	repo *Repository,
	client MCPToolCaller,
) *Executor {
	return &Executor{
		repo:    repo,
		client:  client,
		timeout: mcpToolExecutionTimeout,
	}
}

// Execute 执行指定租户下的 MCP Tool。
func (e *Executor) Execute(
	ctx context.Context,
	tenantID uint64,
	serverID uint64,
	toolID uint64,
	arguments json.RawMessage,
) (*ExecuteToolResult, error) {
	if e == nil || e.repo == nil || e.client == nil {
		return nil, ErrToolExecutionFailed
	}

	if ctx == nil || tenantID == 0 || serverID == 0 || toolID == 0 {
		return nil, ErrInvalidInput
	}

	if err := validateToolArguments(arguments); err != nil {
		return nil, err
	}

	// 查询 Server，Repository 会强制校验 tenant_id。
	server, err := e.repo.GetServer(ctx, tenantID, serverID)
	if err != nil {
		return nil, err
	}

	if server.Status != ServerStatusEnabled {
		return nil, ErrServerDisabled
	}

	if server.ConnectionStatus != ConnectionStatusConnected {
		return nil, ErrServerNotConnected
	}

	if server.TransportType != TransportStreamableHTTP {
		return nil, ErrInvalidTransport
	}

	// 查询 Tool，同时校验 tenant_id、server_id 和 tool_id。
	tool, err := e.repo.GetTool(ctx, tenantID, serverID, toolID)
	if err != nil {
		return nil, err
	}

	if !tool.IsEnabled {
		return nil, ErrToolDisabled
	}

	// 使用数据库中保存的 InputSchema 校验调用参数。
	if err := validateToolArgumentsAgainstSchema(arguments, tool.InputSchema); err != nil {
		return nil, err
	}

	timeout := e.timeout
	if timeout <= 0 {
		timeout = mcpToolExecutionTimeout
	}

	executionCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// 使用数据库中的 ToolName，不接受调用方传入工具名称。
	callResult, err := e.client.CallTool(
		executionCtx,
		server,
		tool.ToolName,
		arguments,
	)
	if err != nil {
		// 不向 API 暴露底层连接错误或远端错误详情。
		// 通过执行上下文判断是否触发了超时。
		if isMCPExecutionTimeout(executionCtx.Err()) {
			return nil, ErrToolExecutionTimeout
		}

		return nil, ErrToolExecutionFailed
	}

	if callResult == nil {
		return nil, ErrToolExecutionFailed
	}

	// 保证 Content 始终序列化为 JSON 数组，而不是 null。
	contents := callResult.Content
	if contents == nil {
		contents = []sdk.Content{}
	}

	content, err := json.Marshal(contents)
	if err != nil {
		return nil, ErrToolExecutionFailed
	}

	var structuredContent json.RawMessage

	if callResult.StructuredContent != nil {
		data, err := json.Marshal(callResult.StructuredContent)
		if err != nil || !json.Valid(data) {
			return nil, ErrToolExecutionFailed
		}

		structuredContent = data
	}

	result := &ExecuteToolResult{
		Content:           content,
		StructuredContent: structuredContent,
		IsError:           callResult.IsError,
	}

	resultBytes, err := json.Marshal(result)
	if err != nil {
		return nil, ErrToolExecutionFailed
	}

	if len(resultBytes) > maxMCPToolResultSize {
		return nil, ErrToolResultTooLarge
	}

	return result, nil
}

// CallTool 使用现有安全 HTTP Client 调用远端 MCP Tool。
func (c *MCPClient) CallTool(
	ctx context.Context,
	server *Server,
	toolName string,
	arguments json.RawMessage,
) (*sdk.CallToolResult, error) {
	if c == nil || server == nil || ctx == nil {
		return nil, ErrToolExecutionFailed
	}

	if strings.TrimSpace(toolName) == "" {
		return nil, ErrInvalidInput
	}

	if err := validateToolArguments(arguments); err != nil {
		return nil, err
	}

	httpClient, err := c.newHTTPClient(server)
	if err != nil {
		return nil, ErrToolExecutionFailed
	}

	transport := &sdk.StreamableClientTransport{
		Endpoint:             server.Endpoint,
		HTTPClient:           httpClient,
		MaxRetries:           -1,
		DisableStandaloneSSE: true,
	}

	client := sdk.NewClient(
		&sdk.Implementation{
			Name:    "agent365",
			Version: "1.0.0",
		},
		&sdk.ClientOptions{
			Capabilities: &sdk.ClientCapabilities{},
		},
	)

	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return nil, ErrToolExecutionFailed
	}
	defer session.Close()

	result, err := session.CallTool(
		ctx,
		&sdk.CallToolParams{
			Name:      toolName,
			Arguments: json.RawMessage(arguments),
		},
	)
	if err != nil {
		return nil, ErrToolExecutionFailed
	}

	if result == nil {
		return nil, ErrToolExecutionFailed
	}

	return result, nil
}

// validateToolArguments 校验 Tool 参数必须是合法 JSON 对象。
func validateToolArguments(arguments json.RawMessage) error {
	if len(arguments) == 0 || len(arguments) > maxMCPToolResultSize {
		return ErrInvalidToolArguments
	}

	if !json.Valid(arguments) {
		return ErrInvalidToolArguments
	}

	trimmed := strings.TrimSpace(string(arguments))
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return ErrInvalidToolArguments
	}

	var value map[string]json.RawMessage
	if err := json.Unmarshal(arguments, &value); err != nil || value == nil {
		return ErrInvalidToolArguments
	}

	return nil
}

// validateToolArgumentsAgainstSchema 使用工具保存的 JSON Schema 校验参数。
// Schema 无效时拒绝执行，避免绕过工具定义中的参数约束。
func validateToolArgumentsAgainstSchema(
	arguments json.RawMessage,
	inputSchema json.RawMessage,
) error {
	if err := validateToolArguments(arguments); err != nil {
		return err
	}

	if len(inputSchema) == 0 || !json.Valid(inputSchema) {
		return ErrInvalidToolSchema
	}

	var schema jsonschema.Schema
	if err := schema.UnmarshalJSON(inputSchema); err != nil {
		return ErrInvalidToolSchema
	}

	// MCP Tool 的输入 Schema 必须描述一个 JSON 对象。
	if schema.Type != "object" {
		return ErrInvalidToolSchema
	}

	resolved, err := schema.Resolve(nil)
	if err != nil {
		return ErrInvalidToolSchema
	}

	var instance any
	if err := json.Unmarshal(arguments, &instance); err != nil {
		return ErrInvalidToolArguments
	}

	if err := resolved.Validate(instance); err != nil {
		return ErrInvalidToolArguments
	}

	return nil
}

// 检查执行错误是否为上下文超时。
func isMCPExecutionTimeout(err error) bool {
	return errors.Is(err, context.DeadlineExceeded)
}

// formatMCPExecutionError 用于内部日志，不应直接向 API 返回底层错误。
func formatMCPExecutionError(err error) error {
	if err == nil {
		return nil
	}

	if isMCPExecutionTimeout(err) {
		return fmt.Errorf("MCP Tool 执行超时: %w", err)
	}

	return fmt.Errorf("MCP Tool 执行异常: %w", err)
}
