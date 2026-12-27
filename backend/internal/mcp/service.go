package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/google/jsonschema-go/jsonschema"
)

// CredentialCipher 定义 MCP 凭证加解密能力。
// modelcenter.AESGCM 可以直接实现该接口。
type CredentialCipher interface {
	Encrypt(tenantID uint64, plaintext string) (string, error)
	Decrypt(tenantID uint64, encoded string) (string, error)
}

// Service 负责 MCP Server 和 Tool 的业务逻辑。
type Service struct {
	repo   *Repository
	cipher CredentialCipher
	client ToolDiscoverer
}

func NewService(
	repo *Repository,
	cipher CredentialCipher,
) *Service {
	return &Service{
		repo:   repo,
		cipher: cipher,
		client: NewMCPClient(cipher),
	}
}

// CreateServer 创建 MCP Server。
func (s *Service) CreateServer(
	ctx context.Context,
	input CreateServerInput,
) (*ServerItem, error) {
	if input.TenantID == 0 {
		return nil, ErrInvalidInput
	}

	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)
	input.Endpoint = strings.TrimSpace(input.Endpoint)

	if err := validateServerName(input.Name); err != nil {
		return nil, err
	}
	if utf8.RuneCountInString(input.Description) > 500 {
		return nil, ErrInvalidInput
	}
	if err := validateEndpoint(input.Endpoint); err != nil {
		return nil, err
	}

	if input.TransportType == "" {
		input.TransportType = TransportStreamableHTTP
	}
	if input.TransportType != TransportStreamableHTTP {
		return nil, ErrInvalidTransport
	}

	if input.AuthType == "" {
		input.AuthType = AuthTypeNone
	}
	if err := validateAuthType(input.AuthType); err != nil {
		return nil, err
	}

	encryptedCredentials, err := s.encryptCredentials(
		input.TenantID,
		input.AuthType,
		input.Credentials,
	)
	if err != nil {
		return nil, err
	}

	connectionConfig := input.ConnectionConfig
	if len(connectionConfig) == 0 {
		connectionConfig = json.RawMessage(`{}`)
	}
	if !json.Valid(connectionConfig) {
		return nil, ErrInvalidInput
	}

	server := &Server{
		TenantID:             input.TenantID,
		Name:                 input.Name,
		Description:          input.Description,
		TransportType:        input.TransportType,
		Endpoint:             input.Endpoint,
		AuthType:             input.AuthType,
		ConnectionConfig:     connectionConfig,
		EncryptedCredentials: encryptedCredentials,
		Status:               ServerStatusDisabled,
		ConnectionStatus:     ConnectionStatusUntested,
		CreatedBy:            input.CreatedBy,
	}

	if err := s.repo.CreateServer(ctx, server); err != nil {
		return nil, err
	}

	item := toServerItem(server)
	return &item, nil
}

// GetServer 查询 MCP Server。
func (s *Service) GetServer(
	ctx context.Context,
	tenantID uint64,
	serverID uint64,
) (*ServerItem, error) {
	if tenantID == 0 || serverID == 0 {
		return nil, ErrInvalidInput
	}

	server, err := s.repo.GetServer(ctx, tenantID, serverID)
	if err != nil {
		return nil, err
	}

	item := toServerItem(server)
	return &item, nil
}

// ListServers 查询租户下的 MCP Server。
func (s *Service) ListServers(
	ctx context.Context,
	tenantID uint64,
	offset int,
	limit int,
) ([]ServerItem, error) {
	if tenantID == 0 {
		return nil, ErrInvalidInput
	}

	servers, err := s.repo.ListServers(ctx, tenantID, offset, limit)
	if err != nil {
		return nil, err
	}

	items := make([]ServerItem, 0, len(servers))
	for i := range servers {
		items = append(items, toServerItem(&servers[i]))
	}

	return items, nil
}

