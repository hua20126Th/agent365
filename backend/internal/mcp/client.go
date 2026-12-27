package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// maxDiscoveredTools 限制单个 MCP Server 一次发现的 Tool 数量。
const maxDiscoveredTools = 5000

// DiscoveredTool 表示从远端 MCP Server 发现的 Tool。
type DiscoveredTool struct {
	Name         string          `json:"name"`
	Title        string          `json:"title,omitempty"`
	Description  string          `json:"description,omitempty"`
	InputSchema  json.RawMessage `json:"input_schema"`
	OutputSchema json.RawMessage `json:"output_schema,omitempty"`
	Annotations  json.RawMessage `json:"annotations,omitempty"`
}

// MCPClient 负责连接远端 MCP Server 和发现 Tool。
type MCPClient struct {
	cipher CredentialCipher

	// 仅开发环境允许连接明确指定的本机 MCP Endpoint。
	allowLocalEndpoints bool

	// httpClientFactory 仅用于实例级 HTTP Client 注入。
	// 生产环境不设置此字段，继续使用默认 SSRF 安全配置。
	httpClientFactory func(server *Server) (*http.Client, error)
}

// NewMCPClient 创建 MCP 客户端。
func NewMCPClient(cipher CredentialCipher) *MCPClient {
	return &MCPClient{
		cipher: cipher,
	}
}

// DiscoverTools 连接 MCP Server，并读取全部远端 Tool。
func (c *MCPClient) DiscoverTools(
	ctx context.Context,
	server *Server,
) ([]DiscoveredTool, error) {
	if c == nil || server == nil {
		return nil, errors.New("MCP Client 或 Server 不能为空")
	}

	if server.Endpoint == "" {
		return nil, errors.New("MCP Endpoint 不能为空")
	}

	httpClient, err := c.newHTTPClient(server)
	if err != nil {
		return nil, err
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
		return nil, fmt.Errorf("MCP 连接或初始化失败: %w", err)
	}
	defer session.Close()

	return listAllRemoteTools(ctx, session)
}

// newHTTPClient 创建带 SSRF 防护和认证请求头的 HTTP Client。
func (c *MCPClient) newHTTPClient(server *Server) (*http.Client, error) {
	if c == nil || server == nil {
		return nil, ErrToolExecutionFailed
	}

	// 测试实例可以注入专用 HTTP Client。
	// 不影响生产实例的默认安全策略。
	if c.httpClientFactory != nil {
		return c.httpClientFactory(server)
	}

	var httpClient *http.Client

	if c.allowLocalEndpoints {
		// 开发环境开启本地连接时，必须先校验 Endpoint。
		if err := validateLocalEndpoint(server.Endpoint); err != nil {
			return nil, err
		}

		httpClient = newLocalHTTPClient(15 * time.Second)
	} else {
		// 默认及生产环境继续使用原有 SSRF 防护。
		httpClient = newSafeHTTPClient(15 * time.Second)
	}

	headers, err := c.buildAuthHeaders(server)
	if err != nil {
		return nil, err
	}

	if len(headers) == 0 {
		return httpClient, nil
	}

	baseTransport := httpClient.Transport
	if baseTransport == nil {
		baseTransport = http.DefaultTransport
	}

	httpClient.Transport = &authRoundTripper{
		base:    baseTransport,
		headers: headers,
	}

	return httpClient, nil
}

// buildAuthHeaders 根据 Server 认证配置生成请求头。
func (c *MCPClient) buildAuthHeaders(server *Server) (http.Header, error) {
	headers := make(http.Header)

	switch server.AuthType {
	case AuthTypeNone:
		return headers, nil

	case AuthTypeBearer, AuthTypeAPIKey:
		if server.EncryptedCredentials == "" {
			return nil, ErrInvalidCredential
		}

		if c.cipher == nil {
			return nil, errors.New("MCP 凭证解密服务未配置")
		}

		credential, err := c.cipher.Decrypt(
			server.TenantID,
			server.EncryptedCredentials,
		)
		if err != nil {
			return nil, ErrInvalidCredential
		}

		if strings.TrimSpace(credential) == "" ||
			strings.ContainsAny(credential, "\r\n") {
			return nil, ErrInvalidCredential
		}

		if server.AuthType == AuthTypeBearer {
			headers.Set("Authorization", "Bearer "+credential)
			return headers, nil
		}

		headerName := "X-API-Key"

		if len(server.ConnectionConfig) > 0 {
			var config struct {
				APIKeyHeader string `json:"api_key_header"`
			}

			if err := json.Unmarshal(server.ConnectionConfig, &config); err != nil {
				return nil, errors.New("MCP API Key 请求头配置格式无效")
			}

			if strings.TrimSpace(config.APIKeyHeader) != "" {
				headerName = strings.TrimSpace(config.APIKeyHeader)
			}
		}

		if !isValidAPIKeyHeader(headerName) {
			return nil, errors.New("MCP API Key 请求头名称无效")
		}

		headers.Set(headerName, credential)
		return headers, nil

	default:
		return nil, ErrInvalidAuthType
	}
}