// UpdateServer 更新 MCP Server。
func (s *Service) UpdateServer(
	ctx context.Context,
	input UpdateServerInput,
) (*ServerItem, error) {
	if input.TenantID == 0 || input.ID == 0 {
		return nil, ErrInvalidInput
	}

	current, err := s.repo.GetServer(ctx, input.TenantID, input.ID)
	if err != nil {
		return nil, err
	}

	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if err := validateServerName(name); err != nil {
			return nil, err
		}
		input.Name = &name
	}

	if input.Description != nil {
		description := strings.TrimSpace(*input.Description)
		if utf8.RuneCountInString(description) > 500 {
			return nil, ErrInvalidInput
		}
		input.Description = &description
	}

	if input.Endpoint != nil {
		endpoint := strings.TrimSpace(*input.Endpoint)
		if err := validateEndpoint(endpoint); err != nil {
			return nil, err
		}
		input.Endpoint = &endpoint
	}

	if input.AuthType != nil {
		if err := validateAuthType(*input.AuthType); err != nil {
			return nil, err
		}
	}

	if input.ConnectionConfig != nil {
		if !json.Valid(*input.ConnectionConfig) {
			return nil, ErrInvalidInput
		}
	}

	if input.Status != nil {
		if *input.Status != ServerStatusDisabled &&
			*input.Status != ServerStatusEnabled {
			return nil, ErrInvalidInput
		}

		if *input.Status == ServerStatusEnabled &&
			current.ConnectionStatus != ConnectionStatusConnected {
			return nil, ErrServerNotConnected
		}
	}

	// 确定更新后的认证类型。
	newAuthType := current.AuthType
	if input.AuthType != nil {
		newAuthType = *input.AuthType
	}

	var encryptedCredentials *string

	switch newAuthType {
	case AuthTypeNone:
		// 切换到无认证模式时，清空原有凭证。
		empty := ""
		input.Credentials = &empty
		encryptedCredentials = &empty

	case AuthTypeBearer, AuthTypeAPIKey:
		if input.Credentials != nil {
			encrypted, err := s.encryptCredentials(
				input.TenantID,
				newAuthType,
				*input.Credentials,
			)
			if err != nil {
				return nil, err
			}
			encryptedCredentials = &encrypted
		} else if current.AuthType != newAuthType {
			// 认证方式发生变化时，必须提供新凭证。
			return nil, ErrInvalidCredential
		}
	}

	if err := s.repo.UpdateServer(
		ctx,
		input,
		encryptedCredentials,
	); err != nil {
		return nil, err
	}

	return s.GetServer(ctx, input.TenantID, input.ID)
}

// DeleteServer 删除 MCP Server。
func (s *Service) DeleteServer(
	ctx context.Context,
	tenantID uint64,
	serverID uint64,
) error {
	if tenantID == 0 || serverID == 0 {
		return ErrInvalidInput
	}

	return s.repo.DeleteServer(ctx, tenantID, serverID)
}

// CreateTool 创建 MCP Tool。
func (s *Service) CreateTool(
	ctx context.Context,
	input CreateToolInput,
) (*ToolItem, error) {
	if input.TenantID == 0 || input.ServerID == 0 {
		return nil, ErrInvalidInput
	}

	input.ToolName = strings.TrimSpace(input.ToolName)
	input.Title = strings.TrimSpace(input.Title)

	if input.ToolName == "" ||
		utf8.RuneCountInString(input.ToolName) > 150 {
		return nil, ErrInvalidInput
	}

	if utf8.RuneCountInString(input.Title) > 200 {
		return nil, ErrInvalidInput
	}

	if err := validateToolSchema(input.InputSchema); err != nil {
		return nil, err
	}

	if len(input.OutputSchema) > 0 {
		if err := validateToolSchema(input.OutputSchema); err != nil {
			return nil, err
		}
	}

	if len(input.Annotations) > 0 &&
		!json.Valid(input.Annotations) {
		return nil, ErrInvalidInput
	}

	server, err := s.repo.GetServer(
		ctx,
		input.TenantID,
		input.ServerID,
	)
	if err != nil {
		return nil, err
	}

	if server.ConnectionStatus != ConnectionStatusConnected {
		return nil, ErrServerNotConnected
	}

	tool := &Tool{
		TenantID:     input.TenantID,
		ServerID:     input.ServerID,
		ToolName:     input.ToolName,
		Title:        input.Title,
		Description:  input.Description,
		InputSchema:  input.InputSchema,
		OutputSchema: input.OutputSchema,
		Annotations:  input.Annotations,
		IsEnabled:    false,
	}

	if err := s.repo.CreateTool(ctx, tool); err != nil {
		return nil, err
	}

	item := toToolItem(tool)
	return &item, nil
}

// GetTool 查询 MCP Tool。
func (s *Service) GetTool(
	ctx context.Context,
	tenantID uint64,
	serverID uint64,
	toolID uint64,
) (*ToolItem, error) {
	if tenantID == 0 || serverID == 0 || toolID == 0 {
		return nil, ErrInvalidInput
	}

	tool, err := s.repo.GetTool(
		ctx,
		tenantID,
		serverID,
		toolID,
	)
	if err != nil {
		return nil, err
	}

	item := toToolItem(tool)
	return &item, nil
}