// isValidAPIKeyHeader 验证 HTTP Header 名称。
func isValidAPIKeyHeader(name string) bool {
	if name == "" {
		return false
	}

	for _, char := range name {
		valid := (char >= 'a' && char <= 'z') ||
			(char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') ||
			strings.ContainsRune("!#$%&'*+-.^_`|~", char)

		if !valid {
			return false
		}
	}

	switch strings.ToLower(name) {
	case "host", "content-length", "transfer-encoding", "connection":
		return false
	}

	return true
}

// authRoundTripper 在请求发送前注入认证请求头。
type authRoundTripper struct {
	base    http.RoundTripper
	headers http.Header
}

func (t *authRoundTripper) RoundTrip(
	request *http.Request,
) (*http.Response, error) {
	cloned := request.Clone(request.Context())
	cloned.Header = request.Header.Clone()
	if cloned.Header == nil {
		cloned.Header = make(http.Header)
	}

	for name, values := range t.headers {
		for _, value := range values {
			cloned.Header.Set(name, value)
		}
	}

	return t.base.RoundTrip(cloned)
}

// listAllRemoteTools 分页读取远端所有 Tool。
func listAllRemoteTools(
	ctx context.Context,
	session *sdk.ClientSession,
) ([]DiscoveredTool, error) {
	var discovered []DiscoveredTool
	seen := make(map[string]struct{})

	cursor := ""

	for page := 0; page < 100; page++ {
		result, err := session.ListTools(ctx, &sdk.ListToolsParams{
			Cursor: cursor,
		})
		if err != nil {
			return nil, fmt.Errorf("MCP Tool 发现失败: %w", err)
		}

		if result == nil {
			return nil, errors.New("MCP Server 返回了空的 Tool 列表")
		}

		for _, remoteTool := range result.Tools {
			if remoteTool == nil || strings.TrimSpace(remoteTool.Name) == "" {
				return nil, errors.New("MCP Server 返回了无效的 Tool")
			}

			if _, exists := seen[remoteTool.Name]; exists {
				return nil, fmt.Errorf("MCP Server 返回了重复的 Tool 名称: %s", remoteTool.Name)
			}

			if len(discovered) >= maxDiscoveredTools {
				return nil, errors.New("MCP Server Tool 数量超过允许上限")
			}

			inputSchema, err := json.Marshal(remoteTool.InputSchema)
			if err != nil {
				return nil, fmt.Errorf("Tool InputSchema 序列化失败: %w", err)
			}

			if !json.Valid(inputSchema) {
				return nil, errors.New("MCP Server 返回了无效的 InputSchema")
			}

			item := DiscoveredTool{
				Name:        remoteTool.Name,
				Title:       remoteTool.Title,
				Description: remoteTool.Description,
				InputSchema: inputSchema,
			}

			if remoteTool.OutputSchema != nil {
				outputSchema, err := json.Marshal(remoteTool.OutputSchema)
				if err != nil {
					return nil, fmt.Errorf("Tool OutputSchema 序列化失败: %w", err)
				}

				if !json.Valid(outputSchema) {
					return nil, errors.New("MCP Server 返回了无效的 OutputSchema")
				}

				item.OutputSchema = outputSchema
			}

			if remoteTool.Annotations != nil {
				annotations, err := json.Marshal(remoteTool.Annotations)
				if err != nil {
					return nil, fmt.Errorf("Tool Annotations 序列化失败: %w", err)
				}

				item.Annotations = annotations
			}

			seen[remoteTool.Name] = struct{}{}
			discovered = append(discovered, item)
		}

		if result.NextCursor == "" {
			return discovered, nil
		}

		cursor = result.NextCursor
	}

	return nil, errors.New("MCP Tool 分页数量超过允许上限")
}