// ListTools 查询指定 Server 下的 Tools。
func (s *Service) ListTools(
	ctx context.Context,
	tenantID uint64,
	serverID uint64,
	offset int,
	limit int,
) ([]ToolItem, error) {
	if tenantID == 0 || serverID == 0 {
		return nil, ErrInvalidInput
	}

	// 先验证 Server 的租户归属。
	if _, err := s.repo.GetServer(ctx, tenantID, serverID); err != nil {
		return nil, err
	}

	tools, err := s.repo.ListTools(
		ctx,
		tenantID,
		serverID,
		offset,
		limit,
	)
	if err != nil {
		return nil, err
	}

	items := make([]ToolItem, 0, len(tools))
	for i := range tools {
		items = append(items, toToolItem(&tools[i]))
	}

	return items, nil
}

// UpdateTool 更新 Tool 管理信息。
func (s *Service) UpdateTool(
	ctx context.Context,
	input UpdateToolInput,
) (*ToolItem, error) {
	if input.TenantID == 0 ||
		input.ServerID == 0 ||
		input.ID == 0 {
		return nil, ErrInvalidInput
	}

	if input.Title != nil {
		title := strings.TrimSpace(*input.Title)
		if utf8.RuneCountInString(title) > 200 {
			return nil, ErrInvalidInput
		}
		input.Title = &title
	}

	// 只有启用 Tool 时才要求 Server 已启用且连接正常。
	if input.IsEnabled != nil && *input.IsEnabled {
		server, err := s.repo.GetServer(
			ctx,
			input.TenantID,
			input.ServerID,
		)
		if err != nil {
			return nil, err
		}

		if server.Status != ServerStatusEnabled {
			return nil, ErrServerDisabled
		}
		if server.ConnectionStatus != ConnectionStatusConnected {
			return nil, ErrServerNotConnected
		}
	}

	if err := s.repo.UpdateTool(ctx, input); err != nil {
		return nil, err
	}

	return s.GetTool(
		ctx,
		input.TenantID,
		input.ServerID,
		input.ID,
	)
}

// DeleteTool 删除指定 Tool。
func (s *Service) DeleteTool(
	ctx context.Context,
	tenantID uint64,
	serverID uint64,
	toolID uint64,
) error {
	if tenantID == 0 || serverID == 0 || toolID == 0 {
		return ErrInvalidInput
	}

	return s.repo.DeleteTool(ctx, tenantID, serverID, toolID)
}

// encryptCredentials 校验并加密凭证。
func (s *Service) encryptCredentials(
	tenantID uint64,
	authType string,
	credentials string,
) (string, error) {
	switch authType {
	case AuthTypeNone:
		if strings.TrimSpace(credentials) != "" {
			return "", ErrInvalidCredential
		}
		return "", nil

	case AuthTypeBearer, AuthTypeAPIKey:
		if strings.TrimSpace(credentials) == "" {
			return "", ErrInvalidCredential
		}
		if s.cipher == nil {
			return "", errors.New("MCP credential cipher is not configured")
		}
		return s.cipher.Encrypt(tenantID, credentials)

	default:
		return "", ErrInvalidAuthType
	}
}

func validateServerName(name string) error {
	if name == "" || utf8.RuneCountInString(name) > 100 {
		return ErrInvalidInput
	}
	return nil
}

func validateAuthType(authType string) error {
	switch authType {
	case AuthTypeNone, AuthTypeBearer, AuthTypeAPIKey:
		return nil
	default:
		return ErrInvalidAuthType
	}
}

// validateEndpoint 只验证 URL 格式。
// 网络访问阶段还需要单独实施 SSRF 防护。
func validateEndpoint(endpoint string) error {
	if endpoint == "" || len(endpoint) > 1000 {
		return ErrInvalidInput
	}

	u, err := url.ParseRequestURI(endpoint)
	if err != nil {
		return ErrInvalidInput
	}

	if (u.Scheme != "http" && u.Scheme != "https") ||
		u.Host == "" ||
		u.Hostname() == "" ||
		u.User != nil {
		return ErrInvalidInput
	}

	return nil
}

// validateSchemaTypes 递归检查 JSON Schema 中所有节点的 type 声明。
func validateSchemaTypes(schema *jsonschema.Schema) bool {
	if schema == nil {
		return true
	}

	validTypes := map[string]bool{
		"object":  true,
		"array":   true,
		"string":  true,
		"number":  true,
		"integer": true,
		"boolean": true,
		"null":    true,
	}

	// 检查单类型声明。
	if schema.Type != "" && !validTypes[schema.Type] {
		return false
	}

	// 检查多类型声明。
	if len(schema.Types) > 0 {
		seen := make(map[string]bool, len(schema.Types))

		for _, typ := range schema.Types {
			if !validTypes[typ] || seen[typ] {
				return false
			}
			seen[typ] = true
		}
	}

	// 检查 map 类型的子 Schema。
	checkMap := func(items map[string]*jsonschema.Schema) bool {
		for _, item := range items {
			if !validateSchemaTypes(item) {
				return false
			}
		}
		return true
	}

	// 检查数组类型的子 Schema。
	checkSlice := func(items []*jsonschema.Schema) bool {
		for _, item := range items {
			if !validateSchemaTypes(item) {
				return false
			}
		}
		return true
	}

	// 对象相关。
	if !checkMap(schema.Properties) ||
		!checkMap(schema.PatternProperties) ||
		!checkMap(schema.Defs) ||
		!checkMap(schema.Definitions) ||
		!checkMap(schema.DependentSchemas) {
		return false
	}

	if !validateSchemaTypes(schema.AdditionalProperties) ||
		!validateSchemaTypes(schema.PropertyNames) ||
		!validateSchemaTypes(schema.UnevaluatedProperties) {
		return false
	}

	// 数组相关。
	if !validateSchemaTypes(schema.Items) ||
		!validateSchemaTypes(schema.AdditionalItems) ||
		!validateSchemaTypes(schema.Contains) ||
		!validateSchemaTypes(schema.UnevaluatedItems) ||
		!validateSchemaTypes(schema.ContentSchema) {
		return false
	}

	if !checkSlice(schema.ItemsArray) ||
		!checkSlice(schema.PrefixItems) {
		return false
	}

	// 组合 Schema。
	if !checkSlice(schema.AllOf) ||
		!checkSlice(schema.AnyOf) ||
		!checkSlice(schema.OneOf) {
		return false
	}

	if !validateSchemaTypes(schema.Not) ||
		!validateSchemaTypes(schema.If) ||
		!validateSchemaTypes(schema.Then) ||
		!validateSchemaTypes(schema.Else) {
		return false
	}

	// Draft-07 dependencies 中的 Schema 定义。
	if !checkMap(schema.DependencySchemas) {
		return false
	}

	return true
}

// validateToolSchema 验证 MCP Tool 的 JSON Schema。
func validateToolSchema(inputSchema json.RawMessage) error {
	if len(inputSchema) == 0 || !json.Valid(inputSchema) {
		return ErrInvalidToolSchema
	}

	var schema jsonschema.Schema
	if err := schema.UnmarshalJSON(inputSchema); err != nil {
		return ErrInvalidToolSchema
	}

	// MCP Tool 的输入 Schema 根节点必须描述一个 JSON 对象。
	if schema.Type != "object" {
		return ErrInvalidToolSchema
	}

	// 递归检查根节点及所有嵌套节点的 type。
	if !validateSchemaTypes(&schema) {
		return ErrInvalidToolSchema
	}

	// Resolve 进一步检查 Schema 定义。
	if _, err := schema.Resolve(nil); err != nil {
		return ErrInvalidToolSchema
	}

	return nil
}

func toServerItem(server *Server) ServerItem {
	return ServerItem{
		ID:               server.ID,
		TenantID:         server.TenantID,
		Name:             server.Name,
		Description:      server.Description,
		TransportType:    server.TransportType,
		Endpoint:         server.Endpoint,
		AuthType:         server.AuthType,
		ConnectionConfig: server.ConnectionConfig,
		Status:           server.Status,
		ConnectionStatus: server.ConnectionStatus,
		LastConnectedAt:  server.LastConnectedAt,
		LastError:        server.LastError,
		CreatedBy:        server.CreatedBy,
		CreatedAt:        server.CreatedAt,
		UpdatedAt:        server.UpdatedAt,
	}
}

func toToolItem(tool *Tool) ToolItem {
	return ToolItem{
		ID:           tool.ID,
		TenantID:     tool.TenantID,
		ServerID:     tool.ServerID,
		ToolName:     tool.ToolName,
		Title:        tool.Title,
		Description:  tool.Description,
		InputSchema:  tool.InputSchema,
		OutputSchema: tool.OutputSchema,
		Annotations:  tool.Annotations,
		IsEnabled:    tool.IsEnabled,
		DiscoveredAt: tool.DiscoveredAt,
		CreatedAt:    tool.CreatedAt,
		UpdatedAt:    tool.UpdatedAt,
	}
}
